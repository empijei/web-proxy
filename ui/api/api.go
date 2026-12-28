// Package api implements the UI API.
package api

import (
	"context"
	"net/http"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/history"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/ui"
)

// Setup registers the API and CA download endpoints on the given mux.
func Setup(ctx context.Context, mux srpc.Mux, r *history.Recorder, caCertPEM []byte) {
	r.RegisterAPI(ctx, mux)
	if len(caCertPEM) > 0 {
		mux.HandleFunc("GET "+ui.CACertPath, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-x509-ca-cert")
			w.Header().Set("Content-Disposition", `attachment; filename="wapty-ca.crt"`)
			if _, err := w.Write(caCertPEM); err != nil {
				l.Errorf("Write CA certificate response: %v", err)
			}
		})
	}
}
