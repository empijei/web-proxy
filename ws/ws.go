package ws

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"iter"
	"sync"
	"time"

	"github.com/empijei/srpc"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ws/internal/wsdb"
)

const (
	defaultWSLimit = 500
	subBufSize     = 64
)

// Recorder persists captured WebSocket frames in SQLite and streams them over SSE.
type Recorder struct {
	queries *wsdb.Queries

	mu     sync.Mutex
	subs   map[chan ui.WSMessage]struct{}
	closed bool
}

// NewRecorder initializes the ws_messages schema on db and returns a live Recorder.
func NewRecorder(ctx context.Context, db *sql.DB) (*Recorder, error) {
	if _, err := db.ExecContext(ctx, wsdb.Schema); err != nil {
		return nil, fmt.Errorf("init ws schema: %w", err)
	}
	return &Recorder{
		queries: wsdb.New(db),
		subs:    make(map[chan ui.WSMessage]struct{}),
	}, nil
}

// Stop closes all active SSE subscriber channels.
func (r *Recorder) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	for ch := range r.subs {
		close(ch)
		delete(r.subs, ch)
	}
}

// Record persists a single WebSocket frame and fans it out to live subscribers.
func (r *Recorder) Record(ctx context.Context, msg ui.WSMessage) (ui.WSMessage, error) {
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now().UTC()
	}
	row, err := r.queries.InsertWSMessage(ctx, wsdb.InsertWSMessageParams{
		StreamID:    msg.StreamID,
		Host:        msg.Host,
		Path:        msg.Path,
		Direction:   msg.Direction,
		Opcode:      msg.Opcode,
		Payload:     msg.Payload,
		PayloadSize: msg.PayloadSize,
		IsBinary:    msg.IsBinary,
		Timestamp:   msg.Timestamp,
	})
	if err != nil {
		return ui.WSMessage{}, fmt.Errorf("insert ws message: %w", err)
	}
	saved := toUIMessage(row)

	r.mu.Lock()
	for ch := range r.subs {
		select {
		case ch <- saved:
		default:
		}
	}
	r.mu.Unlock()
	return saved, nil
}

// ObserveStream consumes teed client->server and server->client WebSocket byte streams
// and records every parsed frame.
func (r *Recorder) ObserveStream(ctx context.Context, streamID, host, path string, c2s, s2c io.Reader) {
	var wg sync.WaitGroup
	recordDir := func(dir string, src io.Reader) {
		defer wg.Done()
		ReadFrames(src, func(f Frame) {
			_, err := r.Record(ctx, ui.WSMessage{
				StreamID:    streamID,
				Host:        host,
				Path:        path,
				Direction:   dir,
				Opcode:      f.Opcode,
				Payload:     formatFramePayload(f),
				PayloadSize: int64(len(f.Payload)),
				IsBinary:    f.IsBinary,
				Timestamp:   time.Now().UTC(),
			})
			if err != nil {
				l.Errorf("Record WS frame: %v", err)
			}
		})
	}
	wg.Add(2)
	go recordDir(ui.WSDirectionClientToServer, c2s)
	go recordDir(ui.WSDirectionServerToClient, s2c)
	wg.Wait()
}

// List returns persisted WebSocket frames matching req.
func (r *Recorder) List(ctx context.Context, req ui.WSListRequest) ([]ui.WSMessage, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = defaultWSLimit
	}
	rows, err := r.queries.ListWSMessages(ctx, wsdb.ListWSMessagesParams{
		Column1: req.Host,
		Column2: sql.NullString{String: req.Host, Valid: true},
		Limit:   int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list ws messages: %w", err)
	}
	out := make([]ui.WSMessage, len(rows))
	for i, row := range rows {
		out[i] = toUIMessage(row)
	}
	return out, nil
}

func (r *Recorder) subscribe() (chan ui.WSMessage, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, false
	}
	ch := make(chan ui.WSMessage, subBufSize)
	r.subs[ch] = struct{}{}
	return ch, true
}

func (r *Recorder) unsubscribe(ch chan ui.WSMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.subs[ch]; ok {
		delete(r.subs, ch)
		close(ch)
	}
}

// RegisterAPI registers WebSocket list and live SSE stream endpoints on mux.
func (r *Recorder) RegisterAPI(mux srpc.Mux) {
	ui.WSListEP.Register(mux, func(ctx context.Context, req ui.WSListRequest) (ui.WSListResponse, error) {
		msgs, err := r.List(ctx, req)
		if err != nil {
			return ui.WSListResponse{}, err
		}
		return ui.WSListResponse{Messages: msgs}, nil
	})

	ui.WSMessagesEP.Register(mux, func(ctx context.Context, req ui.WSListRequest) (iter.Seq2[ui.WSMessage, error], error) {
		ch, ok := r.subscribe()
		if !ok {
			return func(func(ui.WSMessage, error) bool) {}, nil
		}
		existing, err := r.List(ctx, req)
		if err != nil {
			r.unsubscribe(ch)
			return nil, err
		}
		return func(yield func(ui.WSMessage, error) bool) {
			defer r.unsubscribe(ch)
			var lastID int64
			for _, m := range existing {
				lastID = m.ID
				if !yield(m, nil) {
					return
				}
			}
			for {
				select {
				case <-ctx.Done():
					return
				case m, open := <-ch:
					if !open {
						return
					}
					if m.ID <= lastID {
						continue
					}
					if !yield(m, nil) {
						return
					}
				}
			}
		}, nil
	})
}

func toUIMessage(row wsdb.WsMessage) ui.WSMessage {
	return ui.WSMessage{
		ID:          row.ID,
		StreamID:    row.StreamID,
		Host:        row.Host,
		Path:        row.Path,
		Direction:   row.Direction,
		Opcode:      row.Opcode,
		Payload:     row.Payload,
		PayloadSize: row.PayloadSize,
		IsBinary:    row.IsBinary,
		Timestamp:   row.Timestamp,
	}
}
