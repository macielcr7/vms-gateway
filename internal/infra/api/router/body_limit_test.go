package router

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type bodyLimitLoginHandler struct {
	openapi.ServerInterface
	received []string
}

func (h *bodyLimitLoginHandler) PostV1AuthLogin(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	h.received = append(h.received, string(body))
	c.Status(http.StatusNoContent)
}

func TestControlBodyLimitBeforeOpenAPI(t *testing.T) {
	valid := `{"username":"example","password":"sample"}`
	cfg := config.Config{HTTPMaxBodyBytes: len(valid) + 1}
	handler := &bodyLimitLoginHandler{}
	r := NewEngine(cfg, apishared.Dependencies{}, handler)

	for _, tt := range []struct {
		name    string
		body    string
		chunked bool
		status  int
		code    string
	}{
		{"fixed below limit", valid, false, http.StatusNoContent, ""},
		{"fixed at limit", valid + " ", false, http.StatusNoContent, ""},
		{"fixed above limit", valid + "  ", false, http.StatusRequestEntityTooLarge, "payload_too_large"},
		{"chunked below limit", valid, true, http.StatusNoContent, ""},
		{"chunked at limit", valid + " ", true, http.StatusNoContent, ""},
		{"chunked above limit", valid + "  ", true, http.StatusRequestEntityTooLarge, "payload_too_large"},
		{"invalid JSON within budget", "{", false, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := len(handler.received)
			var reader io.Reader = strings.NewReader(tt.body)
			if tt.chunked {
				reader = struct{ io.Reader }{reader}
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", reader)
			req.Header.Set("Content-Type", "application/json")
			if tt.chunked {
				req.TransferEncoding = []string{"chunked"}
			}
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tt.status {
				t.Fatalf("status = %d, want %d, response = %s", res.Code, tt.status, res.Body)
			}
			if tt.code != "" && !strings.Contains(res.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("want error code %q, response = %s", tt.code, res.Body)
			}
			if tt.status == http.StatusNoContent {
				if len(handler.received) != before+1 || handler.received[before] != tt.body {
					t.Fatalf("handler received %q, want one new body %q", handler.received, tt.body)
				}
			} else if len(handler.received) != before {
				t.Fatal("rejected request reached handler")
			}
		})
	}
}

func TestControlBodyLimitImportAndMediaRoutes(t *testing.T) {
	router := gin.New()
	router.Use(limitControlBodies(config.Config{HTTPMaxBodyBytes: 4, HTTPMaxImportBytes: 8}))
	handle := func(c *gin.Context) {
		_, _ = io.Copy(c.Writer, c.Request.Body)
	}
	router.POST("/v1/database/cameras/import-jobs", handle)
	router.POST("/v1/database/dvrs/import-jobs", handle)
	router.POST("/v1/vms/dvrs/import-jobs", handle)
	router.POST("/v1/auth/refresh", handle)
	router.POST("/internal/v1/engine/recordings/complete", handle)
	router.POST("/go2rtc/api/webrtc", handle)
	router.GET("/v1/vms/recordings/:id/video", handle)
	router.GET("/v1/database/cameras", handle)

	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/v1/database/cameras/import-jobs", "12345678", http.StatusOK},
		{http.MethodPost, "/v1/database/dvrs/import-jobs", "12345678", http.StatusOK},
		{http.MethodPost, "/v1/vms/dvrs/import-jobs", "123456789", http.StatusRequestEntityTooLarge},
		{http.MethodPost, "/v1/auth/refresh", "12345", http.StatusRequestEntityTooLarge},
		{http.MethodPost, "/internal/v1/engine/recordings/complete", "1234", http.StatusOK},
		{http.MethodPost, "/internal/v1/engine/recordings/complete", "12345", http.StatusRequestEntityTooLarge},
		{http.MethodPost, "/go2rtc/api/webrtc", "123456789", http.StatusOK},
		{http.MethodGet, "/v1/vms/recordings/1/video", "", http.StatusOK},
		{http.MethodGet, "/v1/database/cameras", "12345", http.StatusRequestEntityTooLarge},
	} {
		t.Run(tt.method+" "+tt.path+" "+tt.body, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tt.status {
				t.Fatalf("status = %d, want %d, response = %s", res.Code, tt.status, res.Body)
			}
			if tt.status == http.StatusOK && res.Body.String() != tt.body {
				t.Fatalf("body = %q, want %q", res.Body.String(), tt.body)
			}
		})
	}
}

func TestControlBodyReadRejections(t *testing.T) {
	for _, tt := range []struct {
		name, method, path, sent, code string
		maxBytes, status               int
	}{
		{"incomplete body within byte budget", http.MethodPost, "/v1/auth/login", "{", "request_timeout", 10, http.StatusRequestTimeout},
		{"incomplete body above byte budget", http.MethodPost, "/v1/auth/login", "", "payload_too_large", 4, http.StatusRequestEntityTooLarge},
		{"incomplete body on control GET", http.MethodGet, "/healthz", "", "request_timeout", 10, http.StatusRequestTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.Use(limitControlBodies(config.Config{HTTPMaxBodyBytes: tt.maxBytes, HTTPBodyReadTimeout: 150 * time.Millisecond}))
			r.Handle(tt.method, tt.path, func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			server := httptest.NewServer(r)
			defer server.Close()

			addr := server.Listener.Addr().String()
			conn, err := net.DialTimeout("tcp", addr, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nContent-Length: 10\r\nContent-Type: application/json\r\n\r\n%s", tt.method, tt.path, addr, tt.sent); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(conn)
			res, err := http.ReadResponse(reader, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tt.status || !strings.Contains(string(body), `"code":"`+tt.code+`"`) {
				t.Fatalf("status = %d, response = %s", res.StatusCode, body)
			}

			// Rejection must release the HTTP/1 connection even when the client
			// leaves an incomplete body open and net/http tries to drain it.
			if _, err := reader.ReadByte(); err != io.EOF {
				t.Fatalf("expected connection to close, got %v", err)
			}
		})
	}
}
