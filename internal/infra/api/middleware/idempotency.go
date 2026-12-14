package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

const idempotencyScopePrefix = "gateway:v2:"

const ctxKeyIdempotencyRoute ctxKey = "idempotency_route"

type idempotencyRoute struct {
	Pattern string
	Targets map[string]string
}

// WithIdempotencyRoute attaches the matched route and its effective path parameters.
func WithIdempotencyRoute(r *http.Request, pattern string, targets map[string]string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKeyIdempotencyRoute, idempotencyRoute{pattern, targets}))
}

// IdempotencyPolicy describes endpoint-specific checks and response handling on replay.
type IdempotencyPolicy struct {
	AuthorizeReplay func(r *http.Request, body json.RawMessage) *HTTPError
	OneTimeResponse bool
	// TransactionalReceipt means a successful handler has committed its own receipt.
	TransactionalReceipt bool
}

// Idempotent deduplicates a command after authentication and route authorization.
func Idempotent(cfg config.Config, repo idempotencykeyrepo.Repository, operation string, next JSONHandler) JSONHandler {
	return IdempotentWithPolicy(cfg, repo, operation, IdempotencyPolicy{}, next)
}

// IdempotentWithPolicy applies the endpoint's replay policy to a deduplicated command.
func IdempotentWithPolicy(cfg config.Config, repo idempotencykeyrepo.Repository, operation string, policy IdempotencyPolicy, next JSONHandler) JSONHandler {
	return func(r *http.Request) (int, any, *HTTPError) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			return next(r)
		}
		if repo == nil {
			return 0, nil, &HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "idempotency dependency unavailable"}
		}

		scope, httpErr := scopedIdempotency(r, operation)
		if httpErr != nil {
			return 0, nil, httpErr
		}
		var hash string
		var reused bool
		if body, ok := r.Body.(*requestbody.Buffer); ok {
			hash, reused = body.Hash()
		}
		if !reused {
			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				return 0, nil, &HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "invalid body"}
			}
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			hash = requestHash(bodyBytes)
		}

		rctx := RequestContext(r)
		// The Database uses RequestID as the owner token. Retry attempts need distinct
		// tokens even when a client carries the same X-Request-Id across attempts.
		rctx.RequestID = newID()
		st, cached, err := repo.AcquireIdempotencyKey(r.Context(), rctx, scope, key, hash, uint32(cfg.IdempotencyTTLSeconds))
		if err != nil {
			return 0, nil, &HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "idempotency dependency unavailable"}
		}

		switch st {
		case idempotencykeyrepo.AcquireStatusAlreadyCompleted:
			return replayIdempotentResponse(r, policy, cached)
		case idempotencykeyrepo.AcquireStatusOutcomeUnknown:
			return 0, nil, &HTTPError{Status: http.StatusConflict, Code: "idempotency_outcome_unknown", Message: "previous execution has no confirmed outcome"}
		case idempotencykeyrepo.AcquireStatusHashMismatch:
			return 0, nil, &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "idempotency key reused with different payload"}
		case idempotencykeyrepo.AcquireStatusAlreadyInProgress:
			return 0, nil, &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "idempotency key already in progress"}
		case idempotencykeyrepo.AcquireStatusAcquired:
			// continue
		default:
			return 0, nil, &HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "idempotency status unknown"}
		}

		// Persist the start before the handler can commit an effect.
		if err := repo.BeginIdempotencyExecution(r.Context(), rctx, scope, key); err != nil {
			return 0, nil, &HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "idempotency execution could not start"}
		}
		if policy.TransactionalReceipt {
			r = r.WithContext(idempotencykeyrepo.WithExecution(r.Context(), idempotencykeyrepo.Execution{
				Scope: scope, Key: key, OwnerToken: rctx.RequestID,
			}))
		}

		status, resp, httpErr := next(r)
		if policy.TransactionalReceipt && httpErr == nil && status >= 200 && status < 300 {
			return status, resp, nil
		}
		var finalResp any
		if httpErr != nil {
			status = httpErr.Status
		}
		if !policy.OneTimeResponse {
			finalResp = resp
			if httpErr != nil {
				finalResp = ErrorResponse{Error: ErrorBody{Code: httpErr.Code, Message: httpErr.Message, Details: httpErr.Details}}
			}
		}

		env, ok := wrapIdempotencyEnvelope(status, finalResp)
		if !ok {
			slog.Warn("idempotency response could not be captured", "operation", operation, "request_id", rctx.RequestID)
			return status, resp, httpErr
		}
		timeout := cfg.IdempotencyWriteTimeout
		if timeout <= 0 {
			timeout = 2 * time.Second
		}
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
		defer cancel()
		if err := repo.CompleteIdempotencyKey(writeCtx, rctx, scope, key, env, status >= http.StatusInternalServerError); err != nil {
			slog.Warn("idempotency completion failed", "operation", operation, "request_id", rctx.RequestID)
		}

		return status, resp, httpErr
	}
}

