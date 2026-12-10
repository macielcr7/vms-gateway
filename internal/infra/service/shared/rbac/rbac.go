package rbac

import (
	"container/list"
	"context"
	"sync"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

const defaultMaxEntries = 1024

type PermissionLister interface {
	ListPermissionsForRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error)
}

type Checker struct {
	db         PermissionLister
	ttl        time.Duration
	maxEntries int

	mu    sync.Mutex
	cache map[uint64]*cacheEntry
	lru   *list.List
}

type cacheEntry struct {
	roleID    uint64
	expiresAt time.Time
	perms     map[string]struct{}
	loaded    bool
	refresh   *refreshCall
	lru       *list.Element
}

// refreshCall is completed by the request that started it. It deliberately
// has no worker goroutine: cancellation and invalidation cannot leave detached
// refresh work behind.
type refreshCall struct {
	done        chan struct{}
	perms       map[string]struct{}
	err         error
	invalidated bool
}

func NewChecker(db PermissionLister, ttl time.Duration) *Checker {
	return NewCheckerWithLimit(db, ttl, defaultMaxEntries)
}

func NewCheckerWithLimit(db PermissionLister, ttl time.Duration, maxEntries int) *Checker {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	return &Checker{
		db:         db,
		ttl:        ttl,
		maxEntries: maxEntries,
		cache:      make(map[uint64]*cacheEntry),
		lru:        list.New(),
	}
}

func (c *Checker) HasPermission(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, perm string, now time.Time) (bool, error) {
	perms, err := c.permissions(ctx, rctx, roleID, now)
	if err != nil {
		return false, err
	}
	_, ok := perms[perm]
	return ok, nil
}

func (c *Checker) InvalidateRoles(roleIDs ...uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, roleID := range roleIDs {
		if roleID == 0 {
			continue
		}
		c.invalidateLocked(roleID)
	}
}

func (c *Checker) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for roleID := range c.cache {
		c.invalidateLocked(roleID)
	}
}

func (c *Checker) permissions(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, now time.Time) (map[string]struct{}, error) {
	for {
		c.mu.Lock()
		entry := c.cache[roleID]
		if entry != nil {
			c.touchLocked(entry)
			if entry.loaded && now.Before(entry.expiresAt) {
				perms := entry.perms
				c.mu.Unlock()
				return perms, nil
			}
			if entry.loaded {
				entry.loaded = false
				entry.perms = nil
			}
			if entry.refresh != nil {
				call := entry.refresh
				c.mu.Unlock()
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-call.done:
				}
				c.mu.Lock()
				invalidated := call.invalidated
				perms, err := call.perms, call.err
				c.mu.Unlock()
				if invalidated {
					continue
				}
				return perms, err
			}
		} else {
			if len(c.cache) >= c.maxEntries && !c.makeRoomLocked() {
				c.mu.Unlock()
				// All cache slots are refreshing. Keep state bounded and let this
				// request use its own context-bound read instead of spawning work.
				perms, err := c.db.ListPermissionsForRole(ctx, rctx, roleID)
				return clonePermissions(perms), err
			}
			entry = &cacheEntry{roleID: roleID}
			entry.lru = c.lru.PushFront(roleID)
			c.cache[roleID] = entry
		}

		call := &refreshCall{done: make(chan struct{})}
		entry.refresh = call
		c.mu.Unlock()

		perms, err := c.db.ListPermissionsForRole(ctx, rctx, roleID)
		perms = clonePermissions(perms)

		c.mu.Lock()
		stillCurrent := c.cache[roleID] == entry && entry.refresh == call && !call.invalidated
		if stillCurrent {
			entry.refresh = nil
			if err == nil {
				entry.perms = perms
				entry.loaded = true
				entry.expiresAt = now.Add(c.ttl)
				c.touchLocked(entry)
			} else {
				c.removeLocked(entry)
			}
		}
		call.perms = perms
		call.err = err
		close(call.done)
		invalidated := call.invalidated || !stillCurrent
		c.mu.Unlock()

		if invalidated {
			continue
		}
		return perms, err
	}
}

func (c *Checker) invalidateLocked(roleID uint64) {
	entry := c.cache[roleID]
	if entry == nil {
		return
	}
	if entry.refresh != nil {
		entry.refresh.invalidated = true
		entry.refresh = nil
	}
	c.removeLocked(entry)
}

func (c *Checker) makeRoomLocked() bool {
	for element := c.lru.Back(); element != nil; element = element.Prev() {
		roleID, ok := element.Value.(uint64)
		if !ok {
			continue
		}
		entry := c.cache[roleID]
		if entry == nil || entry.refresh != nil {
			continue
		}
		c.removeLocked(entry)
		return true
	}
	return false
}

func (c *Checker) touchLocked(entry *cacheEntry) {
	if entry.lru != nil {
		c.lru.MoveToFront(entry.lru)
	}
}

func (c *Checker) removeLocked(entry *cacheEntry) {
	if c.cache[entry.roleID] != entry {
		return
	}
	delete(c.cache, entry.roleID)
	if entry.lru != nil {
		c.lru.Remove(entry.lru)
		entry.lru = nil
	}
}

func clonePermissions(perms map[string]struct{}) map[string]struct{} {
	if perms == nil {
		return nil
	}
	cloned := make(map[string]struct{}, len(perms))
	for perm := range perms {
		cloned[perm] = struct{}{}
	}
	return cloned
}
