// Package collab manages shared human and AI-agent annotations and security findings backed by SQLite.
package collab

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/collab/internal/collabdb"
	"github.com/empijei/web-proxy/ui"
)

const maxSSESubscribers = 64

var (
	validSeverities = []string{"critical", "high", "medium", "low", "info"}
	validStatuses   = []string{"open", "confirmed", "false_positive"}
)

// Service manages persisted history annotations and security findings with live SSE broadcasting.
type Service struct {
	queries *collabdb.Queries
	now     func() time.Time
	closed  chan struct{}
	once    sync.Once

	mu          sync.Mutex
	annVersion  uint64
	findVersion uint64
	nextSubID   uint64
	annSubs     map[uint64]chan ui.AnnotationsSnapshot
	findSubs    map[uint64]chan ui.FindingsSnapshot
}

// NewService initializes the collab SQLite schema on db and returns a Service.
func NewService(ctx context.Context, db *sql.DB) (*Service, error) {
	if _, err := db.ExecContext(ctx, collabdb.Schema); err != nil {
		return nil, fmt.Errorf("init collab schema: %w", err)
	}
	return &Service{
		queries:  collabdb.New(db),
		now:      time.Now,
		closed:   make(chan struct{}),
		annSubs:  make(map[uint64]chan ui.AnnotationsSnapshot),
		findSubs: make(map[uint64]chan ui.FindingsSnapshot),
	}, nil
}

// Stop closes all SSE subscribers cleanly.
func (s *Service) Stop() {
	s.once.Do(func() {
		close(s.closed)
	})
}

func cleanTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]struct{}{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func annotationFromDB(row collabdb.HistoryAnnotation) ui.Annotation {
	var tags []string
	_ = json.Unmarshal([]byte(row.TagsJson), &tags)
	if tags == nil {
		tags = []string{}
	}
	return ui.Annotation{
		RoundTripID: ui.RoundTripID(row.RoundTripID), //nolint:gosec // IDs are non-negative.
		Tags:        tags,
		Note:        row.Note,
		Color:       row.Color,
		Author:      row.Author,
		UpdatedAt:   row.UpdatedAt,
	}
}

func findingFromDB(row collabdb.Finding) ui.Finding {
	var evidence []ui.RoundTripID
	_ = json.Unmarshal([]byte(row.EvidenceIdsJson), &evidence)
	if evidence == nil {
		evidence = []ui.RoundTripID{}
	}
	return ui.Finding{
		ID:           row.ID,
		Title:        row.Title,
		Severity:     row.Severity,
		Status:       row.Status,
		Summary:      row.Summary,
		EvidenceIDs:  evidence,
		ReproRequest: row.ReproRequest,
		Author:       row.Author,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}

// ListAnnotations returns a versioned snapshot of all entry annotations.
func (s *Service) ListAnnotations(ctx context.Context) (ui.AnnotationsSnapshot, error) {
	rows, err := s.queries.ListAnnotations(ctx)
	if err != nil {
		return ui.AnnotationsSnapshot{}, fmt.Errorf("list annotations: %w", err)
	}
	items := make([]ui.Annotation, len(rows))
	for i, row := range rows {
		items[i] = annotationFromDB(row)
	}
	s.mu.Lock()
	ver := s.annVersion
	s.mu.Unlock()
	return ui.AnnotationsSnapshot{Version: ver, Annotations: items}, nil
}

func (s *Service) broadcastAnnotations(ctx context.Context) {
	rows, err := s.queries.ListAnnotations(ctx)
	if err != nil {
		return
	}
	items := make([]ui.Annotation, len(rows))
	for i, row := range rows {
		items[i] = annotationFromDB(row)
	}
	s.mu.Lock()
	s.annVersion++
	snap := ui.AnnotationsSnapshot{Version: s.annVersion, Annotations: items}
	for _, ch := range s.annSubs {
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- snap:
		default:
		}
	}
	s.mu.Unlock()
}

// UpsertAnnotation creates or updates an annotation on a RoundTripID.
func (s *Service) UpsertAnnotation(ctx context.Context, req ui.AnnotationUpsertRequest) (ui.Annotation, error) {
	if req.RoundTripID == 0 {
		return ui.Annotation{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "round_trip_id must be non-zero",
		}
	}
	tags := cleanTags(req.Tags)
	tagsJSON, err := json.Marshal(tags)
	if err != nil {
		return ui.Annotation{}, fmt.Errorf("marshal tags: %w", err)
	}
	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = "human"
	}
	row, err := s.queries.UpsertAnnotation(ctx, collabdb.UpsertAnnotationParams{
		RoundTripID: int64(req.RoundTripID), //nolint:gosec // IDs are non-negative.
		TagsJson:    string(tagsJSON),
		Note:        strings.TrimSpace(req.Note),
		Color:       strings.TrimSpace(req.Color),
		Author:      author,
		UpdatedAt:   s.now(),
	})
	if err != nil {
		return ui.Annotation{}, fmt.Errorf("upsert annotation: %w", err)
	}
	s.broadcastAnnotations(ctx)
	return annotationFromDB(row), nil
}

