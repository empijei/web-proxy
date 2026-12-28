package ui

import (
	"net/http"
	"time"

	"github.com/empijei/srpc"
)

const (
	// RepeaterPath is the root path for Repeater endpoints.
	RepeaterPath = APIPath + "/repeater"
	// RepeaterTabsPath lists all saved Repeater tabs.
	RepeaterTabsPath = RepeaterPath + "/tabs"
	// RepeaterCreateTabPath creates a new Repeater tab (empty or cloned from History).
	RepeaterCreateTabPath = RepeaterTabsPath + "/create"
	// RepeaterUpdateTabPath updates a Repeater tab's metadata and draft request.
	RepeaterUpdateTabPath = RepeaterTabsPath + "/update"
	// RepeaterDeleteTabPath deletes a Repeater tab and its send history.
	RepeaterDeleteTabPath = RepeaterTabsPath + "/delete"
	// RepeaterHistoryPath lists recorded exchanges for a Repeater tab.
	RepeaterHistoryPath = RepeaterPath + "/history"
	// RepeaterSendPath executes a crafted HTTP request for a Repeater tab.
	RepeaterSendPath = RepeaterPath + "/send"
)

// RepeaterListTabsEP returns all persisted Repeater tabs.
var RepeaterListTabsEP = srpc.NewEndpointJSON[RepeaterListTabsResponse, RepeaterListTabsRequest](
	http.MethodGet,
	RepeaterTabsPath,
)

// RepeaterCreateTabEP creates a new Repeater tab (optionally cloned from a History RoundTripID).
var RepeaterCreateTabEP = srpc.NewEndpointJSON[RepeaterTabResponse, RepeaterCreateTabRequest](
	http.MethodPost,
	RepeaterCreateTabPath,
)

// RepeaterUpdateTabEP updates a Repeater tab's name, target, or raw request draft.
var RepeaterUpdateTabEP = srpc.NewEndpointJSON[RepeaterTabResponse, RepeaterUpdateTabRequest](
	http.MethodPost,
	RepeaterUpdateTabPath,
)

// RepeaterDeleteTabEP deletes a Repeater tab by ID.
var RepeaterDeleteTabEP = srpc.NewEndpointJSON[RepeaterDeleteTabResponse, RepeaterDeleteTabRequest](
	http.MethodPost,
	RepeaterDeleteTabPath,
)

// RepeaterHistoryEP lists send/receive history for a specific Repeater tab.
var RepeaterHistoryEP = srpc.NewEndpointJSON[RepeaterHistoryResponse, RepeaterHistoryRequest](
	http.MethodGet,
	RepeaterHistoryPath,
)

// RepeaterSendEP executes a crafted HTTP request and persists the exchange.
var RepeaterSendEP = srpc.NewEndpointJSON[RepeaterSendResponse, RepeaterSendRequest](
	http.MethodPost,
	RepeaterSendPath,
)

type (
	// RepeaterTab represents a persisted Repeater workspace tab.
	RepeaterTab struct {
		ID                int64
		Name              string
		Scheme            string
		Host              string
		Port              int
		RawRequest        string
		SourceRoundTripID RoundTripID
		CreatedAt         time.Time
	}

	// RepeaterExchange represents a single sent request and received response in a Repeater tab.
	RepeaterExchange struct {
		ID                 int64
		TabID              int64
		Scheme             string
		Host               string
		Port               int
		RawRequest         string
		RawResponse        string
		StatusCode         int
		DurationMS         int64
		ResponseBytes      int64
		HistoryRoundTripID RoundTripID
		SentAt             time.Time
	}

	// RepeaterListTabsRequest requests all Repeater tabs.
	RepeaterListTabsRequest struct{}

	// RepeaterListTabsResponse returns all persisted Repeater tabs.
	RepeaterListTabsResponse struct {
		Tabs []RepeaterTab
	}

	// RepeaterCreateTabRequest creates a new Repeater tab.
	// If SourceRoundTripID is non-zero and RawRequest is empty, the tab is populated from History.
	RepeaterCreateTabRequest struct {
		Name              string
		Scheme            string
		Host              string
		Port              int
		RawRequest        string
		SourceRoundTripID RoundTripID
	}

	// RepeaterUpdateTabRequest updates a Repeater tab's fields.
	RepeaterUpdateTabRequest struct {
		ID         int64
		Name       string
		Scheme     string
		Host       string
		Port       int
		RawRequest string
	}

	// RepeaterTabResponse returns a single Repeater tab.
	RepeaterTabResponse struct {
		Tab RepeaterTab
	}

	// RepeaterDeleteTabRequest deletes a Repeater tab by ID.
	RepeaterDeleteTabRequest struct {
		ID int64
	}

	// RepeaterDeleteTabResponse acknowledges tab deletion.
	RepeaterDeleteTabResponse struct{}

	// RepeaterHistoryRequest requests send history for a Repeater tab.
	RepeaterHistoryRequest struct {
		TabID int64
	}

	// RepeaterHistoryResponse returns all recorded exchanges for a Repeater tab.
	RepeaterHistoryResponse struct {
		Exchanges []RepeaterExchange
	}

	// RepeaterSendRequest executes a crafted HTTP request for a Repeater tab.
	RepeaterSendRequest struct {
		TabID             int64
		Scheme            string
		Host              string
		Port              int
		RawRequest        string
		FollowRedirects   bool
		KeepContentLength bool
		RecordInHistory   bool
		TimeoutMS         int
	}

	// RepeaterSendResponse returns the executed exchange and updated tab state.
	RepeaterSendResponse struct {
		Exchange RepeaterExchange
		Tab      RepeaterTab
	}
)
