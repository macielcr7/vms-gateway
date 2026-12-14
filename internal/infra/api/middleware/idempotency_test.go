package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

type capturedIdempotencyRecord struct {
	owner string
	hash  string
	body  map[string]any
}

type fakeIdemRepo struct {
	rows        map[[2]string]capturedIdempotencyRecord
	scopes      []string
	owners      []string
	beginErr    error
	completeErr error
}

func (f *fakeIdemRepo) AcquireIdempotencyKey(_ context.Context, rctx requestcontext.RequestContext, scope, key, requestHash string, _ uint32) (idempotencykeyrepo.AcquireStatus, map[string]any, error) {
	f.scopes = append(f.scopes, scope)
	f.owners = append(f.owners, rctx.RequestID)
	index := [2]string{scope, key}
	row, found := f.rows[index]
	if !found {
		f.rows[index] = capturedIdempotencyRecord{owner: rctx.RequestID, hash: requestHash}
		return idempotencykeyrepo.AcquireStatusAcquired, nil, nil
	}
	if row.hash != requestHash {
		return idempotencykeyrepo.AcquireStatusHashMismatch, nil, nil
	}
	if row.body == nil {
		return idempotencykeyrepo.AcquireStatusAlreadyInProgress, nil, nil
	}
	return idempotencykeyrepo.AcquireStatusAlreadyCompleted, row.body, nil
}

func (f *fakeIdemRepo) BeginIdempotencyExecution(_ context.Context, rctx requestcontext.RequestContext, scope, key string) error {
	if row := f.rows[[2]string{scope, key}]; row.owner != rctx.RequestID {
		return errors.New("wrong owner")
	}
	return f.beginErr
}

func (f *fakeIdemRepo) CompleteIdempotencyKey(_ context.Context, rctx requestcontext.RequestContext, scope, key string, response map[string]any, _ bool) error {
	index := [2]string{scope, key}
	row, found := f.rows[index]
	if !found || row.owner != rctx.RequestID {
		return errors.New("wrong owner")
	}
	row.body = response
	f.rows[index] = row
	return f.completeErr
}

func idempotentRequest(method, body string, userID, sessionID, condominiumID uint64, targets map[string]string) *http.Request {
	r := httptest.NewRequest(method, "/resources", strings.NewReader(body))
	r.Header.Set("Idempotency-Key", "command-1")
	ctx := context.WithValue(r.Context(), ctxKeyUserID, userID)
	ctx = context.WithValue(ctx, ctxKeySessionID, sessionID)
	ctx = context.WithValue(ctx, ctxKeyCondominiumID, condominiumID)
	ctx = context.WithValue(ctx, ctxKeyRequestID, "same-client-request-id")
	return WithIdempotencyRoute(r.WithContext(ctx), "/resources/:parent_id/children/:child_id", targets)
}

