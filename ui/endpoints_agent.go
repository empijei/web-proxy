package ui

import (
	"net/http"

	"github.com/empijei/srpc"
)

const (
	// AgentPath is the root path for AI agent guardrails and replay endpoints.
	AgentPath = APIPath + "/agent"
	// AgentGuardrailsPath gets or updates AI agent safety guardrails.
	AgentGuardrailsPath = AgentPath + "/guardrails"
	// AgentGuardrailsSetPath updates AI agent safety guardrails.
	AgentGuardrailsSetPath = AgentGuardrailsPath + "/set"
	// AgentReplayPath replays a request on behalf of an AI agent (subject to guardrails).
	AgentReplayPath = AgentPath + "/replay"
	// HistorySitemapPath returns a compact host/path/method/param inventory from history.
	HistorySitemapPath = HistoryPath + "/sitemap"
	// MCPPath is the Streamable HTTP MCP endpoint on the UI server.
	MCPPath = "/mcp"
)

// AgentGuardrailsGetEP returns the current AI agent guardrail settings.
var AgentGuardrailsGetEP = srpc.NewEndpointJSON[AgentGuardrails, AgentGuardrailsGetRequest](
	http.MethodGet,
	AgentGuardrailsPath,
)

// AgentGuardrailsSetEP updates AI agent guardrail settings.
var AgentGuardrailsSetEP = srpc.NewEndpointJSON[AgentGuardrails, AgentGuardrails](
	http.MethodPost,
	AgentGuardrailsSetPath,
)

// AgentReplayEP executes an HTTP replay request on behalf of an AI agent or CLI script.
var AgentReplayEP = srpc.NewEndpointJSON[AgentReplayResponse, AgentReplayRequest](
	http.MethodPost,
	AgentReplayPath,
)

// HistorySitemapEP returns a compact endpoint inventory summarized from SQLite history.
var HistorySitemapEP = srpc.NewEndpointJSON[HistorySitemapResponse, HistorySitemapRequest](
	http.MethodGet,
	HistorySitemapPath,
)

type (
	// AgentGuardrails controls what active operations AI agents are permitted to run.
	AgentGuardrails struct {
		ActiveRequestsEnabled      bool
		EnforceScope               bool
		MaxRequestsPerMin          int
		RequireApprovalForMutating bool
	}

	// AgentGuardrailsGetRequest fetches current agent guardrails.
	AgentGuardrailsGetRequest struct{}

	// AgentReplayRequest replays a historical request (with optional overrides) or a raw HTTP request.
	AgentReplayRequest struct {
		SourceRoundTripID RoundTripID
		Scheme            string
		Host              string
		Port              int
		Method            string
		Path              string
		SetHeaders        map[string]string
		RemoveHeaders     []string
		Body              *string
		RawRequest        string
		FollowRedirects   bool
		MaxResponseBytes  int
		AgentName         string
	}

	// AgentReplayResponse summarizes the replayed exchange and links to its recorded History RoundTripID.
	AgentReplayResponse struct {
		RoundTripID     RoundTripID
		StatusCode      int
		ContentType     string
		DurationMS      int64
		ResponseBytes   int64
		ResponseHeaders string
		ResponseBody    string
		BodyTruncated   bool
	}

	// HistorySitemapRequest requests a compact endpoint summary from history.
	HistorySitemapRequest struct {
		Host        string
		InScopeOnly bool
	}

	// SitemapEndpoint summarizes a single observed (scheme, host, path) endpoint.
	SitemapEndpoint struct {
		Scheme        string
		Host          string
		Path          string
		Methods       []string
		StatusCodes   []int
		QueryParams   []string
		Count         int
		LastSeenID    RoundTripID
		ContentTypes  []string
		HasEditedData bool
	}

	// HistorySitemapResponse returns the aggregated endpoint inventory.
	HistorySitemapResponse struct {
		Hosts     []string
		Endpoints []SitemapEndpoint
	}
)
