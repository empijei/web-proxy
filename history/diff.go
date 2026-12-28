package history

import (
	"fmt"
	"slices"
	"strings"

	"github.com/empijei/web-proxy/ui"
)

const (
	maxDiffLinesPerSide = 400
	diffKindAdded       = "added"
	diffKindRemoved     = "removed"
	diffKindChanged     = "changed"
	diffKindEqual       = "equal"
)

func diffHeaders(a, b map[string]string) []ui.HeaderDiffLine {
	names := make([]string, 0, len(a)+len(b))
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			names = append(names, k)
		}
	}
	for k := range b {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			names = append(names, k)
		}
	}
	slices.Sort(names)

	var out []ui.HeaderDiffLine
	for _, name := range names {
		va, inA := a[name]
		vb, inB := b[name]
		switch {
		case !inA && inB:
			out = append(out, ui.HeaderDiffLine{Name: name, ValueB: vb, Kind: diffKindAdded})
		case inA && !inB:
			out = append(out, ui.HeaderDiffLine{Name: name, ValueA: va, Kind: diffKindRemoved})
		case va != vb:
			out = append(out, ui.HeaderDiffLine{Name: name, ValueA: va, ValueB: vb, Kind: diffKindChanged})
		}
	}
	return out
}

// DiffTextLines computes a compact line-level diff between textA and textB using LCS.
func DiffTextLines(textA, textB string) (lines []ui.DiffLine, truncated bool) {
	if textA == textB {
		return nil, false
	}
	a := splitNonEmptyLines(textA)
	b := splitNonEmptyLines(textB)
	if len(a) > maxDiffLinesPerSide {
		a = a[:maxDiffLinesPerSide]
		truncated = true
	}
	if len(b) > maxDiffLinesPerSide {
		b = b[:maxDiffLinesPerSide]
		truncated = true
	}

	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}

	i, j := 0, 0
	for i < m && j < n {
		switch {
		case a[i] == b[j]:
			lines = append(lines, ui.DiffLine{Kind: diffKindEqual, Text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			lines = append(lines, ui.DiffLine{Kind: diffKindRemoved, Text: a[i]})
			i++
		default:
			lines = append(lines, ui.DiffLine{Kind: diffKindAdded, Text: b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		lines = append(lines, ui.DiffLine{Kind: diffKindRemoved, Text: a[i]})
	}
	for ; j < n; j++ {
		lines = append(lines, ui.DiffLine{Kind: diffKindAdded, Text: b[j]})
	}
	return lines, truncated
}

func splitNonEmptyLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

func selectRawPair(e Entry, variant string) (rawReq, rawResp string) {
	rawReq = e.OriginalRequest()
	rawResp = e.OriginalResponse()
	if strings.EqualFold(variant, "edited") {
		if e.Metadata.RequestEdited && e.EditedRequest() != "" {
			rawReq = e.EditedRequest()
		}
		if e.Metadata.ResponseEdited && e.EditedResponse() != "" {
			rawResp = e.EditedResponse()
		}
	}
	return rawReq, rawResp
}

// CompareEntries computes a structured diff between two recorded history entries.
func CompareEntries(a, b Entry, variant string) ui.HistoryDiffResponse {
	reqARaw, respARaw := selectRawPair(a, variant)
	reqBRaw, respBRaw := selectRawPair(b, variant)

	reqA := DecodeHTTPMessage(reqARaw)
	reqB := DecodeHTTPMessage(reqBRaw)
	respA := DecodeHTTPMessage(respARaw)
	respB := DecodeHTTPMessage(respBRaw)

	reqBodyDiff, reqTrunc := DiffTextLines(reqA.PrettyBodyText(), reqB.PrettyBodyText())
	respBodyDiff, respTrunc := DiffTextLines(respA.PrettyBodyText(), respB.PrettyBodyText())

	return ui.HistoryDiffResponse{
		ID1:                 a.Metadata.ID,
		ID2:                 b.Metadata.ID,
		MethodA:             a.Metadata.Method,
		MethodB:             b.Metadata.Method,
		URLA:                fmt.Sprintf("%s://%s%s", a.Metadata.Scheme, a.Metadata.Host, a.Metadata.PathAndQuery),
		URLB:                fmt.Sprintf("%s://%s%s", b.Metadata.Scheme, b.Metadata.Host, b.Metadata.PathAndQuery),
		StatusA:             a.Metadata.StatusCode,
		StatusB:             b.Metadata.StatusCode,
		BodyBytesA:          len(respA.Body),
		BodyBytesB:          len(respB.Body),
		RequestHeaderDiffs:  diffHeaders(reqA.Headers, reqB.Headers),
		ResponseHeaderDiffs: diffHeaders(respA.Headers, respB.Headers),
		RequestBodyDiff:     reqBodyDiff,
		ResponseBodyDiff:    respBodyDiff,
		Truncated:           reqTrunc || respTrunc,
	}
}
