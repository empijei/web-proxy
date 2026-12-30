package ui

import (
	"net/http"

	"github.com/empijei/srpc"
)

const (
	// ScopePath is the root path for target scope endpoints.
	ScopePath = APIPath + "/scope"
	// ScopeListPath lists all configured scope rules and settings.
	ScopeListPath = ScopePath + "/rules"
	// ScopeAddPath adds a new scope rule.
	ScopeAddPath = ScopePath + "/rules/add"
	// ScopeDeletePath deletes a scope rule by ID.
	ScopeDeletePath = ScopePath + "/rules/delete"
	// ScopeTogglePath toggles a scope rule enabled state by ID.
	ScopeTogglePath = ScopePath + "/rules/toggle"
	// ScopeSettingsPath updates global scope settings (e.g. record in-scope only).
	ScopeSettingsPath = ScopePath + "/settings"
)

// ScopeListEP lists all target scope rules and scope settings.
var ScopeListEP = srpc.NewEndpointJSON[ScopeListResponse, ScopeListRequest](
	http.MethodGet,
	ScopeListPath,
)

// ScopeAddEP adds a target scope rule.
var ScopeAddEP = srpc.NewEndpointJSON[ScopeAddResponse, ScopeAddRequest](
	http.MethodPost,
	ScopeAddPath,
)

// ScopeDeleteEP removes a target scope rule by ID.
var ScopeDeleteEP = srpc.NewEndpointJSON[ScopeDeleteResponse, ScopeDeleteRequest](
	http.MethodPost,
	ScopeDeletePath,
)

// ScopeToggleEP enables or disables a target scope rule.
var ScopeToggleEP = srpc.NewEndpointJSON[ScopeToggleResponse, ScopeToggleRequest](
	http.MethodPost,
	ScopeTogglePath,
)

// ScopeSettingsEP updates global scope settings.
var ScopeSettingsEP = srpc.NewEndpointJSON[ScopeSettingsResponse, ScopeSettingsRequest](
	http.MethodPost,
	ScopeSettingsPath,
)

type (
	// ScopeRule defines a single include or exclude target scope rule.
	ScopeRule struct {
		ID          int64
		Enabled     bool
		Exclude     bool
		Scheme      string
		HostPattern string
		PathPrefix  string
	}

	// ScopeListRequest requests all scope rules and settings.
	ScopeListRequest struct{}

	// ScopeListResponse returns all scope rules and settings.
	ScopeListResponse struct {
		Rules             []ScopeRule
		RecordInScopeOnly bool
		SkipStaticAssets  bool
	}

	// ScopeAddRequest creates a new scope rule.
	ScopeAddRequest struct {
		Exclude     bool
		Scheme      string
		HostPattern string
		PathPrefix  string
	}

	// ScopeAddResponse returns the created scope rule.
	ScopeAddResponse struct {
		Rule ScopeRule
	}

	// ScopeDeleteRequest deletes a scope rule by ID.
	ScopeDeleteRequest struct {
		ID int64
	}

	// ScopeDeleteResponse acknowledges deletion.
	ScopeDeleteResponse struct{}

	// ScopeToggleRequest updates a scope rule's enabled flag.
	ScopeToggleRequest struct {
		ID      int64
		Enabled bool
	}

	// ScopeToggleResponse acknowledges the toggle.
	ScopeToggleResponse struct{}

	// ScopeSettingsRequest updates global scope behavior.
	// Nil fields leave the corresponding setting unchanged.
	ScopeSettingsRequest struct {
		RecordInScopeOnly *bool `json:"RecordInScopeOnly,omitempty"`
		SkipStaticAssets  *bool `json:"SkipStaticAssets,omitempty"`
	}

	// ScopeSettingsResponse returns the updated settings.
	ScopeSettingsResponse struct {
		RecordInScopeOnly bool
		SkipStaticAssets  bool
	}
)
