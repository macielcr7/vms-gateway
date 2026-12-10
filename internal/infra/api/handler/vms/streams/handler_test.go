package streams

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type trackingLimiter struct {
	keys  []string
	allow bool
}

func (l *trackingLimiter) Allow(key string, _ time.Time) bool {
	l.keys = append(l.keys, key)
	return l.allow
}

func TestHandler_Compiles(t *testing.T) {}

func TestHandler_GetV1VmsStreamsSessionIdPlayer_UsesPublicMediaRateLimiter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	publicLimiter := &trackingLimiter{allow: true}
	publicMediaLimiter := &trackingLimiter{allow: false}
	ctx := handlershared.NewContext(config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}, handlershared.Dependencies{
		PublicLimiter:      publicLimiter,
		PublicMediaLimiter: publicMediaLimiter,
	})
	h := New(ctx)

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	req := httptest.NewRequest(http.MethodGet, "http://example.test/v1/vms/streams/55/player?expires=1&signature=sig", nil)
	req.RemoteAddr = "10.1.2.3:4567"
	req.Header.Set("X-Forwarded-For", "203.0.113.31")
	c.Request = req

	params := openapi.GetV1VmsStreamsSessionIdPlayerParams{
		Expires:   1,
		Signature: "sig",
	}
	h.GetV1VmsStreamsSessionIdPlayer(c, 55, params)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := len(publicLimiter.keys); got != 0 {
		t.Fatalf("public limiter should be bypassed, keys=%v", publicLimiter.keys)
	}
	if got, want := len(publicMediaLimiter.keys), 1; got != want {
		t.Fatalf("public media limiter keys=%v", publicMediaLimiter.keys)
	}
	if got, want := publicMediaLimiter.keys[0], "route:gateway.streams.player|session:55|ip:203.0.113.31"; got != want {
		t.Fatalf("public media limiter key=%q want=%q", got, want)
	}
}
