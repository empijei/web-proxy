// Package export generates HAR 1.2 history archives and Markdown security reports.
package export

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/ui"
)

const maxExcerptBytes = 1500

var unsafeMDLinkSchemeRe = regexp.MustCompile(`(?i)\]\(\s*(javascript|vbscript|data):`)

type harHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type harRequest struct {
	Method      string       `json:"method"`
	URL         string       `json:"url"`
	HTTPVersion string       `json:"httpVersion"`
	Headers     []harHeader  `json:"headers"`
	Cookies     []any        `json:"cookies"`
	QueryString []any        `json:"queryString"`
	HeadersSize int          `json:"headersSize"`
	BodySize    int          `json:"bodySize"`
	PostData    *harPostData `json:"postData,omitempty"`
}

type harContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type harResponse struct {
	Status      int         `json:"status"`
	StatusText  string      `json:"statusText"`
	HTTPVersion string      `json:"httpVersion"`
	Headers     []harHeader `json:"headers"`
	Cookies     []any       `json:"cookies"`
	Content     harContent  `json:"content"`
	RedirectURL string      `json:"redirectURL"`
	HeadersSize int         `json:"headersSize"`
	BodySize    int         `json:"bodySize"`
}

type harEntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            int         `json:"time"`
	Request         harRequest  `json:"request"`
	Response        harResponse `json:"response"`
	Cache           struct{}    `json:"cache"`
	Timings         struct {
		Send    int `json:"send"`
		Wait    int `json:"wait"`
		Receive int `json:"receive"`
	} `json:"timings"`
	Comment string `json:"comment,omitempty"`
}

