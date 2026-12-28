// Package api implements the UI API.
package api

import (
	"context"
	"net/http"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/agent"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/mcp"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

// Services groups the optional backend services exposed over the UI HTTP mux.
type Services struct {
	History   *history.Recorder
	Scope     *scope.Manager
	Intercept *intercept.Engine
	Repeater  *repeater.Service
	Collab    *collab.Service
	Agent     *agent.Service
	MCP       *mcp.Server
	CACertPEM []byte
}

// Setup registers all configured sRPC API, MCP, and CA download endpoints on mux.
func Setup(ctx context.Context, mux srpc.Mux, svc Services) {
	if svc.History != nil {
		svc.History.RegisterAPI(ctx, mux)
	}
	if svc.Scope != nil {
		svc.Scope.RegisterAPI(mux)
	}
	if svc.Intercept != nil {
		svc.Intercept.RegisterAPI(mux)
	}
	if svc.Repeater != nil {
		svc.Repeater.RegisterAPI(mux)
	}
	if svc.Collab != nil {
		svc.Collab.RegisterAPI(mux)
	}
	if svc.Agent != nil {
		svc.Agent.RegisterAPI(mux)
	}
	if svc.MCP != nil {
		h := svc.MCP.Handler()
		mux.HandleFunc(ui.MCPPath, h.ServeHTTP)
	}
	if len(svc.CACertPEM) > 0 {
		mux.HandleFunc("GET "+ui.CACertPath, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-x509-ca-cert")
			w.Header().Set("Content-Disposition", `attachment; filename="wapty-ca.crt"`)
			if _, err := w.Write(svc.CACertPEM); err != nil {
				l.Errorf("Write CA certificate response: %v", err)
			}
		})
	}
}
