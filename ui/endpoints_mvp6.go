package ui

import (
	"net/http"
	"time"

	"github.com/empijei/srpc"
)

const (
	// HistoryDiffPath compares two recorded history entries.
	HistoryDiffPath = HistoryPath + "/diff"
	// SessionSwitchPath switches the active SQLite project DB at runtime.
	SessionSwitchPath = SessionInfoPath + "/switch"
	// WSPath is the root path for WebSocket capture endpoints.
	WSPath = APIPath + "/ws"
	// WSListPath lists recorded WebSocket messages.
	WSListPath = WSPath + "/list"
	// WSMessagesPath streams live WebSocket frames over SSE.
	WSMessagesPath = WSPath + "/messages"

	// WSDirectionClientToServer indicates a frame sent by the client.
	WSDirectionClientToServer = "client->server"
	// WSDirectionServerToClient indicates a frame sent by the server.
	WSDirectionServerToClient = "server->client"
)

// HistoryDiffEP compares two history entries and returns compact status/header/body diffs.
var HistoryDiffEP = srpc.NewEndpointJSON[HistoryDiffResponse, HistoryDiffRequest](
	http.MethodGet,
	HistoryDiffPath,
)

// SessionSwitchEP switches the active SQLite project database at runtime.
var SessionSwitchEP = srpc.NewEndpointJSON[SessionInfoResponse, SessionSwitchRequest](
	http.MethodPost,
	SessionSwitchPath,
)

// WSListEP lists recorded WebSocket messages.
var WSListEP = srpc.NewEndpointJSON[WSListResponse, WSListRequest](
	http.MethodGet,
	WSListPath,
)

// WSMessagesEP streams recorded and live WebSocket messages over SSE.
var WSMessagesEP = srpc.NewEndpointSeq[WSMessage, WSListRequest](
	WSMessagesPath,
)

type (
	// HistoryDiffRequest requests a structured diff between two history entries.
	HistoryDiffRequest struct {
		ID1     RoundTripID
		ID2     RoundTripID
		Variant string // "original" (default) or "edited"
	}

	// HeaderDiffLine represents a changed, added, or removed HTTP header.
	HeaderDiffLine struct {
		Name   string
		ValueA string
		ValueB string
		Kind   string // "added", "removed", "changed"
	}

	// DiffLine represents a single line in a unified diff.
	DiffLine struct {
		Kind string // "equal", "added", "removed"
		Text string
	}

	// HistoryDiffResponse reports structured differences between two history entries.
	HistoryDiffResponse struct {
		ID1                 RoundTripID
		ID2                 RoundTripID
		MethodA             string
		MethodB             string
		URLA                string
		URLB                string
		StatusA             int
		StatusB             int
		BodyBytesA          int
		BodyBytesB          int
		RequestHeaderDiffs  []HeaderDiffLine
		ResponseHeaderDiffs []HeaderDiffLine
		RequestBodyDiff     []DiffLine
		ResponseBodyDiff    []DiffLine
		Truncated           bool
	}

	// SessionSwitchRequest selects or creates a project SQLite database.
	SessionSwitchRequest struct {
		ProjectName string
	}

	// WSMessage represents a captured WebSocket frame.
	WSMessage struct {
		ID          int64
		StreamID    string
		Host        string
		Path        string
		Direction   string // "client->server" or "server->client"
		Opcode      string // "text", "binary", "close", "ping", "pong"
		Payload     string
		PayloadSize int64
		IsBinary    bool
		Timestamp   time.Time
	}

	// WSListRequest filters recorded WebSocket frames.
	WSListRequest struct {
		Host  string
		Limit int
	}

	// WSListResponse returns recorded WebSocket frames.
	WSListResponse struct {
		Messages []WSMessage
	}
)
