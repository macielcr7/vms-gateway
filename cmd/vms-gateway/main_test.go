package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestMainPackageCompiles(t *testing.T) {}

func TestProbeReadiness(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  int
		wantErr bool
	}{
		{name: "ready", status: http.StatusOK},
		{name: "draining or dependency unavailable", status: http.StatusServiceUnavailable, wantErr: true},
		{name: "redirect is not readiness", status: http.StatusTemporaryRedirect, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/readyz" {
					t.Errorf("unexpected probe %s %s", r.Method, r.URL.Path)
				}
				if tt.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/should-not-follow")
				}
				w.WriteHeader(tt.status)
			}))
			defer server.Close()
			_, rawPort, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(rawPort)
			if err != nil {
				t.Fatal(err)
			}
			if err := probeReadiness(context.Background(), port); (err != nil) != tt.wantErr {
				t.Fatalf("probe error = %v, want error = %v", err, tt.wantErr)
			}
		})
	}
}