func scopedIdempotency(r *http.Request, operation string) (string, *HTTPError) {
	actorKind, actorID := "user", UserID(r)
	if actorID == 0 {
		actorKind = "service_account"
		actorID = (session.Session{SessionID: SessionID(r)}).ServiceAccountID()
	}
	if actorID == 0 {
		return "", &HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing authenticated principal"}
	}
	route, ok := r.Context().Value(ctxKeyIdempotencyRoute).(idempotencyRoute)
	if !ok || route.Pattern == "" {
		return "", &HTTPError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "missing idempotency route"}
	}

	material := struct {
		ActorKind     string
		ActorID       uint64
		CondominiumID uint64
		Method        string
		Operation     string
		Route         idempotencyRoute
	}{actorKind, actorID, CondominiumID(r), r.Method, operation, route}
	encoded, err := json.Marshal(material)
	if err != nil {
		return "", &HTTPError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "invalid idempotency scope"}
	}
	sum := sha256.Sum256(encoded)
	// An unpadded, single-case base32 SHA-256 digest leaves room for the version
	// prefix in the Database's VARCHAR(64) under its case-insensitive collation.
	return idempotencyScopePrefix + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]), nil
}

func replayIdempotentResponse(r *http.Request, policy IdempotencyPolicy, cached map[string]any) (int, any, *HTTPError) {
	status, body, ok := unwrapIdempotencyEnvelope(cached)
	if !ok {
		return 0, nil, &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "idempotency already completed (missing cached response)"}
	}
	success := status >= 200 && status < 300
	if success && policy.AuthorizeReplay != nil {
		if httpErr := policy.AuthorizeReplay(r, body); httpErr != nil {
			return 0, nil, httpErr
		}
	}
	receipt, _ := cached[idempotencykeyrepo.ServiceAccountSecretIssued].(bool)
	if policy.OneTimeResponse || (policy.TransactionalReceipt && receipt) {
		if success {
			return 0, nil, &HTTPError{Status: http.StatusConflict, Code: "secret_already_issued", Message: "client secret was issued with the original response"}
		}
		return 0, nil, &HTTPError{Status: status, Code: "idempotent_request_failed", Message: "original idempotent request failed"}
	}
	if body == nil {
		return status, nil, nil
	}
	return status, body, nil
}

func wrapIdempotencyEnvelope(status int, resp any) (map[string]any, bool) {
	out := map[string]any{
		"__http_status": float64(status),
	}

	if resp == nil {
		out["__http_body_empty"] = true
		return out, true
	}

	b, err := json.Marshal(resp)
	if err != nil {
		return nil, false
	}

	if string(b) == "null" {
		out["__http_body_empty"] = true
		return out, true
	}

	// The Database maps structured values through protobuf Struct, which represents
	// numbers as doubles. Keep JSON exact so 64-bit resource IDs survive a replay.
	out["__http_body_json"] = string(b)
	return out, true
}

func unwrapIdempotencyEnvelope(cached map[string]any) (status int, body json.RawMessage, ok bool) {
	rawStatus, ok := cached["__http_status"]
	if !ok {
		return 0, nil, false
	}
	switch t := rawStatus.(type) {
	case float64:
		status = int(t)
	case int:
		status = t
	default:
		return 0, nil, false
	}
	if status < 200 || status > 599 {
		return 0, nil, false
	}

	if v, ok := cached["__http_body_empty"].(bool); ok && v {
		return status, nil, true
	}

	rawBody, ok := cached["__http_body_json"].(string)
	if !ok || !json.Valid([]byte(rawBody)) {
		return 0, nil, false
	}
	return status, json.RawMessage(rawBody), true
}

func requestHash(body []byte) string {
	return requestbody.CanonicalHash(body)
}