// DeleteAnnotation removes an annotation for a RoundTripID.
func (s *Service) DeleteAnnotation(ctx context.Context, id ui.RoundTripID) error {
	if err := s.queries.DeleteAnnotation(ctx, int64(id)); err != nil { //nolint:gosec // IDs are non-negative.
		return fmt.Errorf("delete annotation %d: %w", id, err)
	}
	s.broadcastAnnotations(ctx)
	return nil
}

// ListFindings returns a versioned snapshot of all persisted findings.
func (s *Service) ListFindings(ctx context.Context) (ui.FindingsSnapshot, error) {
	rows, err := s.queries.ListFindings(ctx)
	if err != nil {
		return ui.FindingsSnapshot{}, fmt.Errorf("list findings: %w", err)
	}
	items := make([]ui.Finding, len(rows))
	for i, row := range rows {
		items[i] = findingFromDB(row)
	}
	s.mu.Lock()
	ver := s.findVersion
	s.mu.Unlock()
	return ui.FindingsSnapshot{Version: ver, Findings: items}, nil
}

func (s *Service) broadcastFindings(ctx context.Context) {
	rows, err := s.queries.ListFindings(ctx)
	if err != nil {
		return
	}
	items := make([]ui.Finding, len(rows))
	for i, row := range rows {
		items[i] = findingFromDB(row)
	}
	s.mu.Lock()
	s.findVersion++
	snap := ui.FindingsSnapshot{Version: s.findVersion, Findings: items}
	for _, ch := range s.findSubs {
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- snap:
		default:
		}
	}
	s.mu.Unlock()
}

func normalizeSeverity(sev string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(sev))
	if s == "" {
		return "info", nil
	}
	if !slices.Contains(validSeverities, s) {
		return "", &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("invalid severity %q (want one of: %s)", sev, strings.Join(validSeverities, ", ")),
		}
	}
	return s, nil
}

func normalizeStatus(st string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(st))
	if s == "" {
		return "open", nil
	}
	if !slices.Contains(validStatuses, s) {
		return "", &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("invalid status %q (want one of: %s)", st, strings.Join(validStatuses, ", ")),
		}
	}
	return s, nil
}

