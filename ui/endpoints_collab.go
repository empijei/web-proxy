package ui

import (
	"net/http"
	"time"

	"github.com/empijei/srpc"
)

const (
	// AnnotationsPath is the root path for history entry annotations.
	AnnotationsPath = APIPath + "/annotations"
	// AnnotationsEventsPath streams live annotation snapshots over SSE.
	AnnotationsEventsPath = AnnotationsPath + "/events"
	// AnnotationsUpsertPath creates or updates an annotation on a RoundTripID.
	AnnotationsUpsertPath = AnnotationsPath + "/upsert"
	// AnnotationsDeletePath removes an annotation on a RoundTripID.
	AnnotationsDeletePath = AnnotationsPath + "/delete"

	// FindingsPath is the root path for shared security findings.
	FindingsPath = APIPath + "/findings"
	// FindingsEventsPath streams live findings snapshots over SSE.
	FindingsEventsPath = FindingsPath + "/events"
	// FindingsCreatePath creates a new finding.
	FindingsCreatePath = FindingsPath + "/create"
	// FindingsUpdatePath updates an existing finding (e.g. status, severity, summary).
	FindingsUpdatePath = FindingsPath + "/update"
	// FindingsDeletePath deletes a finding by ID.
	FindingsDeletePath = FindingsPath + "/delete"
)

// AnnotationsListEP lists all persisted entry annotations.
var AnnotationsListEP = srpc.NewEndpointJSON[AnnotationsSnapshot, AnnotationsListRequest](
	http.MethodGet,
	AnnotationsPath,
)

// AnnotationsEventsEP streams live AnnotationsSnapshot updates over SSE.
var AnnotationsEventsEP = srpc.NewEndpointSeq[AnnotationsSnapshot, AnnotationsEventsRequest](
	AnnotationsEventsPath,
)

// AnnotationsUpsertEP creates or updates an annotation on a RoundTripID.
var AnnotationsUpsertEP = srpc.NewEndpointJSON[AnnotationResponse, AnnotationUpsertRequest](
	http.MethodPost,
	AnnotationsUpsertPath,
)

// AnnotationsDeleteEP deletes an annotation by RoundTripID.
var AnnotationsDeleteEP = srpc.NewEndpointJSON[AnnotationDeleteResponse, AnnotationDeleteRequest](
	http.MethodPost,
	AnnotationsDeletePath,
)

// FindingsListEP lists all persisted findings.
var FindingsListEP = srpc.NewEndpointJSON[FindingsSnapshot, FindingsListRequest](
	http.MethodGet,
	FindingsPath,
)

// FindingsEventsEP streams live FindingsSnapshot updates over SSE.
var FindingsEventsEP = srpc.NewEndpointSeq[FindingsSnapshot, FindingsEventsRequest](
	FindingsEventsPath,
)

// FindingsCreateEP creates a new finding.
var FindingsCreateEP = srpc.NewEndpointJSON[FindingResponse, FindingCreateRequest](
	http.MethodPost,
	FindingsCreatePath,
)

// FindingsUpdateEP updates an existing finding.
var FindingsUpdateEP = srpc.NewEndpointJSON[FindingResponse, FindingUpdateRequest](
	http.MethodPost,
	FindingsUpdatePath,
)

// FindingsDeleteEP deletes a finding by ID.
var FindingsDeleteEP = srpc.NewEndpointJSON[FindingDeleteResponse, FindingDeleteRequest](
	http.MethodPost,
	FindingsDeletePath,
)

type (
	// Annotation attaches tags, notes, and a highlight color to a RoundTripID.
	Annotation struct {
		RoundTripID RoundTripID
		Tags        []string
		Note        string
		Color       string
		Author      string
		UpdatedAt   time.Time
	}

	// AnnotationsSnapshot is a versioned snapshot of all entry annotations.
	AnnotationsSnapshot struct {
		Version     uint64
		Annotations []Annotation
	}

	// AnnotationsListRequest lists all annotations.
	AnnotationsListRequest struct{}

	// AnnotationsEventsRequest subscribes to live annotation updates.
	AnnotationsEventsRequest struct{}

	// AnnotationUpsertRequest creates or updates an annotation.
	AnnotationUpsertRequest struct {
		RoundTripID RoundTripID
		Tags        []string
		Note        string
		Color       string
		Author      string
	}

	// AnnotationResponse returns a single annotation.
	AnnotationResponse struct {
		Annotation Annotation
	}

	// AnnotationDeleteRequest deletes an annotation by RoundTripID.
	AnnotationDeleteRequest struct {
		RoundTripID RoundTripID
	}

	// AnnotationDeleteResponse acknowledges annotation deletion.
	AnnotationDeleteResponse struct{}

	// Finding represents a human- or AI-reported security issue linked to history evidence.
	Finding struct {
		ID           int64
		Title        string
		Severity     string // critical, high, medium, low, info
		Status       string // open, confirmed, false_positive
		Summary      string
		EvidenceIDs  []RoundTripID
		ReproRequest string
		Author       string
		CreatedAt    time.Time
		UpdatedAt    time.Time
	}

	// FindingsSnapshot is a versioned snapshot of all findings.
	FindingsSnapshot struct {
		Version  uint64
		Findings []Finding
	}

	// FindingsListRequest lists all findings.
	FindingsListRequest struct{}

	// FindingsEventsRequest subscribes to live finding updates.
	FindingsEventsRequest struct{}

	// FindingCreateRequest logs a new finding.
	FindingCreateRequest struct {
		Title        string
		Severity     string
		Status       string
		Summary      string
		EvidenceIDs  []RoundTripID
		ReproRequest string
		Author       string
	}

	// FindingUpdateRequest updates fields on an existing finding.
	FindingUpdateRequest struct {
		ID           int64
		Title        string
		Severity     string
		Status       string
		Summary      string
		EvidenceIDs  []RoundTripID
		ReproRequest string
	}

	// FindingResponse returns a single finding.
	FindingResponse struct {
		Finding Finding
	}

	// FindingDeleteRequest deletes a finding by ID.
	FindingDeleteRequest struct {
		ID int64
	}

	// FindingDeleteResponse acknowledges finding deletion.
	FindingDeleteResponse struct{}
)