func TestIdempotentScopesReplayAndNeverReadsLegacyRecords(t *testing.T) {
	const operation = "gateway.resources.update"
	const original = `{"name":"sample","id":9007199254740993}`
	repo := &fakeIdemRepo{rows: map[[2]string]capturedIdempotencyRecord{
		{operation, "command-1"}: {hash: requestHash([]byte(original)), body: map[string]any{"__http_body": "legacy data"}},
	}}
	calls := 0
	next := func(*http.Request) (int, any, *HTTPError) {
		calls++
		return http.StatusCreated, map[string]any{"id": int64(9007199254740993)}, nil
	}
	cfg := config.Config{IdempotencyTTLSeconds: 60}
	h := Idempotent(cfg, repo, operation, next)

	type requestCase struct {
		name          string
		method        string
		userID        uint64
		sessionID     uint64
		tenantID      uint64
		parentID      string
		childID       string
		body          string
		operation     string
		wantExecution bool
		wantConflict  bool
	}
	const firstActor, secondActor = 42, 56
	cases := []requestCase{
		{"first request", http.MethodPatch, firstActor, 1, 9, "10", "17", original, operation, true, false},
		{"retry after renewed session and reordered JSON", http.MethodPatch, firstActor, 2, 9, "10", "17", `{"id":9007199254740993, "name":"sample"}`, operation, false, false},
		{"different payload", http.MethodPatch, firstActor, 2, 9, "10", "17", `{"id":9007199254740992, "name":"sample"}`, operation, false, true},
		{"another actor", http.MethodPatch, secondActor, 3, 9, "10", "17", original, operation, true, false},
		{"same numeric ID, service account", http.MethodPatch, 0, session.ServiceAccountSessionID(firstActor), 9, "10", "17", original, operation, true, false},
		{"another service account", http.MethodPatch, 0, session.ServiceAccountSessionID(secondActor), 9, "10", "17", original, operation, true, false},
		{"another tenant", http.MethodPatch, firstActor, 2, 10, "10", "17", original, operation, true, false},
		{"another parent", http.MethodPatch, firstActor, 2, 9, "11", "17", original, operation, true, false},
		{"another child", http.MethodPatch, firstActor, 2, 9, "10", "18", original, operation, true, false},
		{"another method", http.MethodPost, firstActor, 2, 9, "10", "17", original, operation, true, false},
		{"another operation", http.MethodPatch, firstActor, 2, 9, "10", "17", original, "gateway.resources.create", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := h
			if tc.operation != operation {
				handler = Idempotent(cfg, repo, tc.operation, next)
			}
			before := calls
			req := idempotentRequest(tc.method, tc.body, tc.userID, tc.sessionID, tc.tenantID, map[string]string{"parent_id": tc.parentID, "child_id": tc.childID})
			status, resp, httpErr := handler(req)
			if tc.wantConflict {
				if httpErr == nil || httpErr.Status != http.StatusConflict || httpErr.Message != "idempotency key reused with different payload" {
					t.Fatalf("expected payload mismatch, got status=%d error=%+v", status, httpErr)
				}
			} else {
				body, err := json.Marshal(resp)
				if httpErr != nil || status != http.StatusCreated || err != nil || string(body) != `{"id":9007199254740993}` {
					t.Fatalf("status=%d body=%s error=%+v marshal=%v", status, body, httpErr, err)
				}
			}
			if (calls > before) != tc.wantExecution {
				t.Fatalf("command execution count changed from %d to %d", before, calls)
			}
		})
	}
	for i, scope := range repo.scopes {
		if !strings.HasPrefix(scope, idempotencyScopePrefix) || len(scope) > 64 {
			t.Fatalf("scope outside the new namespace or Database limit: %q", scope)
		}
		if repo.owners[i] == "same-client-request-id" || i > 0 && repo.owners[i] == repo.owners[i-1] {
			t.Fatalf("owner token was reused: %q", repo.owners[i])
		}
	}
}

func TestIdempotentInProgressKeepsSingleExecution(t *testing.T) {
	repo := &fakeIdemRepo{rows: make(map[[2]string]capturedIdempotencyRecord)}
	newRequest := func() *http.Request { return idempotentRequest(http.MethodPost, "{}", 5, 1, 0, nil) }
	var command JSONHandler
	calls := 0
	command = Idempotent(config.Config{}, repo, "test", func(*http.Request) (int, any, *HTTPError) {
		calls++
		if calls != 1 {
			t.Fatal("started command twice")
		}
		_, _, secondErr := command(newRequest())
		if secondErr == nil || secondErr.Status != http.StatusConflict || secondErr.Message != "idempotency key already in progress" {
			t.Fatalf("second attempt error=%+v", secondErr)
		}
		return http.StatusNoContent, nil, nil
	})
	if status, _, httpErr := command(newRequest()); status != http.StatusNoContent || httpErr != nil {
		t.Fatalf("first attempt status=%d error=%+v", status, httpErr)
	}
	if status, _, httpErr := command(newRequest()); status != http.StatusNoContent || httpErr != nil {
		t.Fatalf("replay status=%d error=%+v", status, httpErr)
	}
}

