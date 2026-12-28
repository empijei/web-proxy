package history

import (
	"context"
	"database/sql"
	"errors"
	"iter"
	"net/http"

	"github.com/empijei/chans"
	"github.com/empijei/srpc"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/ui"
)

// RegisterAPI registers the history endpoints on the API.
//
// MUST be called only once per Recorder.
func (r *Recorder) RegisterAPI(ctx context.Context, mux srpc.Mux) {
	evts := r.Events()
	buf := chans.Unbound(ctx.Done(), evts, 1024, func(aboveThreshold bool) {
		if aboveThreshold {
			l.Warnf("UI can't keep up with history metadata!")
			return
		}
		l.Infof("UI resumed keeping up")
	})
	multi := chans.NewMulticast(ctx.Done(), buf)

	ui.HistoryMetadataEP.Register(mux, func(ctx context.Context, _ ui.HistoryMetadataRequest) (iter.Seq2[ui.HistoryMetadataResponse, error], error) {
		r.mu.Lock()
		sub := multi.Subscribe(ctx.Done(), 1)
		prev := r.unsafeGetUntilLast(ctx)
		r.mu.Unlock()
		all := chans.Concat(ctx.Done(), prev, sub)
		return func(yield func(ui.HistoryMetadataResponse, error) bool) {
			for {
				select {
				case <-ctx.Done():
					return
				case v, ok := <-all:
					if !ok {
						return
					}
					if !yield(v.Metadata, nil) {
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
