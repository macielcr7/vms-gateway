package rbac

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type fakeDB struct {
	permsByRole map[uint64]map[string]struct{}
	calls       int
}

func (f fakeDB) ListPermissionsForRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error) {
	f.calls++
	perms := map[string]struct{}{}
	for perm := range f.permsByRole[roleID] {
		perms[perm] = struct{}{}
	}
	return perms, nil
}

func TestCheckerCaches(t *testing.T) {
	db := fakeDB{permsByRole: map[uint64]map[string]struct{}{1: {"dvrs.read": {}}}}
	c := NewChecker(db, 1*time.Minute)
	now := time.Unix(1000, 0)

	ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "dvrs.read", now)
	if err != nil || !ok {
		t.Fatalf("expected permission ok")
	}
	ok, err = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "dvrs.write", now)
	if err != nil || ok {
		t.Fatalf("expected permission missing")
	}
}

func TestChecker_UsesDirectPermissionsOnly(t *testing.T) {
	db := fakeDB{permsByRole: map[uint64]map[string]struct{}{1: {"alerts.write": {}}}}
	c := NewChecker(db, 1*time.Minute)
	now := time.Unix(1000, 0)

	ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "alerts.write", now)
	if err != nil || !ok {
		t.Fatalf("expected direct alerts.write permission to be granted")
	}

	ok, err = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "engine_routing.write", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("did not expect unrelated permission to be granted")
	}
}

func TestCheckerInvalidateRolesEvictsCachedPermissions(t *testing.T) {
	db := fakeDB{permsByRole: map[uint64]map[string]struct{}{
		1: {"dvrs.read": {}},
	}}
	c := NewChecker(db, 1*time.Minute)
	now := time.Unix(1000, 0)

	ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "dvrs.read", now)
	if err != nil || !ok {
		t.Fatalf("expected initial permission to be granted")
	}

	db.permsByRole[1] = map[string]struct{}{"dvrs.write": {}}
	c.InvalidateRoles(1)

	ok, err = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "dvrs.write", now.Add(time.Second))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatalf("expected refreshed permission to be granted")
	}
}

func TestCheckerInvalidateAllClearsEveryCachedRole(t *testing.T) {
	db := fakeDB{permsByRole: map[uint64]map[string]struct{}{
		1: {"alerts.read": {}},
		2: {"metrics.read": {}},
	}}
	c := NewChecker(db, 1*time.Minute)
	now := time.Unix(1000, 0)

	_, _ = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "alerts.read", now)
	_, _ = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 2, "metrics.read", now)

	db.permsByRole[1] = map[string]struct{}{"alerts.write": {}}
	db.permsByRole[2] = map[string]struct{}{"metrics.write": {}}
	c.InvalidateAll()

	ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "alerts.write", now.Add(time.Second))
	if err != nil || !ok {
		t.Fatalf("expected role 1 cache to be refreshed")
	}

	ok, err = c.HasPermission(context.Background(), requestcontext.RequestContext{}, 2, "metrics.write", now.Add(2*time.Second))
	if err != nil || !ok {
		t.Fatalf("expected role 2 cache to be refreshed")
	}
}

type controlledDB struct {
	calls        atomic.Int32
	mu           sync.RWMutex
	permsByRole  map[uint64]map[string]struct{}
	started      chan struct{}
	releaseFirst chan struct{}
	releaseAll   chan struct{}
}

func (f *controlledDB) ListPermissionsForRole(ctx context.Context, _ requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error) {
	call := f.calls.Add(1)
	f.mu.RLock()
	perms := clonePermissions(f.permsByRole[roleID])
	f.mu.RUnlock()

	if call == 1 && f.started != nil {
		close(f.started)
	}
	if f.releaseAll != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-f.releaseAll:
		}
	} else if call == 1 && f.releaseFirst != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-f.releaseFirst:
		}
	}
	return perms, nil
}

func TestCheckerCoalescesConcurrentRefreshesByRole(t *testing.T) {
	db := &controlledDB{
		permsByRole: map[uint64]map[string]struct{}{1: {"metrics.read": {}}},
		started:     make(chan struct{}),
		releaseAll:  make(chan struct{}),
	}
	c := NewCheckerWithLimit(db, time.Minute, 4)
	const requests = 12
	start := make(chan struct{})
	ready := make(chan struct{}, requests)
	results := make(chan error, requests)
	for i := 0; i < requests; i++ {
		go func() {
			ready <- struct{}{}
			<-start
			ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "metrics.read", time.Now())
			if err == nil && !ok {
				err = context.Canceled
			}
			results <- err
		}()
	}
	for i := 0; i < requests; i++ {
		<-ready
	}
	close(start)
	<-db.started
	deadline := time.Now().Add(time.Second)
	for db.calls.Load() == 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := db.calls.Load(); got != 1 {
		close(db.releaseAll)
		t.Fatalf("concurrent refreshes made %d database calls, want 1", got)
	}
	close(db.releaseAll)
	for i := 0; i < requests; i++ {
		if err := <-results; err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
}

func TestCheckerInvalidationDuringRefreshDoesNotPublishStalePermissions(t *testing.T) {
	db := &controlledDB{
		permsByRole:  map[uint64]map[string]struct{}{1: {"old.permission": {}}},
		started:      make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
	c := NewChecker(db, time.Minute)
	result := make(chan bool, 1)
	errResult := make(chan error, 1)
	go func() {
		ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "old.permission", time.Now())
		result <- ok
		errResult <- err
	}()
	<-db.started

	db.mu.Lock()
	db.permsByRole[1] = map[string]struct{}{"new.permission": {}}
	db.mu.Unlock()
	c.InvalidateRoles(1)
	close(db.releaseFirst)

	if err := <-errResult; err != nil {
		t.Fatalf("HasPermission() error=%v", err)
	}
	if ok := <-result; ok {
		t.Fatal("stale permission was returned after invalidation")
	}
	if got := db.calls.Load(); got != 2 {
		t.Fatalf("database calls=%d want=2 (stale refresh plus refreshed read)", got)
	}
	if got := len(c.cache); got != 1 {
		t.Fatalf("cached roles=%d want=1", got)
	}
}

func TestCheckerCacheEntryLimit(t *testing.T) {
	db := &controlledDB{permsByRole: map[uint64]map[string]struct{}{}}
	c := NewCheckerWithLimit(db, time.Minute, 2)
	for roleID := uint64(1); roleID <= 3; roleID++ {
		if _, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, roleID, "anything", time.Now()); err != nil {
			t.Fatalf("role %d: %v", roleID, err)
		}
	}
	if got := len(c.cache); got != 2 {
		t.Fatalf("cached roles=%d want=2", got)
	}
}

func TestCheckerBypassesCacheWhenAllSlotsAreRefreshing(t *testing.T) {
	db := &controlledDB{
		permsByRole:  map[uint64]map[string]struct{}{1: {"one.read": {}}, 2: {"two.read": {}}},
		started:      make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
	c := NewCheckerWithLimit(db, time.Minute, 1)
	firstDone := make(chan error, 1)
	go func() {
		_, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 1, "one.read", time.Now())
		firstDone <- err
	}()
	<-db.started

	ok, err := c.HasPermission(context.Background(), requestcontext.RequestContext{}, 2, "two.read", time.Now())
	if err != nil || !ok {
		t.Fatalf("uncached direct read: ok=%v err=%v", ok, err)
	}
	if got := len(c.cache); got != 1 {
		t.Fatalf("cached roles=%d want=1", got)
	}
	close(db.releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatalf("first refresh: %v", err)
	}
}
