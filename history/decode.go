package history

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxDecompressedBytes = 8 * 1024 * 1024

// DecodedHTTP holds parsed HTTP headers and decoded (dechunked/decompressed) body content.
type DecodedHTTP struct {
	StartLine       string
	Headers         map[string]string
	HeaderOrder     []string
	Body            []byte
	ContentType     string
	ContentEncoding string
	IsBinary        bool
}

func dechunkBytes(raw []byte) []byte {
	var out bytes.Buffer
	pos := 0
	for pos < len(raw) {
		nl := bytes.IndexByte(raw[pos:], '\n')
		if nl == -1 {
			return raw
		}
		line := strings.TrimRight(string(raw[pos:pos+nl]), "\r")
		sizeHex, _, _ := strings.Cut(line, ";")
		size, err := strconv.ParseInt(strings.TrimSpace(sizeHex), 16, 64)
		if err != nil || size < 0 {
			return raw
		}
		pos += nl + 1
		if size == 0 {
			return out.Bytes()
		}
		if pos+int(size) > len(raw) {
			return raw
		}
		out.Write(raw[pos : pos+int(size)])
		pos += int(size)
		if pos+1 < len(raw) && raw[pos] == '\r' && raw[pos+1] == '\n' {
			pos += 2
		} else if pos < len(raw) && raw[pos] == '\n' {
			pos++
		}
	}
	return raw
}

func decompressBody(body []byte, encoding string) []byte {
	if len(body) == 0 {
		return body
	}
	enc := strings.ToLower(strings.TrimSpace(encoding))
	switch enc {
	case "gzip", "x-gzip":
		gr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return body
		}
		defer func() { _ = gr.Close() }()
		dec, err := io.ReadAll(io.LimitReader(gr, maxDecompressedBytes))
		if err != nil {
			return body
		}
		return dec
	case "deflate":
		fr := flate.NewReader(bytes.NewReader(body))
		defer func() { _ = fr.Close() }()
		dec, err := io.ReadAll(io.LimitReader(fr, maxDecompressedBytes))
		if err != nil {
			return body
		}
		return dec
	default:
		return body
	}
}

func looksBinary(ct string, body []byte) bool {
	lct := strings.ToLower(ct)
	if strings.HasPrefix(lct, "image/") ||
		strings.HasPrefix(lct, "audio/") ||
		strings.HasPrefix(lct, "video/") ||
		strings.Contains(lct, "octet-stream") ||
		strings.Contains(lct, "pdf") ||
		strings.Contains(lct, "font") {
		return true
	}
	if len(body) == 0 {
		return false
	}
	sample := body
	if len(sample) > 512 { //nolint:mnd // Prefix inspection window.
		sample = sample[:512]
	}
	if !utf8.Valid(sample) {
		return true
	}
	for _, b := range sample {
		if b == 0 {
			return true
		}
	}
	return false
}

// DecodeHTTPMessage parses a raw HTTP request or response, stripping chunked framing
// and decompressing gzip/deflate bodies when present.
func DecodeHTTPMessage(raw string) DecodedHTTP {
	head, bodyStr, ok := strings.Cut(raw, "\r\n\r\n")
	if !ok {
		head, bodyStr, _ = strings.Cut(raw, "\n\n")
	}
	lines := strings.Split(strings.ReplaceAll(head, "\r\n", "\n"), "\n")

	res := DecodedHTTP{
		Headers: make(map[string]string, len(lines)),
	}
	var chunked bool
	for i, line := range lines {
		if i == 0 {
			res.StartLine = line
			continue
		}
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		lower := strings.ToLower(name)
		if _, exists := res.Headers[name]; !exists {
			res.HeaderOrder = append(res.HeaderOrder, name)
			res.Headers[name] = val
		} else {
			res.Headers[name] += ", " + val
		}
		switch lower {
		case "content-type":
			res.ContentType = val
		case "content-encoding":
			res.ContentEncoding = val
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(val), "chunked") {
				chunked = true
			}
		}
	}

	body := []byte(bodyStr)
	if chunked {
		body = dechunkBytes(body)
	}
	if res.ContentEncoding != "" {
		body = decompressBody(body, res.ContentEncoding)
	}
	res.Body = body
	res.IsBinary = looksBinary(res.ContentType, body)
	return res
}

// PrettyBodyText returns a human-readable text representation of a decoded HTTP body
// (pretty-printing valid JSON when possible).
func (d DecodedHTTP) PrettyBodyText() string {
	if len(d.Body) == 0 {
		return ""
	}
	if d.IsBinary {
		return "[binary payload]"
	}
	trimmed := bytes.TrimSpace(d.Body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		var buf bytes.Buffer
		if err := json.Indent(&buf, trimmed, "", "  "); err == nil {
			return buf.String()
		}
	}
	return string(d.Body)
}
