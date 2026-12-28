package intercept

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
)

const maxInterceptBodyBytes = 16 * 1024 * 1024

// splitRawHTTP splits raw HTTP text into header lines (normalized to CRLF) and
// verbatim body bytes.
func splitRawHTTP(raw string) (head, body string) {
	switch {
	case strings.Contains(raw, "\r\n\r\n"):
		head, body, _ = strings.Cut(raw, "\r\n\r\n")
	case strings.Contains(raw, "\n\n"):
		head, body, _ = strings.Cut(raw, "\n\n")
	default:
		head = strings.TrimRight(raw, "\r\n")
	}
	head = strings.ReplaceAll(head, "\r\n", "\n")
	return head, body
}

// normalizeRawHTTP normalizes header line endings to CRLF while preserving body
// bytes verbatim. When fixContentLength is true, any existing Content-Length and
// Transfer-Encoding headers are replaced with the actual body length so
// http.ReadRequest / http.ReadResponse never truncate an expanded body.
func normalizeRawHTTP(raw string, fixContentLength bool) []byte {
	head, body := splitRawHTTP(raw)
	lines := strings.Split(head, "\n")

	var buf bytes.Buffer
	for i, line := range lines {
		if i > 0 && fixContentLength {
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "content-length:") || strings.HasPrefix(lower, "transfer-encoding:") {
				continue
			}
		}
		if i > 0 {
			buf.WriteString("\r\n")
		}
		buf.WriteString(line)
	}
	if fixContentLength && len(body) > 0 {
		buf.WriteString("\r\nContent-Length: ")
		buf.WriteString(strconv.Itoa(len(body)))
	}
	buf.WriteString("\r\n\r\n")
	buf.WriteString(body)
	return buf.Bytes()
}

// DumpRequestForEdit returns a clean editable raw HTTP representation of req
// without consuming req.Body.
func DumpRequestForEdit(req *http.Request) (string, error) {
	var bodyBytes []byte
	if req.Body != nil {
		var err error
		bodyBytes, err = io.ReadAll(io.LimitReader(req.Body, maxInterceptBodyBytes))
		if err != nil {
			return "", fmt.Errorf("read request body: %w", err)
		}
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	clone := req.Clone(req.Context())
	clone.TransferEncoding = nil
	clone.Header = req.Header.Clone()
	clone.Header.Del("Transfer-Encoding")
	if len(bodyBytes) > 0 {
		clone.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		clone.ContentLength = int64(len(bodyBytes))
		clone.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	} else {
		clone.Body = http.NoBody
		clone.ContentLength = 0
	}

	raw, err := httputil.DumpRequest(clone, true)
	if err != nil {
		return "", fmt.Errorf("dump request: %w", err)
	}
	return string(raw), nil
}

// DumpResponseForEdit returns a clean editable raw HTTP representation of resp
// (with chunked transfer encoding decoded) without consuming resp.Body.
func DumpResponseForEdit(resp *http.Response) (string, error) {
	var bodyBytes []byte
	if resp.Body != nil {
		var err error
		bodyBytes, err = io.ReadAll(io.LimitReader(resp.Body, maxInterceptBodyBytes))
		if err != nil {
			return "", fmt.Errorf("read response body: %w", err)
		}
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	clone := *resp
	clone.TransferEncoding = nil
	clone.Header = resp.Header.Clone()
	clone.Header.Del("Transfer-Encoding")
	clone.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	clone.ContentLength = int64(len(bodyBytes))
	clone.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	raw, err := httputil.DumpResponse(&clone, true)
	if err != nil {
		return "", fmt.Errorf("dump response: %w", err)
	}
	return string(raw), nil
}

// parseEditedRequest parses raw HTTP text and returns the parsed request and its body bytes.
func parseEditedRequest(editedRaw string, keepContentLength bool) (*http.Request, []byte, error) {
	normalized := normalizeRawHTTP(editedRaw, !keepContentLength)
	parsed, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(normalized)))
	if err != nil {
		return nil, nil, fmt.Errorf("parse edited HTTP request: %w", err)
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(parsed.Body, maxInterceptBodyBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("read edited request body: %w", err)
	}
	_ = parsed.Body.Close()
	return parsed, bodyBytes, nil
}

type parsedResponse struct {
	status        string
	statusCode    int
	proto         string
	protoMajor    int
	protoMinor    int
	header        http.Header
	contentLength int64
	body          []byte
}

// parseEditedResponse parses raw HTTP response text and returns its parsed fields and body bytes.
func parseEditedResponse(editedRaw string, req *http.Request, keepContentLength bool) (parsedResponse, error) {
	normalized := normalizeRawHTTP(editedRaw, !keepContentLength)
	parsed, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(normalized)), req)
	if err != nil {
		return parsedResponse{}, fmt.Errorf("parse edited HTTP response: %w", err)
	}
	defer func() { _ = parsed.Body.Close() }()
	bodyBytes, err := io.ReadAll(io.LimitReader(parsed.Body, maxInterceptBodyBytes))
	if err != nil {
		return parsedResponse{}, fmt.Errorf("read edited response body: %w", err)
	}
	return parsedResponse{
		status:        parsed.Status,
		statusCode:    parsed.StatusCode,
		proto:         parsed.Proto,
		protoMajor:    parsed.ProtoMajor,
		protoMinor:    parsed.ProtoMinor,
		header:        parsed.Header,
		contentLength: parsed.ContentLength,
		body:          bodyBytes,
	}, nil
}

