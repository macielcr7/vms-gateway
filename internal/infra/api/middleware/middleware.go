package middleware

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

type ctxKey string

const (
	ctxKeyParams        ctxKey = "params"
	ctxKeyCorrelationID ctxKey = "correlation_id"
	ctxKeyRequestID     ctxKey = "request_id"
	ctxKeyUserID        ctxKey = "user_id"
	ctxKeyRoleID        ctxKey = "role_id"
	ctxKeyCondominiumID ctxKey = "condominium_id"
	ctxKeySessionID     ctxKey = "session_id"
	ctxKeyClientIP      ctxKey = "client_ip"
)

const syndicRoleID uint64 = 4

func WithParams(r *http.Request, params map[string]string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKeyParams, params))
}

func Param(r *http.Request, name string) string {
	if m, ok := r.Context().Value(ctxKeyParams).(map[string]string); ok {
		return m[name]
	}
	return ""
}

func CorrelationID(r *http.Request) string {
	return CorrelationIDFromContext(r.Context())
}

func RequestID(r *http.Request) string {
	return RequestIDFromContext(r.Context())
}

func WithCorrelationID(ctx context.Context, correlationID string) context.Context {
	correlationID = strings.TrimSpace(correlationID)
	if correlationID == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyCorrelationID, correlationID)
}

func CorrelationIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyCorrelationID).(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func UserID(r *http.Request) uint64 {
	if v, ok := r.Context().Value(ctxKeyUserID).(uint64); ok {
		return v
	}
	return 0
}

func RoleID(r *http.Request) uint64 {
	if v, ok := r.Context().Value(ctxKeyRoleID).(uint64); ok {
		return v
	}
	return 0
}

func SessionID(r *http.Request) uint64 {
	if v, ok := r.Context().Value(ctxKeySessionID).(uint64); ok {
		return v
	}
	return 0
}

func CondominiumID(r *http.Request) uint64 {
	if v, ok := r.Context().Value(ctxKeyCondominiumID).(uint64); ok {
		return v
	}
	return 0
}

func RequestContext(r *http.Request) requestcontext.RequestContext {
	return requestcontext.RequestContext{
		CorrelationID:  CorrelationID(r),
		RequestID:      RequestID(r),
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
		SourceService:  "vms-gateway",
		UserID:         UserID(r),
		RoleID:         RoleID(r),
		CondominiumID:  CondominiumID(r),
		IP:             ClientIP(r),
		UserAgent:      r.UserAgent(),
	}.Normalize()
}

type Limiter interface {
	Allow(key string, now time.Time) bool
}

type MetricsCollector interface {
	Observe(route, method string, status int, dur time.Duration)
	Handler() http.Handler
	PrometheusText() string
	ObserveEngineRoute(operation, result string)
	ObserveEngineRouteRetry(operation string)
	SetEnginesReady(count int)
}

type RBACChecker interface {
	HasPermission(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, perm string, now time.Time) (bool, error)
}

type Middlewares struct {
	cfg            config.Config
	tokenVerifier  interfaces.AccessTokenVerifier
	authSessions   authsessionrepo.Repository
	rbacChecker    RBACChecker
	metrics        MetricsCollector
	publicLimiter  Limiter
	authLimiter    Limiter
	authAdmission  Limiter
	publicMedia    Limiter
	trustedProxies []netip.Prefix
}

func New(cfg config.Config, tokenVerifier interfaces.AccessTokenVerifier, authSessions authsessionrepo.Repository, rbac RBACChecker, collector MetricsCollector, publicLimiter, authLimiter, publicMediaLimiter Limiter, authAdmissionLimiter ...Limiter) Middlewares {
	m := Middlewares{
		cfg:            cfg,
		tokenVerifier:  tokenVerifier,
		authSessions:   authSessions,
		rbacChecker:    rbac,
		metrics:        collector,
		publicLimiter:  publicLimiter,
		authLimiter:    authLimiter,
		publicMedia:    publicMediaLimiter,
		trustedProxies: parseTrustedProxyCIDRs(cfg.TrustedProxyCIDRs),
	}
	if len(authAdmissionLimiter) > 0 {
		m.authAdmission = authAdmissionLimiter[0]
	}
	return m
}

func (m Middlewares) WrapPublic(next http.Handler) http.Handler {
	return m.wrapPublic("public", m.publicLimiter, func(r *http.Request) string {
		return ClientIP(r)
	}, next)
}

func (m Middlewares) WrapPublicNoRateLimit(routeName string, next http.Handler) http.Handler {
	return m.wrapPublic(routeName, nil, nil, next)
}

func (m Middlewares) WrapPublicMedia(routeName string, keyFn func(*http.Request) string, next http.Handler) http.Handler {
	return m.wrapPublic(routeName, m.publicMedia, keyFn, next)
}

func (m Middlewares) wrapPublic(routeName string, limiter Limiter, keyFn func(*http.Request) string, next http.Handler) http.Handler {
	middlewares := []func(http.Handler) http.Handler{
		m.recover(),
		m.correlationAndRequestID(),
		m.clientIP(),
		m.logging(routeName),
	}
	if limiter != nil && keyFn != nil {
		middlewares = append(middlewares, m.rateLimitWith(limiter, keyFn))
	}
	return chain(next,
		middlewares...,
	)
}

func (m Middlewares) WrapAuth(routeName string, permission string, next http.Handler) http.Handler {
	return m.WrapAuthWithFallback(routeName, permission, next, nil)
}

// WrapAuthWithFallback runs the alternate authentication flow on unauthorized access credentials.
func (m Middlewares) WrapAuthWithFallback(routeName, permission string, next, unauthorizedFallback http.Handler) http.Handler {
	return chain(next,
		m.recover(),
		m.correlationAndRequestID(),
		m.clientIP(),
		m.logging(routeName),
		m.auth(routeName, unauthorizedFallback),
		m.rateLimitAuthenticated(routeName),
		m.rbac(permission),
	)
}

func (m Middlewares) WrapInternal(routeName string, next http.Handler) http.Handler {
	return chain(next,
		m.recover(),
		m.correlationAndRequestID(),
		m.clientIP(),
		m.logging(routeName),
		m.engineCallbackAuth(),
	)
}

func (m Middlewares) AllowAuthOperation(scope, key string, now time.Time) bool {
	if m.authLimiter == nil {
		return true
	}
	return m.authLimiter.Allow(authOperationRateLimitKey(scope, key), now)
}

func PublicMediaSessionRateLimitKey(routeName string, sessionID uint64, ip string) string {
	normalizedIP := normalizeIPForKey(ip)
	if normalizedIP == "" {
		normalizedIP = "unknown"
	}
	normalizedRoute := strings.TrimSpace(routeName)
	if normalizedRoute == "" {
		normalizedRoute = "public.media"
	}
	return "route:" + normalizedRoute + "|session:" + fmtUint(sessionID) + "|ip:" + normalizedIP
}

func PublicMediaFallbackRateLimitKey(routeName, scope, ip string) string {
	normalizedIP := normalizeIPForKey(ip)
	if normalizedIP == "" {
		normalizedIP = "unknown"
	}
	normalizedRoute := strings.TrimSpace(routeName)
	if normalizedRoute == "" {
		normalizedRoute = "public.media"
	}
	normalizedScope := strings.TrimSpace(scope)
	if normalizedScope == "" {
		normalizedScope = "generic"
	}
	return "route:" + normalizedRoute + "|scope:" + normalizedScope + "|ip:" + normalizedIP
}

func chain(h http.Handler, m ...func(http.Handler) http.Handler) http.Handler {
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	return h
}

func (m Middlewares) recover() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if rec == http.ErrAbortHandler {
						panic(rec)
					}
					_ = json.NewEncoder(os.Stderr).Encode(map[string]any{
						"ts":             time.Now().UTC().Format(time.RFC3339Nano),
						"route":          r.URL.Path,
						"method":         r.Method,
						"correlation_id": CorrelationID(r),
						"request_id":     RequestID(r),
						"panic":          rec,
						"stack":          string(debug.Stack()),
					})
					WriteError(w, http.StatusInternalServerError, "internal_error", "panic", nil)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func (m Middlewares) correlationAndRequestID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cid := strings.TrimSpace(r.Header.Get("X-Correlation-Id"))
			if cid == "" {
				cid = newID()
			}
			rid := strings.TrimSpace(r.Header.Get("X-Request-Id"))
			if rid == "" {
				rid = newID()
			}

			ctx := context.WithValue(r.Context(), ctxKeyCorrelationID, cid)
			ctx = context.WithValue(ctx, ctxKeyRequestID, rid)
			span := oteltrace.SpanFromContext(ctx)
			if span != nil && span.IsRecording() {
				span.SetAttributes(
					attribute.String("correlation_id", cid),
					attribute.String("request_id", rid),
				)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (m Middlewares) clientIP() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := resolveClientIP(r, m.trustedProxies)
			ctx := context.WithValue(r.Context(), ctxKeyClientIP, ip)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (m Middlewares) logging(route string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			cw := &captureStatusWriter{ResponseWriter: w, status: 200}
			defer func() {
				rec := recover()
				elapsed := time.Since(start)
				line := map[string]any{
					"ts":             time.Now().UTC().Format(time.RFC3339Nano),
					"route":          route,
					"method":         r.Method,
					"path":           r.URL.Path,
					"status":         cw.status,
					"latency_ms":     elapsed.Milliseconds(),
					"correlation_id": CorrelationID(r),
					"request_id":     RequestID(r),
				}
				if rec == http.ErrAbortHandler {
					line["connection_aborted"] = true
				}
				_ = json.NewEncoder(os.Stdout).Encode(line)
				if m.metrics != nil {
					m.metrics.Observe(route, r.Method, cw.status, elapsed)
				}
				if rec != nil {
					panic(rec)
				}
			}()
			next.ServeHTTP(cw, r)
		})
	}
}

type captureStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *captureStatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *captureStatusWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *captureStatusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *captureStatusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffered, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.status = http.StatusSwitchingProtocols
	}
	return conn, buffered, err
}

func (w *captureStatusWriter) Push(target string, opts *http.PushOptions) error {
	pusher, ok := w.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, opts)
}

func (m Middlewares) rateLimitWith(lim Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	if lim == nil {
		return func(next http.Handler) http.Handler { return next }
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			if !lim.Allow(key, time.Now().UTC()) {
				WriteError(w, http.StatusTooManyRequests, "rate_limited", "too many requests", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (m Middlewares) rateLimitAuthenticated(routeName string) func(http.Handler) http.Handler {
	return m.rateLimitWith(m.authLimiter, func(r *http.Request) string {
		return authRouteRateLimitKey(routeName, r)
	})
}

func (m Middlewares) auth(routeName string, unauthorizedFallback http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			unauthorized := func(message string) {
				if unauthorizedFallback != nil {
					unauthorizedFallback.ServeHTTP(w, r)
					return
				}
				WriteError(w, http.StatusUnauthorized, "unauthorized", message, nil)
			}
			if m.tokenVerifier == nil {
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "auth dependency unavailable", nil)
				return
			}
			if m.authSessions == nil {
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "session dependency unavailable", nil)
				return
			}

			tok := m.accessTokenFromRequest(r)
			if tok == "" {
				unauthorized("missing auth token")
				return
			}
			now := time.Now().UTC()
			sess, err := m.tokenVerifier.VerifyAccessToken(tok, now)
			if err != nil {
				unauthorized("invalid token")
				return
			}
			if m.authAdmission != nil && !m.authAdmission.Allow(authAdmissionRateLimitKey(routeName, sess.SessionID, sess.UserID), now) {
				WriteError(w, http.StatusTooManyRequests, "rate_limited", "too many requests", nil)
				return
			}
			activeSession, err := m.authSessions.GetSession(r.Context(), RequestContext(r), sess.SessionID)
			if err != nil {
				if errors.Is(err, interfaces.ErrNotFound) || errors.Is(err, interfaces.ErrUnauthorized) {
					unauthorized("invalid token")
					return
				}
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "session dependency unavailable", nil)
				return
			}
			if !activeSession.IsActive || (!activeSession.ExpiresAt.IsZero() && !activeSession.ExpiresAt.After(now)) ||
				activeSession.UserID != sess.UserID || activeSession.SessionID != sess.SessionID {
				unauthorized("invalid token")
				return
			}
			if activeSession.RoleID == syndicRoleID && activeSession.CondominiumID == 0 {
				unauthorized("invalid token")
				return
			}
			if activeSession.ForcePasswordChange {
				switch routeName {
				case "auth.me.get", "auth.me.password.change", "auth.logout":
				default:
					WriteError(w, http.StatusForbidden, "password_change_required", "password change required", nil)
					return
				}
			}

			ctx := context.WithValue(r.Context(), ctxKeyUserID, activeSession.UserID)
			ctx = context.WithValue(ctx, ctxKeyRoleID, activeSession.RoleID)
			ctx = context.WithValue(ctx, ctxKeyCondominiumID, activeSession.CondominiumID)
			ctx = context.WithValue(ctx, ctxKeySessionID, activeSession.SessionID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (m Middlewares) accessTokenFromRequest(r *http.Request) string {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return strings.TrimSpace(authz[len("bearer "):])
	}

	cookieName := strings.TrimSpace(m.cfg.AuthAccessCookieName)
	if cookieName == "" {
		return ""
	}

	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(cookie.Value)
}

func (m Middlewares) rbac(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if permission == "" {
				next.ServeHTTP(w, r)
				return
			}
			if m.rbacChecker == nil {
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "rbac dependency unavailable", nil)
				return
			}
			ok, err := m.rbacChecker.HasPermission(r.Context(), RequestContext(r), RoleID(r), permission, time.Now().UTC())
			if err != nil {
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "rbac dependency unavailable", nil)
				return
			}
			if !ok {
				WriteError(w, http.StatusForbidden, "forbidden", "missing permission", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (m Middlewares) engineCallbackAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			expected := strings.TrimSpace(m.cfg.EngineCallbackSecret)
			if expected == "" {
				WriteError(w, http.StatusServiceUnavailable, "unavailable", "engine callback auth unavailable", nil)
				return
			}

			actual := internalSharedSecret(r)
			if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
				WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid engine callback secret", nil)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func internalSharedSecret(r *http.Request) string {
	if actual := strings.TrimSpace(r.Header.Get("X-Engine-Callback-Secret")); actual != "" {
		return actual
	}

	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return ""
	}

	return strings.TrimSpace(authz[len("bearer "):])
}

func ClientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	if ip, ok := r.Context().Value(ctxKeyClientIP).(string); ok && ip != "" {
		return ip
	}
	if ip, ok := parseClientIP(r.RemoteAddr); ok {
		return ip.String()
	}
	return "unknown"
}

func resolveClientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	peer, ok := parseClientIP(r.RemoteAddr)
	if !ok {
		return "unknown"
	}
	if !isTrustedProxy(peer, trustedProxies) {
		return peer.String()
	}

	forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if forwarded == "" {
		return peer.String()
	}
	parts := strings.Split(forwarded, ",")
	chain := make([]netip.Addr, 0, len(parts))
	for _, part := range parts {
		addr, valid := parseClientIP(strings.TrimSpace(part))
		if !valid {
			return peer.String()
		}
		chain = append(chain, addr)
	}

	client := peer
	for i := len(chain) - 1; i >= 0; i-- {
		if !isTrustedProxy(client, trustedProxies) {
			break
		}
		client = chain[i]
	}
	return client.String()
}

func parseTrustedProxyCIDRs(cidrs []string) []netip.Prefix {
	trusted := make([]netip.Prefix, 0, len(cidrs))
	for _, value := range cidrs {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err == nil {
			trusted = append(trusted, prefix.Masked())
		}
	}
	return trusted
}

func isTrustedProxy(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func parseClientIP(value string) (netip.Addr, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	} else if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
	}
	ip, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.WithZone("").Unmap(), true
}

func normalizeIPForKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if ip, ok := parseClientIP(value); ok {
		return ip.String()
	}
	return "unknown"
}

