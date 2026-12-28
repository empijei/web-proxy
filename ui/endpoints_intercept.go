package ui

import (
	"net/http"
	"time"

	"github.com/empijei/srpc"
)

const (
	// InterceptPath is the root path for live interception endpoints.
	InterceptPath = APIPath + "/intercept"
	// InterceptEventsPath streams live InterceptState snapshots over SSE.
	InterceptEventsPath = InterceptPath + "/events"
	// InterceptStatePath returns the current InterceptState snapshot.
	InterceptStatePath = InterceptPath + "/state"
	// InterceptConfigPath updates global interception settings.
	InterceptConfigPath = InterceptPath + "/config"
	// InterceptResolvePath forwards or drops a pending intercepted item.
	InterceptResolvePath = InterceptPath + "/resolve"
	// InterceptForwardAllPath forwards all currently queued items unmodified.
	InterceptForwardAllPath = InterceptPath + "/forward-all"
	// InterceptRuleAddPath adds a conditional breakpoint rule.
	InterceptRuleAddPath = InterceptPath + "/rules/add"
	// InterceptRuleDeletePath removes a conditional breakpoint rule.
	InterceptRuleDeletePath = InterceptPath + "/rules/delete"
	// InterceptRuleTogglePath enables or disables a conditional breakpoint rule.
	InterceptRuleTogglePath = InterceptPath + "/rules/toggle"

	// InterceptPhaseRequest identifies a request-phase interception.
	InterceptPhaseRequest = "request"
	// InterceptPhaseResponse identifies a response-phase interception.
	InterceptPhaseResponse = "response"
	// InterceptPhaseBoth matches both request and response phases in a rule.
	InterceptPhaseBoth = "both"

	// InterceptActionForward forwards an intercepted message (with optional edits).
	InterceptActionForward = "forward"
	// InterceptActionDrop drops an intercepted message.
	InterceptActionDrop = "drop"
)

// InterceptEventsEP streams InterceptState snapshots whenever queue/config/rules change.
var InterceptEventsEP = srpc.NewEndpointSeq[InterceptState, InterceptEventsRequest](
	InterceptEventsPath,
)

// InterceptStateEP returns the current InterceptState snapshot.
var InterceptStateEP = srpc.NewEndpointJSON[InterceptState, InterceptStateRequest](
	http.MethodGet,
	InterceptStatePath,
)

// InterceptConfigEP updates global interception flags.
var InterceptConfigEP = srpc.NewEndpointJSON[InterceptState, InterceptConfigRequest](
	http.MethodPost,
	InterceptConfigPath,
)

// InterceptResolveEP resolves a pending intercepted item (forward or drop).
var InterceptResolveEP = srpc.NewEndpointJSON[InterceptResolveResponse, InterceptResolveRequest](
	http.MethodPost,
	InterceptResolvePath,
)

// InterceptForwardAllEP forwards all pending intercepted items unmodified.
var InterceptForwardAllEP = srpc.NewEndpointJSON[InterceptForwardAllResponse, InterceptForwardAllRequest](
	http.MethodPost,
	InterceptForwardAllPath,
)

// InterceptRuleAddEP adds a conditional breakpoint rule.
var InterceptRuleAddEP = srpc.NewEndpointJSON[InterceptState, InterceptRuleAddRequest](
	http.MethodPost,
	InterceptRuleAddPath,
)

// InterceptRuleDeleteEP deletes a conditional breakpoint rule by ID.
var InterceptRuleDeleteEP = srpc.NewEndpointJSON[InterceptState, InterceptRuleDeleteRequest](
	http.MethodPost,
	InterceptRuleDeletePath,
)

// InterceptRuleToggleEP enables or disables a conditional breakpoint rule by ID.
var InterceptRuleToggleEP = srpc.NewEndpointJSON[InterceptState, InterceptRuleToggleRequest](
	http.MethodPost,
	InterceptRuleTogglePath,
)

type (
	// BreakpointRule defines a conditional rule for holding in-flight traffic.
	BreakpointRule struct {
		ID          int64
		Enabled     bool
		Phase       string
		InScopeOnly bool
		Method      string
		HostPattern string
		PathPrefix  string
		ContentType string
	}

	// InterceptPendingItem represents an in-flight HTTP message paused in the intercept queue.
	InterceptPendingItem struct {
		ID           int64
		RoundTripID  RoundTripID
		Phase        string
		Scheme       string
		Host         string
		Method       string
		PathAndQuery string
		StatusCode   int
		Raw          string
		StartedAt    time.Time
	}

	// InterceptState is the full live state of the intercept engine.
	InterceptState struct {
		Version            uint64
		Enabled            bool
		InterceptRequests  bool
		InterceptResponses bool
		InScopeOnly        bool
		Pending            []InterceptPendingItem
		Rules              []BreakpointRule
	}

	// InterceptEventsRequest subscribes to live InterceptState updates.
	InterceptEventsRequest struct{}

	// InterceptStateRequest fetches the current InterceptState.
	InterceptStateRequest struct{}

	// InterceptConfigRequest updates global intercept configuration.
	InterceptConfigRequest struct {
		Enabled            bool
		InterceptRequests  bool
		InterceptResponses bool
		InScopeOnly        bool
	}

	// InterceptResolveRequest resolves a single pending item.
	InterceptResolveRequest struct {
		ID                int64
		Action            string
		EditedRaw         string
		KeepContentLength bool
	}

	// InterceptResolveResponse acknowledges resolution of a pending item.
	InterceptResolveResponse struct{}

	// InterceptForwardAllRequest forwards every pending item unmodified.
	InterceptForwardAllRequest struct{}

	// InterceptForwardAllResponse reports how many pending items were forwarded.
	InterceptForwardAllResponse struct {
		Forwarded int
	}

	// InterceptRuleAddRequest adds a breakpoint rule.
	InterceptRuleAddRequest struct {
		Phase       string
		InScopeOnly bool
		Method      string
		HostPattern string
		PathPrefix  string
		ContentType string
	}

	// InterceptRuleDeleteRequest deletes a breakpoint rule by ID.
	InterceptRuleDeleteRequest struct {
		ID int64
	}

	// InterceptRuleToggleRequest enables or disables a breakpoint rule by ID.
	InterceptRuleToggleRequest struct {
		ID      int64
		Enabled bool
	}
)
