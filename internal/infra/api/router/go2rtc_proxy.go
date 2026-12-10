package router

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/liveplayer"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func registerGo2RTCProxyRoute(r *gin.Engine, mw middleware.Middlewares, cfg config.Config, deps apishared.Dependencies) error {
	targetRaw := strings.TrimSpace(cfg.Go2rtcProxyTargetURL)
	if targetRaw == "" {
		return nil
	}

	target, err := url.Parse(targetRaw)
	if err != nil {
		return err
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		baseTransport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	transport := baseTransport.Clone()
	headersTimeout := cfg.MediaUpstreamHeadersTimeout
	if headersTimeout <= 0 {
		headersTimeout = 5 * time.Second
	}
	transport.ResponseHeaderTimeout = headersTimeout
	httpLimit, wsLimit := cfg.MediaLiveHTTPMaxConcurrent, cfg.MediaWebSocketMaxConcurrent
	if httpLimit <= 0 {
		httpLimit = 64
	}
	if wsLimit <= 0 {
		wsLimit = 64
	}
	transport.MaxConnsPerHost = httpLimit + wsLimit
	proxy.Transport = transport
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		query := req.URL.Query()
		stripGo2RTCAccessQuery(query)
		req.URL.RawQuery = query.Encode()
		req.URL.Path = joinURLPath(target.Path, strings.TrimPrefix(req.URL.Path, "/go2rtc"))
		if req.URL.RawPath != "" {
			req.URL.RawPath = joinURLPath(target.EscapedPath(), strings.TrimPrefix(req.URL.RawPath, "/go2rtc"))
		}
		if req.Header.Get("X-Forwarded-Host") == "" && req.Host != "" {
			req.Header.Set("X-Forwarded-Host", req.Host)
		}
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		if err := rewriteGo2RTCEntryResponse(resp); err != nil {
			return err
		}
		applyGo2RTCResponseSecurityHeaders(resp, cfg.LivePlayerFrameAncestors)
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, req *http.Request, err error) {
		middleware.WriteError(w, http.StatusBadGateway, "bad_gateway", "go2rtc proxy unavailable", nil)
	}

	handler := mw.WrapPublicMedia("gateway.go2rtc.proxy", go2RTCProxyRateLimitKey, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !authorizeGo2RTCProxyRequest(cfg, req) {
			middleware.WriteError(w, http.StatusForbidden, "forbidden", "invalid_go2rtc_access", nil)
			return
		}
		kind := middleware.MediaLiveHTTP
		if strings.EqualFold(strings.TrimSpace(req.Header.Get("Upgrade")), "websocket") {
			kind = middleware.MediaWebSocket
		}
		deps.MediaTransfers.Serve(kind, w, req, proxy.ServeHTTP)
	}))
	r.Any("/go2rtc/*proxyPath", gin.WrapH(handler))
	return nil
}

func go2RTCProxyRateLimitKey(req *http.Request) string {
	if req == nil {
		return middleware.PublicMediaFallbackRateLimitKey("gateway.go2rtc.proxy", "generic", "")
	}

	if sessionID, ok := go2RTCSessionIDFromRequest(req); ok {
		return middleware.PublicMediaSessionRateLimitKey("gateway.go2rtc.proxy", sessionID, middleware.ClientIP(req))
	}
	if isGo2RTCStaticAssetRequest(strings.TrimPrefix(req.URL.Path, "/go2rtc")) {
		return middleware.PublicMediaFallbackRateLimitKey("gateway.go2rtc.proxy", "asset", middleware.ClientIP(req))
	}
	return middleware.PublicMediaFallbackRateLimitKey("gateway.go2rtc.proxy", "generic", middleware.ClientIP(req))
}

func joinURLPath(basePath, extraPath string) string {
	basePath = strings.TrimRight(basePath, "/")
	extraPath = "/" + strings.TrimLeft(extraPath, "/")
	if basePath == "" {
		return extraPath
	}
	return basePath + extraPath
}

func authorizeGo2RTCProxyRequest(cfg config.Config, req *http.Request) bool {
	if req == nil {
		return false
	}

	path := strings.TrimPrefix(req.URL.Path, "/go2rtc")
	if isGo2RTCStaticAssetRequest(path) {
		return true
	}
	if isGo2RTCEntryRequest(path) {
		return authorizeGo2RTCAccessQuery(cfg, req.URL.Query())
	}

	if authorizeGo2RTCAccessQuery(cfg, req.URL.Query()) {
		return true
	}

	return authorizeGo2RTCAccessReferer(cfg, req.Referer())
}

func isGo2RTCStaticAssetRequest(path string) bool {
	path = strings.ToLower(strings.TrimSpace(path))
	switch {
	case strings.HasSuffix(path, ".js"),
		strings.HasSuffix(path, ".css"),
		strings.HasSuffix(path, ".map"),
		strings.HasSuffix(path, ".svg"),
		strings.HasSuffix(path, ".png"),
		strings.HasSuffix(path, ".jpg"),
		strings.HasSuffix(path, ".jpeg"),
		strings.HasSuffix(path, ".gif"),
		strings.HasSuffix(path, ".ico"),
		strings.HasSuffix(path, ".webp"),
		strings.HasSuffix(path, ".woff"),
		strings.HasSuffix(path, ".woff2"),
		strings.HasSuffix(path, ".ttf"),
		strings.HasSuffix(path, ".eot"),
		strings.HasSuffix(path, ".json"),
		strings.HasSuffix(path, ".webmanifest"):
		return true
	default:
		return false
	}
}