func AuthLoginRateLimitKey(username, ip string) string {
	normalizedUsername := strings.ToLower(strings.TrimSpace(username))
	normalizedIP := normalizeIPForKey(ip)

	parts := make([]string, 0, 2)
	if normalizedUsername != "" {
		parts = append(parts, "user:"+digestRateLimitKeyPart(normalizedUsername))
	}
	if normalizedIP != "" {
		parts = append(parts, "ip:"+normalizedIP)
	}
	if len(parts) == 0 {
		return "anonymous"
	}
	return strings.Join(parts, "|")
}

func AuthRefreshRateLimitKey(refreshToken, ip string) string {
	normalizedToken := strings.TrimSpace(refreshToken)
	normalizedIP := normalizeIPForKey(ip)

	parts := make([]string, 0, 2)
	if normalizedToken != "" {
		parts = append(parts, "refresh:"+digestRateLimitKeyPart(normalizedToken))
	}
	if normalizedIP != "" {
		parts = append(parts, "ip:"+normalizedIP)
	}
	if len(parts) == 0 {
		return "anonymous"
	}
	return strings.Join(parts, "|")
}

func authOperationRateLimitKey(scope, key string) string {
	normalizedScope := strings.TrimSpace(scope)
	if normalizedScope == "" {
		normalizedScope = "auth"
	}
	normalizedKey := strings.TrimSpace(key)
	if normalizedKey == "" {
		return "scope:" + normalizedScope
	}
	return "scope:" + normalizedScope + "|" + normalizedKey
}

func authRouteRateLimitKey(routeName string, r *http.Request) string {
	normalizedRoute := strings.TrimSpace(routeName)
	if normalizedRoute == "" {
		normalizedRoute = "auth"
	}

	parts := []string{"route:" + normalizedRoute}
	switch {
	case SessionID(r) != 0:
		parts = append(parts, "session:"+fmtUint(SessionID(r)))
	case UserID(r) != 0:
		parts = append(parts, "user:"+fmtUint(UserID(r)))
	default:
		ip := normalizeIPForKey(ClientIP(r))
		if ip == "" {
			parts = append(parts, "anonymous")
		} else {
			parts = append(parts, "ip:"+ip)
		}
	}
	return strings.Join(parts, "|")
}

func authAdmissionRateLimitKey(routeName string, sessionID, userID uint64) string {
	route := strings.TrimSpace(routeName)
	if route == "" {
		route = "auth"
	}
	switch {
	case sessionID != 0:
		return "route:" + route + "|session:" + fmtUint(sessionID)
	case userID != 0:
		return "route:" + route + "|user:" + fmtUint(userID)
	default:
		return "route:" + route + "|anonymous"
	}
}

func digestRateLimitKeyPart(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func fmtUint(v uint64) string {
	var buf [20]byte
	i := len(buf)
	if v == 0 {
		return "0"
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + (v % 10))
		v /= 10
	}
	return string(buf[i:])
}