// ApplyEditedRequest parses editedRaw and mutates req in place.
func ApplyEditedRequest(req *http.Request, editedRaw string, keepContentLength bool) error {
	parsed, bodyBytes, err := parseEditedRequest(editedRaw, keepContentLength)
	if err != nil {
		return err
	}

	origScheme := req.URL.Scheme
	origHost := req.URL.Host
	if origHost == "" {
		origHost = req.Host
	}

	req.Method = parsed.Method
	req.Proto = parsed.Proto
	req.ProtoMajor = parsed.ProtoMajor
	req.ProtoMinor = parsed.ProtoMinor
	req.Header = parsed.Header
	req.Host = parsed.Host
	if req.Host == "" {
		req.Host = origHost
	}

	req.URL = parsed.URL
	if req.URL.Scheme == "" {
		req.URL.Scheme = origScheme
	}
	if req.URL.Host == "" {
		req.URL.Host = req.Host
	}
	req.RequestURI = ""
	req.TransferEncoding = nil
	req.Header.Del("Transfer-Encoding")

	if len(bodyBytes) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	} else {
		req.Body = http.NoBody
	}

	if !keepContentLength {
		req.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			req.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
		} else {
			req.Header.Del("Content-Length")
		}
	} else {
		req.ContentLength = parsed.ContentLength
	}
	return nil
}

// ApplyEditedResponse parses editedRaw and mutates resp in place.
func ApplyEditedResponse(resp *http.Response, editedRaw string, keepContentLength bool) error {
	parsed, err := parseEditedResponse(editedRaw, resp.Request, keepContentLength)
	if err != nil {
		return err
	}

	resp.Status = parsed.status
	resp.StatusCode = parsed.statusCode
	resp.Proto = parsed.proto
	resp.ProtoMajor = parsed.protoMajor
	resp.ProtoMinor = parsed.protoMinor
	resp.Header = parsed.header
	resp.TransferEncoding = nil
	resp.Header.Del("Transfer-Encoding")
	resp.Body = io.NopCloser(bytes.NewReader(parsed.body))

	if !keepContentLength {
		resp.ContentLength = int64(len(parsed.body))
		resp.Header.Set("Content-Length", strconv.Itoa(len(parsed.body)))
	} else {
		resp.ContentLength = parsed.contentLength
	}
	return nil
}
