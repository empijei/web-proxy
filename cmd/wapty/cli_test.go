package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ui/api"
)

func TestRemoteEndpointBearerToken(t *testing.T) {
	a := tst.Go(t)

	mux := http.NewServeMux()
	ui.ScopeListEP.Register(mux, func(_ context.Context, _ ui.ScopeListRequest) (ui.ScopeListResponse, error) {
		return ui.ScopeListResponse{
			Rules: []ui.ScopeRule{{ID: 1, HostPattern: "example.com", Enabled: true}},
		}, nil
	})

	srv := httptest.NewServer(api.WithAuth("super-secret-token", mux))
	t.Cleanup(srv.Close)

	// Without token, call must be rejected.
	unauthRPC := a.Do(remoteEndpoint(srv.URL, "", &ui.ScopeListEP))
	_, err := unauthRPC(t.Context(), ui.ScopeListRequest{})
	a.Be(err != nil)

	// With wrong token, call must be rejected.
	wrongRPC := a.Do(remoteEndpoint(srv.URL, "wrong-token", &ui.ScopeListEP))
	_, err = wrongRPC(t.Context(), ui.ScopeListRequest{})
	a.Be(err != nil)

	// With matching token (and trailing slash on origin), call must succeed.
	authRPC := a.Do(remoteEndpoint(srv.URL+"/", "super-secret-token", &ui.ScopeListEP))
	res := a.Do(authRPC(t.Context(), ui.ScopeListRequest{}))
	a.Is(1, len(res.Rules))
	a.Is("example.com", res.Rules[0].HostPattern)
}
