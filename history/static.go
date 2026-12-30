package history

import (
	"net/http"
	"strings"
)

// nonSecurityAssetExts lists file extensions for presentation/media assets
// (images, CSS, audio, video, fonts) that are skipped by default during
// security reviews, similar to Burp Suite's default history filter.
// JavaScript (.js/.mjs) is intentionally excluded because client-side scripts
// are security-relevant.
var nonSecurityAssetExts = map[string]struct{}{
	// Images
	".png":  {},
	".jpg":  {},
	".jpeg": {},
	".gif":  {},
	".webp": {},
	".svg":  {},
	".ico":  {},
	".cur":  {},
	".bmp":  {},
	".tif":  {},
	".tiff": {},
	".avif": {},
	".heic": {},
	".heif": {},
	// Stylesheets
	".css": {},
	// Audio
	".mp3":  {},
	".wav":  {},
	".ogg":  {},
	".oga":  {},
	".opus": {},
	".m4a":  {},
	".aac":  {},
	".flac": {},
	".weba": {},
	".mid":  {},
	".midi": {},
	// Video
	".mp4":  {},
	".m4v":  {},
	".webm": {},
	".ogv":  {},
	".mov":  {},
	".avi":  {},
	".mkv":  {},
	".wmv":  {},
	".flv":  {},
	// Fonts
	".woff":  {},
	".woff2": {},
	".ttf":   {},
	".otf":   {},
	".eot":   {},
}

var legacyFontMIMEs = map[string]struct{}{
	"application/font-woff":         {},
	"application/font-woff2":        {},
	"application/x-font-woff":       {},
	"application/x-font-ttf":        {},
	"application/x-font-otf":        {},
	"application/vnd.ms-fontobject": {},
}

func isStaticMediaMIME(mimeType string) bool {
	if strings.HasPrefix(mimeType, "image/") ||
		strings.HasPrefix(mimeType, "audio/") ||
		strings.HasPrefix(mimeType, "video/") ||
		strings.HasPrefix(mimeType, "font/") ||
		mimeType == "text/css" {
		return true
	}
	_, ok := legacyFontMIMEs[mimeType]
	return ok
}

func hasNonSecurityAssetExt(pathAndQuery string) bool {
	reqPath, _, _ := strings.Cut(pathAndQuery, "?")
	lower := strings.ToLower(reqPath)
	if strings.HasSuffix(lower, ".css.map") {
		return true
	}
	slash := strings.LastIndexByte(lower, '/')
	segment := lower[slash+1:]
	dot := strings.LastIndexByte(segment, '.')
	if dot < 0 {
		return false
	}
	_, ok := nonSecurityAssetExts[segment[dot:]]
	return ok
}

// IsNonSecurityAsset reports whether a roundtrip represents a static media or
// stylesheet asset (images, CSS, audio, video, fonts) that is typically not
// relevant to a web security review.
//
// State-changing methods, CORS preflights, redirects (other than 304), auth
// errors (401/403), server errors (5xx), and JavaScript/HTML/JSON responses
// always return false so security-relevant signals are preserved.
func IsNonSecurityAsset(method, pathAndQuery, contentType string, statusCode int) bool {
	if !strings.EqualFold(method, http.MethodGet) && !strings.EqualFold(method, http.MethodHead) {
		return false
	}
	if statusCode >= http.StatusInternalServerError ||
		statusCode == http.StatusUnauthorized ||
		statusCode == http.StatusForbidden ||
		(statusCode >= http.StatusMultipleChoices && statusCode < http.StatusBadRequest && statusCode != http.StatusNotModified) {
		return false
	}

	mimeType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if isStaticMediaMIME(mimeType) {
		return true
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		return hasNonSecurityAssetExt(pathAndQuery)
	}
	return false
}