// CreateFinding persists a new finding and notifies SSE subscribers.
func (s *Service) CreateFinding(ctx context.Context, req ui.FindingCreateRequest) (ui.Finding, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return ui.Finding{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "finding title is required",
		}
	}
	sev, err := normalizeSeverity(req.Severity)
	if err != nil {
		return ui.Finding{}, err
	}
	st, err := normalizeStatus(req.Status)
	if err != nil {
		return ui.Finding{}, err
	}
	evidence := req.EvidenceIDs
	if evidence == nil {
		evidence = []ui.RoundTripID{}
	}
	evJSON, err := json.Marshal(evidence)
	if err != nil {
		return ui.Finding{}, fmt.Errorf("marshal evidence IDs: %w", err)
	}
	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = "human"
	}
	now := s.now()
	row, err := s.queries.InsertFinding(ctx, collabdb.InsertFindingParams{
		Title:           title,
		Severity:        sev,
		Status:          st,
		Summary:         strings.TrimSpace(req.Summary),
		EvidenceIdsJson: string(evJSON),
		ReproRequest:    req.ReproRequest,
		Author:          author,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		return ui.Finding{}, fmt.Errorf("insert finding: %w", err)
	}
	s.broadcastFindings(ctx)
	return findingFromDB(row), nil
}

// UpdateFinding updates an existing finding and notifies SSE subscribers.
func (s *Service) UpdateFinding(ctx context.Context, req ui.FindingUpdateRequest) (ui.Finding, error) {
	existing, err := s.queries.GetFinding(ctx, req.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ui.Finding{}, &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  fmt.Sprintf("finding %d not found", req.ID),
			}
		}
		return ui.Finding{}, fmt.Errorf("get finding %d: %w", req.ID, err)
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = existing.Title
	}
	sev := existing.Severity
	if strings.TrimSpace(req.Severity) != "" {
		sev, err = normalizeSeverity(req.Severity)
		if err != nil {
			return ui.Finding{}, err
		}
	}
	st := existing.Status
	if strings.TrimSpace(req.Status) != "" {
		st, err = normalizeStatus(req.Status)
		if err != nil {
			return ui.Finding{}, err
		}
	}
	summary := req.Summary
	if summary == "" {
		summary = existing.Summary
	}
	evJSON := existing.EvidenceIdsJson
	if req.EvidenceIDs != nil {
		b, err := json.Marshal(req.EvidenceIDs)
		if err != nil {
			return ui.Finding{}, fmt.Errorf("marshal evidence IDs: %w", err)
		}
		evJSON = string(b)
	}
	repro := req.ReproRequest
	if repro == "" {
		repro = existing.ReproRequest
	}

	row, err := s.queries.UpdateFinding(ctx, collabdb.UpdateFindingParams{
		Title:           title,
		Severity:        sev,
		Status:          st,
		Summary:         summary,
		EvidenceIdsJson: evJSON,
		ReproRequest:    repro,
		UpdatedAt:       s.now(),
		ID:              req.ID,
	})
	if err != nil {
		return ui.Finding{}, fmt.Errorf("update finding %d: %w", req.ID, err)
	}
	s.broadcastFindings(ctx)
	return findingFromDB(row), nil
}

// DeleteFinding removes a finding by ID and notifies SSE subscribers.
func (s *Service) DeleteFinding(ctx context.Context, id int64) error {
	if err := s.queries.DeleteFinding(ctx, id); err != nil {
		return fmt.Errorf("delete finding %d: %w", id, err)
	}
	s.broadcastFindings(ctx)
	return nil
}

// RegisterAPI registers all annotation and finding endpoints on mux.
func (s *Service) RegisterAPI(mux srpc.Mux) {
	s.registerAnnotationsAPI(mux)
	s.registerFindingsAPI(mux)
}