func parseRawHeadersAndBody(raw string) (headers []harHeader, body string) {
	head, b, _ := strings.Cut(raw, "\r\n\r\n")
	if b == "" && strings.Contains(raw, "\n\n") {
		head, b, _ = strings.Cut(raw, "\n\n")
	}
	lines := strings.Split(strings.ReplaceAll(head, "\r\n", "\n"), "\n")
	headers = make([]harHeader, 0, len(lines))
	for i, line := range lines {
		if i == 0 {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		headers = append(headers, harHeader{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
	}
	return headers, b
}

func buildHAREntry(e history.Entry) harEntry {
	rawReq := e.OriginalRequest()
	if e.Metadata.RequestEdited && e.EditedRequest() != "" {
		rawReq = e.EditedRequest()
	}
	rawResp := e.OriginalResponse()
	if e.Metadata.ResponseEdited && e.EditedResponse() != "" {
		rawResp = e.EditedResponse()
	}
	reqHdrs, reqBody := parseRawHeadersAndBody(rawReq)
	respHdrs, respBody := parseRawHeadersAndBody(rawResp)

	fullURL := fmt.Sprintf("%s://%s%s", e.Metadata.Scheme, e.Metadata.Host, e.Metadata.PathAndQuery)
	hReq := harRequest{
		Method:      e.Metadata.Method,
		URL:         fullURL,
		HTTPVersion: "HTTP/1.1",
		Headers:     reqHdrs,
		Cookies:     []any{},
		QueryString: []any{},
		HeadersSize: -1,
		BodySize:    len(reqBody),
	}
	if reqBody != "" {
		hReq.PostData = &harPostData{
			MimeType: "text/plain",
			Text:     reqBody,
		}
	}

	return harEntry{
		StartedDateTime: e.Metadata.StartedAt.UTC().Format(time.RFC3339Nano),
		Request:         hReq,
		Response: harResponse{
			Status:      e.Metadata.StatusCode,
			HTTPVersion: "HTTP/1.1",
			Headers:     respHdrs,
			Cookies:     []any{},
			Content: harContent{
				Size:     len(respBody),
				MimeType: e.Metadata.ContentType,
				Text:     respBody,
			},
			HeadersSize: -1,
			BodySize:    len(respBody),
		},
		Comment: fmt.Sprintf("RoundTripID=%d Proxy=%s", e.Metadata.ID, e.Metadata.ProxyName),
	}
}

func writeHAREntries(ctx context.Context, w io.Writer, rec *history.Recorder, lastID ui.RoundTripID) error {
	first := true
	for e := range rec.GetUntil(ctx, lastID+1) {
		if !first {
			if _, err := io.WriteString(w, ","); err != nil {
				return fmt.Errorf("write HAR separator: %w", err)
			}
		}
		first = false
		b, err := json.MarshalIndent(buildHAREntry(e), "      ", "  ")
		if err != nil {
			return fmt.Errorf("marshal HAR entry %d: %w", e.Metadata.ID, err)
		}
		if _, err := io.WriteString(w, "\n      "); err != nil {
			return fmt.Errorf("write HAR indent: %w", err)
		}
		if _, err := w.Write(b); err != nil {
			return fmt.Errorf("write HAR entry %d: %w", e.Metadata.ID, err)
		}
	}
	return nil
}

// WriteHAR streams all recorded history entries in HAR 1.2 JSON format directly to w
// page-by-page without materializing the entire history database in memory.
func WriteHAR(ctx context.Context, w io.Writer, rec *history.Recorder) error {
	lastID, err := rec.LastID(ctx)
	if err != nil {
		return fmt.Errorf("resolve last history ID for HAR export: %w", err)
	}
	const harPrefix = "{\n  \"log\": {\n    \"version\": \"1.2\",\n    \"creator\": {\n      \"name\": \"Wapty\",\n      \"version\": \"0.6.0\"\n    },\n    \"entries\": ["
	if _, err := io.WriteString(w, harPrefix); err != nil {
		return fmt.Errorf("write HAR header: %w", err)
	}
	if lastID > 0 {
		if err := writeHAREntries(ctx, w, rec, lastID); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "\n    ]\n  }\n}\n"); err != nil {
		return fmt.Errorf("write HAR footer: %w", err)
	}
	return nil
}

// BuildHAR exports all recorded history entries in HAR 1.2 JSON format.
func BuildHAR(ctx context.Context, rec *history.Recorder) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteHAR(ctx, &buf, rec); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncateExcerpt(s string) string {
	if len(s) <= maxExcerptBytes {
		return s
	}
	return s[:maxExcerptBytes] + "\n... [truncated]"
}

// markdownFence returns a CommonMark backtick fence strictly longer than any
// contiguous backtick sequence appearing inside content, preventing fence breakout.
func markdownFence(content string) string {
	longest := 0
	cur := 0
	for i := range len(content) {
		if content[i] == '`' {
			cur++
			if cur > longest {
				longest = cur
			}
		} else {
			cur = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1)) //nolint:mnd // CommonMark minimum fence length is 3.
}

func writeCodeBlock(b *strings.Builder, lang, content string) {
	excerpt := truncateExcerpt(content)
	fence := markdownFence(excerpt)
	b.WriteString(fence)
	b.WriteString(lang)
	b.WriteByte('\n')
	b.WriteString(excerpt)
	b.WriteByte('\n')
	b.WriteString(fence)
	b.WriteByte('\n')
}

func sanitizeSingleLine(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\r' || r == '\n':
			b.WriteByte(' ')
		case r == '`':
			b.WriteByte('\'')
		case r < 0x20 || r == 0x7f:
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func sanitizeMarkdownSummary(s string) string {
	escaped := strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s)
	return unsafeMDLinkSchemeRe.ReplaceAllString(escaped, "](blocked:")
}

// BuildMarkdownReport generates a Markdown security assessment report from recorded Findings
// along with raw HTTP request/response excerpts for linked evidence RoundTripIDs.
func BuildMarkdownReport(ctx context.Context, rec *history.Recorder, col *collab.Service) (string, error) {
	snap, err := col.ListFindings(ctx)
	if err != nil {
		return "", fmt.Errorf("load findings for report: %w", err)
	}

	counts := map[string]int{}
	for _, f := range snap.Findings {
		counts[f.Severity]++
	}

	var b strings.Builder
	b.WriteString("# Wapty Security Assessment Report\n\n")
	fmt.Fprintf(&b, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	b.WriteString("## Summary\n\n")
	fmt.Fprintf(&b, "- Total Findings: **%d**\n", len(snap.Findings))
	for _, sev := range []string{"critical", "high", "medium", "low", "info"} {
		if counts[sev] > 0 {
			fmt.Fprintf(&b, "- %s: **%d**\n", strings.ToUpper(sev), counts[sev])
		}
	}
	b.WriteString("\n## Findings\n\n")

	if len(snap.Findings) == 0 {
		b.WriteString("_No findings recorded._\n")
		return b.String(), nil
	}

	for _, f := range snap.Findings {
		fmt.Fprintf(&b, "### #%d [%s] %s\n\n", f.ID, strings.ToUpper(sanitizeSingleLine(f.Severity)), sanitizeSingleLine(f.Title))
		fmt.Fprintf(&b, "- **Status**: `%s`\n", sanitizeSingleLine(f.Status))
		fmt.Fprintf(&b, "- **Author**: `%s`\n", sanitizeSingleLine(f.Author))
		if f.Summary != "" {
			fmt.Fprintf(&b, "\n%s\n", sanitizeMarkdownSummary(f.Summary))
		}
		if f.ReproRequest != "" {
			b.WriteString("\n#### Reproduction Request\n\n")
			writeCodeBlock(&b, "http", f.ReproRequest)
		}
		if rec != nil && len(f.EvidenceIDs) > 0 {
			b.WriteString("\n#### Evidence\n\n")
			for _, id := range f.EvidenceIDs {
				entry, err := rec.Get(ctx, id)
				if err != nil {
					continue
				}
				fmt.Fprintf(&b, "##### RoundTrip #%d (`%s %s://%s%s` → `%d`)\n\n",
					entry.Metadata.ID,
					sanitizeSingleLine(entry.Metadata.Method),
					sanitizeSingleLine(entry.Metadata.Scheme),
					sanitizeSingleLine(entry.Metadata.Host),
					sanitizeSingleLine(entry.Metadata.PathAndQuery),
					entry.Metadata.StatusCode)
				writeCodeBlock(&b, "http", entry.OriginalRequest())
				b.WriteByte('\n')
				writeCodeBlock(&b, "http", entry.OriginalResponse())
				b.WriteByte('\n')
			}
		}
		b.WriteString("\n---\n\n")
	}

	return b.String(), nil
}
