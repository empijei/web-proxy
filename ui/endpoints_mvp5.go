package ui

import (
	"net/http"

	"github.com/empijei/srpc"
)

const (
	// RewritePath is the root path for Match & Replace rules.
	RewritePath = APIPath + "/rewrite/rules"
	// RewriteAddPath adds a new Match & Replace rule.
	RewriteAddPath = RewritePath + "/add"
	// RewriteTogglePath toggles a Match & Replace rule.
	RewriteTogglePath = RewritePath + "/toggle"
	// RewriteDeletePath deletes a Match & Replace rule.
	RewriteDeletePath = RewritePath + "/delete"

	// FuzzerPath is the root path for lightweight fuzzing endpoints.
	FuzzerPath = APIPath + "/fuzzer"
	// FuzzerStartPath starts a fuzzing run via POST and returns an opaque run ID.
	FuzzerStartPath = FuzzerPath + "/start"
	// FuzzerRunPath streams live fuzzing results over SSE for a POST-created run ID.
	FuzzerRunPath = FuzzerPath + "/run"
	// FuzzerWordlistsPath lists built-in wordlists.
	FuzzerWordlistsPath = FuzzerPath + "/wordlists"

	// ExportHARPath downloads recorded history in HAR 1.2 JSON format.
	ExportHARPath = APIPath + "/export/har"
	// ExportReportPath downloads recorded findings as a Markdown security report.
	ExportReportPath = APIPath + "/export/report.md"
	// SessionInfoPath returns active project/session database details.
	SessionInfoPath = APIPath + "/session"

	// RewriteTargetHeader applies a rewrite rule to HTTP headers.
	RewriteTargetHeader = "header"
	// RewriteTargetBody applies a rewrite rule to the HTTP message body.
	RewriteTargetBody = "body"
)

// RewriteListEP lists all Match & Replace rules.
var RewriteListEP = srpc.NewEndpointJSON[RewriteListResponse, RewriteListRequest](
	http.MethodGet,
	RewritePath,
)

// RewriteAddEP adds a Match & Replace rule.
var RewriteAddEP = srpc.NewEndpointJSON[RewriteAddResponse, RewriteAddRequest](
	http.MethodPost,
	RewriteAddPath,
)

// RewriteToggleEP enables or disables a Match & Replace rule.
var RewriteToggleEP = srpc.NewEndpointJSON[RewriteToggleResponse, RewriteToggleRequest](
	http.MethodPost,
	RewriteTogglePath,
)

// RewriteDeleteEP deletes a Match & Replace rule by ID.
var RewriteDeleteEP = srpc.NewEndpointJSON[RewriteDeleteResponse, RewriteDeleteRequest](
	http.MethodPost,
	RewriteDeletePath,
)

// FuzzerStartEP creates a CSRF-protected fuzzing run via POST and returns a single-use run ID.
var FuzzerStartEP = srpc.NewEndpointJSON[FuzzerStartResponse, FuzzerRunRequest](
	http.MethodPost,
	FuzzerStartPath,
)

// FuzzerRunEP streams live fuzzing results over SSE for a run previously created by FuzzerStartEP.
var FuzzerRunEP = srpc.NewEndpointSeq[FuzzerResult, FuzzerStreamRequest](
	FuzzerRunPath,
)

// FuzzerWordlistsEP returns the available built-in wordlists.
var FuzzerWordlistsEP = srpc.NewEndpointJSON[FuzzerWordlistsResponse, FuzzerWordlistsRequest](
	http.MethodGet,
	FuzzerWordlistsPath,
)

// SessionInfoEP returns active project name, DB path, and discovered projects.
var SessionInfoEP = srpc.NewEndpointJSON[SessionInfoResponse, SessionInfoRequest](
	http.MethodGet,
	SessionInfoPath,
)

type (
	// RewriteRule defines a single ordered Match & Replace rule.
	RewriteRule struct {
		ID           int64
		Enabled      bool
		Phase        string // "request" or "response"
		Target       string // "header" or "body"
		IsRegex      bool
		MatchPattern string
		Replacement  string
		Comment      string
	}

	// RewriteListRequest lists all rewrite rules.
	RewriteListRequest struct{}

	// RewriteListResponse returns all rewrite rules.
	RewriteListResponse struct {
		Rules []RewriteRule
	}

	// RewriteAddRequest creates a new rewrite rule.
	RewriteAddRequest struct {
		Phase        string
		Target       string
		IsRegex      bool
		MatchPattern string
		Replacement  string
		Comment      string
	}

	// RewriteAddResponse returns the newly created rewrite rule.
	RewriteAddResponse struct {
		Rule RewriteRule
	}

	// RewriteToggleRequest toggles a rewrite rule enabled state.
	RewriteToggleRequest struct {
		ID      int64
		Enabled bool
	}

	// RewriteToggleResponse acknowledges a toggle.
	RewriteToggleResponse struct{}

	// RewriteDeleteRequest deletes a rewrite rule by ID.
	RewriteDeleteRequest struct {
		ID int64
	}

	// RewriteDeleteResponse acknowledges deletion.
	RewriteDeleteResponse struct{}

	// FuzzerRunRequest configures a parameterized fuzzing run.
	// Any §...§ marker in RawRequest is replaced with each payload.
	FuzzerRunRequest struct {
		Scheme            string
		Host              string
		Port              int
		RawRequest        string
		Payloads          []string
		Wordlist          string
		RangeStart        int
		RangeEnd          int
		Concurrency       int
		MaxRequestsPerSec int
		FollowRedirects   bool
		EnforceScope      bool
	}

	// FuzzerStartResponse returns the opaque single-use run ID for streaming fuzz results.
	FuzzerStartResponse struct {
		RunID string
	}

	// FuzzerStreamRequest identifies a fuzzing run created by FuzzerStartEP.
	FuzzerStreamRequest struct {
		RunID string
	}

	// FuzzerResult reports the outcome for a single fuzz payload.
	FuzzerResult struct {
		Index         int
		Total         int
		Payload       string
		StatusCode    int
		ResponseBytes int64
		DurationMS    int64
		LengthDelta   int64
		Interesting   bool
		RawResponse   string
		Error         string
	}

	// FuzzerWordlistInfo describes a built-in fuzzer wordlist.
	FuzzerWordlistInfo struct {
		Name  string
		Count int
	}

	// FuzzerWordlistsRequest lists built-in wordlists.
	FuzzerWordlistsRequest struct{}

	// FuzzerWordlistsResponse returns built-in wordlist metadata.
	FuzzerWordlistsResponse struct {
		Wordlists []FuzzerWordlistInfo
	}

	// SessionInfoRequest requests current project/session metadata.
	SessionInfoRequest struct{}

	// SessionInfoResponse reports the active project DB and available project DBs.
	SessionInfoResponse struct {
		ProjectName  string
		DBPath       string
		Projects     []string
		ProxyAddr    string
		CASPKIHash   string
		AuthRequired bool
	}
)