func authorizeGo2RTCAccessReferer(cfg config.Config, referer string) bool {
	referer = strings.TrimSpace(referer)
	if referer == "" {
		return false
	}

	refURL, err := url.Parse(referer)
	if err != nil {
		return false
	}
	if !isGo2RTCEntryRequest(strings.TrimPrefix(refURL.Path, "/go2rtc")) {
		return false
	}
	return authorizeGo2RTCAccessQuery(cfg, refURL.Query())
}

func go2RTCSessionIDFromRequest(req *http.Request) (uint64, bool) {
	if req == nil {
		return 0, false
	}
	if sessionID, err := parsePositiveUint(req.URL.Query().Get("vms_session_id")); err == nil {
		return sessionID, true
	}
	return go2RTCSessionIDFromReferer(req.Referer())
}

func go2RTCSessionIDFromReferer(referer string) (uint64, bool) {
	referer = strings.TrimSpace(referer)
	if referer == "" {
		return 0, false
	}

	refURL, err := url.Parse(referer)
	if err != nil {
		return 0, false
	}
	sessionID, err := parsePositiveUint(refURL.Query().Get("vms_session_id"))
	if err != nil {
		return 0, false
	}
	return sessionID, true
}

func authorizeGo2RTCAccessQuery(cfg config.Config, query url.Values) bool {
	streamID := strings.TrimSpace(query.Get("src"))
	sessionID, err := parsePositiveUint(query.Get("vms_session_id"))
	if err != nil {
		return false
	}
	expiresUnix, err := parsePositiveInt64(query.Get("vms_expires"))
	if err != nil {
		return false
	}
	if time.Now().UTC().After(time.Unix(expiresUnix, 0).UTC()) {
		return false
	}
	token := strings.TrimSpace(query.Get("vms_access_token"))
	return liveplayer.VerifyGo2RTCAccessToken(cfg.LiveStreamPlayerURLSecret, sessionID, streamID, expiresUnix, token)
}

func stripGo2RTCAccessQuery(query url.Values) {
	query.Del("vms_session_id")
	query.Del("vms_expires")
	query.Del("vms_access_token")
}

func isGo2RTCEntryRequest(path string) bool {
	switch strings.TrimSpace(path) {
	case "/stream.html", "/api/stream.mjpeg", "/api/stream.mp4":
		return true
	default:
		return false
	}
}

func parsePositiveUint(raw string) (uint64, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || value == 0 {
		return 0, fmt.Errorf("invalid uint")
	}
	return value, nil
}

func parsePositiveInt64(raw string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid int64")
	}
	return value, nil
}

func applyGo2RTCResponseSecurityHeaders(resp *http.Response, frameAncestors []string) {
	if resp == nil {
		return
	}

	resp.Header.Del("X-Frame-Options")
	resp.Header.Set("Referrer-Policy", "same-origin")

	frameAncestorsValue := buildFrameAncestorsDirective(frameAncestors)
	if frameAncestorsValue == "" {
		return
	}

	resp.Header.Set(
		"Content-Security-Policy",
		upsertContentSecurityPolicyDirective(resp.Header.Get("Content-Security-Policy"), "frame-ancestors", frameAncestorsValue),
	)
}

func rewriteGo2RTCEntryResponse(resp *http.Response) error {
	if resp == nil || resp.Request == nil {
		return nil
	}
	if !isGo2RTCEntryRequest(resp.Request.URL.Path) {
		return nil
	}
	if !strings.Contains(strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type"))), "text/html") {
		return nil
	}
	if resp.Body == nil {
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	rewritten := rewriteGo2RTCStreamHTML(body)
	resp.Body = io.NopCloser(bytes.NewReader(rewritten))
	resp.ContentLength = int64(len(rewritten))
	resp.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
	return nil
}

func rewriteGo2RTCStreamHTML(body []byte) []byte {
	const original = "        video.src = new URL('api/ws?src=' + encodeURIComponent(streams[i]), location.href);\n"
	const rewritten = "" +
		"        const wsURL = new URL('api/ws?src=' + encodeURIComponent(streams[i]), location.href);\n" +
		"        for (const key of ['vms_access_token', 'vms_expires', 'vms_session_id']) {\n" +
		"            const value = params.get(key);\n" +
		"            if (value) wsURL.searchParams.set(key, value);\n" +
		"        }\n" +
		"        video.src = wsURL;\n"

	return bytes.Replace(body, []byte(original), []byte(rewritten), 1)
}

func buildFrameAncestorsDirective(frameAncestors []string) string {
	if len(frameAncestors) == 0 {
		return ""
	}

	values := make([]string, 0, len(frameAncestors))
	for _, item := range frameAncestors {
		normalized := strings.TrimSpace(item)
		if normalized == "" {
			continue
		}
		values = append(values, normalized)
	}
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, " ")
}

func upsertContentSecurityPolicyDirective(current string, directive string, value string) string {
	current = strings.TrimSpace(current)
	directive = strings.TrimSpace(directive)
	value = strings.TrimSpace(value)
	if directive == "" || value == "" {
		return current
	}

	directives := make([]string, 0, 4)
	replaced := false
	for _, item := range strings.Split(current, ";") {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), strings.ToLower(directive)+" ") || strings.EqualFold(trimmed, directive) {
			directives = append(directives, directive+" "+value)
			replaced = true
			continue
		}
		directives = append(directives, trimmed)
	}
	if !replaced {
		directives = append(directives, directive+" "+value)
	}
	return strings.Join(directives, "; ")
}
