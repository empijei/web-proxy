package history

import (
	"context"
	"database/sql"
	"errors"
	"iter"
	"net/http"
	"sync/atomic"

	"github.com/empijei/chans"
	"github.com/empijei/srpc"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/ui"
)

const maxHistorySSESubscribers = 64

func toMetadataStream(ctx context.Context, src <-chan Entry) <-chan ui.HistoryMetadataResponse {
	out := make(chan ui.HistoryMetadataResponse)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-src:
				if !ok {
					return
				}
				select {
				case out <- e.Metadata:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

// RegisterAPI registers the history endpoints on the API.
//
// MUST be called only once per Recorder.
func (r *Recorder) RegisterAPI(ctx context.Context, mux srpc.Mux) {
	evts := toMetadataStream(ctx, r.Events())
	buf := chans.Unbound(ctx.Done(), evts, 1024, func(aboveThreshold bool) {
		if aboveThreshold {
			l.Warnf("UI can't keep up with history metadata!")
			return
		}
		l.Infof("UI resumed keeping up")
	})
	multi := chans.NewMulticast(ctx.Done(), buf)
	var activeSubs atomic.Int64

	ui.HistoryMetadataEP.Register(mux, func(ctx context.Context, _ ui.HistoryMetadataRequest) (iter.Seq2[ui.HistoryMetadataResponse, error], error) {
		if activeSubs.Add(1) > maxHistorySSESubscribers {
			activeSubs.Add(-1)
			return nil, &srpc.WireError{
				Code: http.StatusTooManyRequests,
				Msg:  "too many concurrent history SSE subscribers",
			}
		}
		r.mu.Lock()
		sub := multi.Subscribe(ctx.Done(), 1)
		prev := toMetadataStream(ctx, r.unsafeGetUntilLast(ctx))
		r.mu.Unlock()
		all := chans.Concat(ctx.Done(), prev, sub)
		return func(yield func(ui.HistoryMetadataResponse, error) bool) {
			defer activeSubs.Add(-1)
			for {
				select {
				case <-ctx.Done():
					return
				case v, ok := <-all:
					if !ok {
						return
					}
					if !yield(v, nil) {
						return
					}
				}
			}
		}, nil
	})

	ui.HistoryEntryEP.Register(mux, func(ctx context.Context, req ui.HistoryEntryRequest) (ui.HistoryEntryResponse, error) {
		e, err := r.Get(ctx, req.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ui.HistoryEntryResponse{}, &srpc.WireError{
					Code: http.StatusNotFound,
					Msg:  "history entry not found",
				}
			}
			return ui.HistoryEntryResponse{}, err
		}
		return ui.HistoryEntryResponse{
			Metadata:         e.Metadata,
			OriginalRequest:  e.OriginalRequest(),
			EditedRequest:    e.EditedRequest(),
			OriginalResponse: e.OriginalResponse(),
			EditedResponse:   e.EditedResponse(),
		}, nil
	})

	ui.HistorySearchEP.Register(mux, func(ctx context.Context, req ui.HistorySearchRequest) (ui.HistorySearchResponse, error) {
		return r.Search(ctx, req)
	})

	ui.HistorySitemapEP.Register(mux, func(ctx context.Context, req ui.HistorySitemapRequest) (ui.HistorySitemapResponse, error) {
		return r.Sitemap(ctx, req)
	})

	ui.HistoryDiffEP.Register(mux, func(ctx context.Context, req ui.HistoryDiffRequest) (ui.HistoryDiffResponse, error) {
		a, err := r.Get(ctx, req.ID1)
		if err != nil {
			return ui.HistoryDiffResponse{}, &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  "first history entry not found",
			}
		}
		b, err := r.Get(ctx, req.ID2)
		if err != nil {
			return ui.HistoryDiffResponse{}, &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  "second history entry not found",
			}
		}
		return CompareEntries(a, b, req.Variant), nil
	})
}
