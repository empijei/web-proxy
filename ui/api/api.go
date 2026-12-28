// Package api implements the UI API.
package api

import (
	"context"
	"net/http"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/agent"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/export"
	"github.com/empijei/web-proxy/fuzzer"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/mcp"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/rewrite"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ws"
)

// Services groups the optional backend services exposed over the UI HTTP mux.
type Services struct {
	History       *history.Recorder
	Scope         *scope.Manager
	Intercept     *intercept.Engine
	Repeater      *repeater.Service
	Rewrite       *rewrite.Engine
	Fuzzer        *fuzzer.Service
	Collab        *collab.Service
	WS            *ws.Recorder
	Agent         *agent.Service
	MCP           *mcp.Server
	Session       func() ui.SessionInfoResponse
	SwitchSession func(ctx context.Context, projectName string) (ui.SessionInfoResponse, error)
	CACertPEM     []byte
}

// Setup registers all configured sRPC API, MCP, export, and CA download endpoints on mux.
func Setup(ctx context.Context, mux srpc.Mux, svc Services) {
	registerCoreServices(ctx, mux, svc)
	registerExportAndDownload(mux, svc)
}

func registerCoreServices(ctx context.Context, mux srpc.Mux, svc Services) {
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
	if svc.Rewrite != nil {
		svc.Rewrite.RegisterAPI(mux)
	}
	if svc.Fuzzer != nil {
		svc.Fuzzer.RegisterAPI(mux)
	}
	if svc.Collab != nil {
		svc.Collab.RegisterAPI(mux)
	}
	if svc.WS != nil {
		svc.WS.RegisterAPI(mux)
	}
	if svc.Agent != nil {
		svc.Agent.RegisterAPI(mux)
	}
	if svc.MCP != nil {
		h := svc.MCP.Handler()
		mux.HandleFunc(ui.MCPPath, h.ServeHTTP)
	}
	if svc.Session != nil {
		ui.SessionInfoEP.Register(mux, func(_ context.Context, _ ui.SessionInfoRequest) (ui.SessionInfoResponse, error) {
			return svc.Session(), nil
		})
	}
	if svc.SwitchSession != nil {
		ui.SessionSwitchEP.Register(mux, func(ctx context.Context, req ui.SessionSwitchRequest) (ui.SessionInfoResponse, error) {
			return svc.SwitchSession(ctx, req.ProjectName)
		})
	}
}

func registerExportAndDownload(mux srpc.Mux, svc Services) {
	if svc.History != nil {
		mux.HandleFunc("GET "+ui.ExportHARPath, func(w http.ResponseWriter, r *http.Request) {
			data, err := export.BuildHAR(r.Context(), svc.History)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="wapty-history.har"`)
			if _, err := w.Write(data); err != nil {
				l.Errorf("Write HAR export: %v", err)
			}
		})
	}
	if svc.Collab != nil {
		mux.HandleFunc("GET "+ui.ExportReportPath, func(w http.ResponseWriter, r *http.Request) {
			md, err := export.BuildMarkdownReport(r.Context(), svc.History, svc.Collab)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="wapty-report.md"`)
			if _, err := w.Write([]byte(md)); err != nil {
				l.Errorf("Write Markdown report export: %v", err)
			}
		})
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