func TestIdempotencyReusesOnlyUnreadBoundedBody(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		consume    int
	}{
		{"validated complete", `{"id":9007199254740993,"name":"sample"}`, 0},
		{"validated duplicate key", `{"id":1,"id":2}`, 0},
		{"trailing token uses raw hash", `{"id":1} {}`, 0},
		{"partly consumed uses remaining body", `{"id":1}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := idempotentRequest(http.MethodPost, tc.body, 5, 1, 0, nil)
			b := requestbody.New([]byte(tc.body))
			reader := b.Reader()
			decoder := json.NewDecoder(reader)
			decoder.UseNumber()
			var value any
			if err := decoder.Decode(&value); err != nil {
				t.Fatal(err)
			}
			b.SetValidatedJSON(value, b.CompleteJSON(decoder.InputOffset()), reader.Size()-int64(reader.Len()))
			if tc.consume != 0 {
				_, _ = io.CopyN(io.Discard, b, int64(tc.consume))
			}
			r.Body = b
			repo := &fakeIdemRepo{rows: make(map[[2]string]capturedIdempotencyRecord)}
			wantBody := tc.body[tc.consume:]
			h := Idempotent(config.Config{}, repo, "test", func(r *http.Request) (int, any, *HTTPError) {
				got, err := io.ReadAll(r.Body)
				if err != nil || string(got) != wantBody {
					t.Fatalf("body=%q error=%v, want=%q", got, err, wantBody)
				}
				return http.StatusNoContent, nil, nil
			})
			if status, _, err := h(r); status != http.StatusNoContent || err != nil {
				t.Fatalf("status=%d error=%+v", status, err)
			}
			for _, row := range repo.rows {
				if row.hash != requestHash([]byte(wantBody)) {
					t.Fatalf("hash=%q want=%q", row.hash, requestHash([]byte(wantBody)))
				}
			}
		})
	}
}

func TestIdempotentOneTimeResponseKeepsFailureDetailsOutOfStorage(t *testing.T) {
	const secret = "synthetic-value"
	repo := &fakeIdemRepo{
		rows:        make(map[[2]string]capturedIdempotencyRecord),
		completeErr: errors.New("simulated persistence error with " + secret),
	}
	calls := 0
	command := IdempotentWithPolicy(config.Config{}, repo, "test.secret", IdempotencyPolicy{OneTimeResponse: true}, func(*http.Request) (int, any, *HTTPError) {
		calls++
		return 0, nil, &HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Details: []any{secret}}
	})
	newRequest := func() *http.Request { return idempotentRequest(http.MethodPost, "{}", 5, 1, 0, nil) }
	if _, _, httpErr := command(newRequest()); httpErr == nil || httpErr.Status != http.StatusBadRequest {
		t.Fatalf("initial error=%+v", httpErr)
	}
	if _, _, httpErr := command(newRequest()); httpErr == nil || httpErr.Status != http.StatusBadRequest || httpErr.Code != "idempotent_request_failed" || len(httpErr.Details) != 0 {
		t.Fatalf("replay error=%+v", httpErr)
	}
	if calls != 1 {
		t.Fatalf("calls=%d, want 1", calls)
	}
	for _, record := range repo.rows {
		body, err := json.Marshal(record.body)
		if err != nil || strings.Contains(string(body), secret) || len(record.body) != 2 {
			t.Fatalf("invalid one-time response marker: %s (error=%v)", body, err)
		}
	}
}

func TestIdempotentRequiresDurableExecutionMarker(t *testing.T) {
	repo := &fakeIdemRepo{
		rows:     make(map[[2]string]capturedIdempotencyRecord),
		beginErr: errors.New("start marker unavailable"),
	}
	command := Idempotent(config.Config{}, repo, "test", func(*http.Request) (int, any, *HTTPError) {
		t.Fatal("handler executed before its start was confirmed")
		return 0, nil, nil
	})
	_, _, httpErr := command(idempotentRequest(http.MethodPost, "{}", 5, 80, 0, nil))
	if httpErr == nil || httpErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("error=%+v, want 503", httpErr)
	}
}

func TestIdempotentRequiresAuthenticatedPrincipal(t *testing.T) {
	repo := &fakeIdemRepo{rows: make(map[[2]string]capturedIdempotencyRecord)}
	command := Idempotent(config.Config{}, repo, "test", func(*http.Request) (int, any, *HTTPError) {
		t.Fatal("called handler without a principal")
		return 0, nil, nil
	})
	_, _, httpErr := command(idempotentRequest(http.MethodPost, "{}", 0, 80, 0, nil))
	if httpErr == nil || httpErr.Status != http.StatusUnauthorized || len(repo.scopes) != 0 {
		t.Fatalf("error=%+v acquisitions=%v", httpErr, repo.scopes)
	}
}
