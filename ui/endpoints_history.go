package ui

import (
	"net/http"
	"time"

	"github.com/empijei/srpc"
)

const (
	// HistoryPath is the path for all the proxy-related endpoints.
	HistoryPath = APIPath + "/history"
	// HistoryTrafficPath is the path to get live traffic metadata updates.
	HistoryTrafficPath = HistoryPath + "/traffic"
	// HistoryEntryPath is the path to fetch a full history entry by ID.
	HistoryEntryPath = HistoryPath + "/entry"
	// HistorySearchPath is the path to search and filter history metadata.
	HistorySearchPath = HistoryPath + "/search"
)

// HistoryMetadataEP is the endpoint to get live traffic metadata.
var HistoryMetadataEP = srpc.NewEndpointSeq[
	HistoryMetadataResponse,
	HistoryMetadataRequest](
	HistoryTrafficPath,
)

// HistoryEntryEP is the endpoint to get full request/response payloads for a single entry.
var HistoryEntryEP = srpc.NewEndpointJSON[
	HistoryEntryResponse,
	HistoryEntryRequest](
	http.MethodGet,
	HistoryEntryPath,
)

// HistorySearchEP is the endpoint to filter and search stored history metadata.
var HistorySearchEP = srpc.NewEndpointJSON[
	HistorySearchResponse,
	HistorySearchRequest](
	http.MethodGet,
	HistorySearchPath,
)

type (
	// HistoryMetadataRequest is a request to get proxy data.
	HistoryMetadataRequest struct{}

	// RoundTripID is the ID for a proxy roundtrip.
	RoundTripID uint64

	// HistoryMetadataResponse is a single entry for a proxy traffic response.
	HistoryMetadataResponse struct {
		ID           RoundTripID
		Scheme       string
		Host         string
		Method       string
		PathAndQuery string
		StatusCode   int
		ContentType  string
		StartedAt    time.Time

		ProxyName      string
		RequestEdited  bool
		ResponseEdited bool
	}

	// HistoryEntryRequest fetches the full payloads for a specific RoundTripID.
	HistoryEntryRequest struct {
		ID RoundTripID
	}

	// HistoryEntryResponse returns metadata along with original and edited raw HTTP dumps.
	HistoryEntryResponse struct {
		Metadata         HistoryMetadataResponse
		OriginalRequest  string
		EditedRequest    string
		OriginalResponse string
		EditedResponse   string
	}

	// HistorySearchRequest specifies optional filters and pagination for searching history.
	HistorySearchRequest struct {
		Host        string
		Method      string
		StatusMin   int
		StatusMax   int
		ContentType string
		Query       string
		InScopeOnly bool
		AfterID     RoundTripID
		Limit       int
	}

	// HistorySearchResponse returns matching history metadata entries and pagination info.
	HistorySearchResponse struct {
		Entries []HistoryMetadataResponse
		HasMore bool
	}
)