func (s *Service) registerAnnotationsAPI(mux srpc.Mux) {
	ui.AnnotationsListEP.Register(mux, func(ctx context.Context, _ ui.AnnotationsListRequest) (ui.AnnotationsSnapshot, error) {
		return s.ListAnnotations(ctx)
	})

	ui.AnnotationsEventsEP.Register(mux, func(ctx context.Context, _ ui.AnnotationsEventsRequest) (iter.Seq2[ui.AnnotationsSnapshot, error], error) {
		initial, err := s.ListAnnotations(ctx)
		if err != nil {
			return nil, err
		}
		ch := make(chan ui.AnnotationsSnapshot, 1)
		s.mu.Lock()
		if len(s.annSubs) >= maxSSESubscribers {
			s.mu.Unlock()
			return nil, &srpc.WireError{
				Code: http.StatusTooManyRequests,
				Msg:  "too many concurrent annotations SSE subscribers",
			}
		}
		s.nextSubID++
		subID := s.nextSubID
		s.annSubs[subID] = ch
		ch <- initial
		s.mu.Unlock()

		return func(yield func(ui.AnnotationsSnapshot, error) bool) {
			defer func() {
				s.mu.Lock()
				delete(s.annSubs, subID)
				s.mu.Unlock()
			}()
			for {
				select {
				case <-ctx.Done():
					return
				case <-s.closed:
					return
				case snap := <-ch:
					if !yield(snap, nil) {
						return
					}
				}
			}
		}, nil
	})

	ui.AnnotationsUpsertEP.Register(mux, func(ctx context.Context, req ui.AnnotationUpsertRequest) (ui.AnnotationResponse, error) {
		ann, err := s.UpsertAnnotation(ctx, req)
		if err != nil {
			return ui.AnnotationResponse{}, err
		}
		return ui.AnnotationResponse{Annotation: ann}, nil
	})

	ui.AnnotationsDeleteEP.Register(mux, func(ctx context.Context, req ui.AnnotationDeleteRequest) (ui.AnnotationDeleteResponse, error) {
		if err := s.DeleteAnnotation(ctx, req.RoundTripID); err != nil {
			return ui.AnnotationDeleteResponse{}, err
		}
		return ui.AnnotationDeleteResponse{}, nil
	})
}

func (s *Service) registerFindingsAPI(mux srpc.Mux) {
	ui.FindingsListEP.Register(mux, func(ctx context.Context, _ ui.FindingsListRequest) (ui.FindingsSnapshot, error) {
		return s.ListFindings(ctx)
	})

	ui.FindingsEventsEP.Register(mux, func(ctx context.Context, _ ui.FindingsEventsRequest) (iter.Seq2[ui.FindingsSnapshot, error], error) {
		initial, err := s.ListFindings(ctx)
		if err != nil {
			return nil, err
		}
		ch := make(chan ui.FindingsSnapshot, 1)
		s.mu.Lock()
		if len(s.findSubs) >= maxSSESubscribers {
			s.mu.Unlock()
			return nil, &srpc.WireError{
				Code: http.StatusTooManyRequests,
				Msg:  "too many concurrent findings SSE subscribers",
			}
		}
		s.nextSubID++
		subID := s.nextSubID
		s.findSubs[subID] = ch
		ch <- initial
		s.mu.Unlock()

		return func(yield func(ui.FindingsSnapshot, error) bool) {
			defer func() {
				s.mu.Lock()
				delete(s.findSubs, subID)
				s.mu.Unlock()
			}()
			for {
				select {
				case <-ctx.Done():
					return
				case <-s.closed:
					return
				case snap := <-ch:
					if !yield(snap, nil) {
						return
					}
				}
			}
		}, nil
	})

	ui.FindingsCreateEP.Register(mux, func(ctx context.Context, req ui.FindingCreateRequest) (ui.FindingResponse, error) {
		f, err := s.CreateFinding(ctx, req)
		if err != nil {
			return ui.FindingResponse{}, err
		}
		return ui.FindingResponse{Finding: f}, nil
	})

	ui.FindingsUpdateEP.Register(mux, func(ctx context.Context, req ui.FindingUpdateRequest) (ui.FindingResponse, error) {
		f, err := s.UpdateFinding(ctx, req)
		if err != nil {
			return ui.FindingResponse{}, err
		}
		return ui.FindingResponse{Finding: f}, nil
	})

	ui.FindingsDeleteEP.Register(mux, func(ctx context.Context, req ui.FindingDeleteRequest) (ui.FindingDeleteResponse, error) {
		if err := s.DeleteFinding(ctx, req.ID); err != nil {
			return ui.FindingDeleteResponse{}, err
		}
		return ui.FindingDeleteResponse{}, nil
	})
}
