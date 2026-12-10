package pool

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
	"google.golang.org/grpc/connectivity"
)

const defaultIdleTimeout = 5 * time.Minute

var ErrClosed = errors.New("engine connection pool closed")

type Pool struct {
	ctx         context.Context
	cancel      context.CancelFunc
	dialTimeout time.Duration
	idleTimeout time.Duration
	dial        func(context.Context, string) (transport, error)

	mu        sync.Mutex
	entries   map[string]*poolEntry
	idleTimer *time.Timer
}

type engineConn interface {
	Close() error
	GetState() connectivity.State
	Connect()
	WaitForStateChange(context.Context, connectivity.State) bool
}

type transport struct {
	client grpcengine.RawClient
	conn   engineConn
}

type poolEntry struct {
	ready     chan struct{}
	transport transport
	err       error
	users     int
	idleUntil time.Time
}

func New(dialTimeout, rpcTimeout time.Duration) *Pool {
	if dialTimeout <= 0 {
		dialTimeout = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Pool{
		ctx:         ctx,
		cancel:      cancel,
		dialTimeout: dialTimeout,
		idleTimeout: defaultIdleTimeout,
		dial: func(ctx context.Context, addr string) (transport, error) {
			result, err := grpcengine.Dial(ctx, addr, dialTimeout, rpcTimeout)
			if err != nil {
				return transport{}, err
			}
			return transport{client: result.Client, conn: result.Conn}, nil
		},
		entries: make(map[string]*poolEntry),
	}
}

// Acquire holds a connection until the caller invokes release after its RPC.
func (p *Pool) Acquire(ctx context.Context, addr string) (grpcengine.RawClient, func(), error) {
	return p.acquire(ctx, addr, false)
}

// AcquireReady also verifies transport readiness before dispatching an RPC.
func (p *Pool) AcquireReady(ctx context.Context, addr string) (grpcengine.RawClient, func(), error) {
	return p.acquire(ctx, addr, true)
}

func (p *Pool) acquire(ctx context.Context, addr string, waitReady bool) (grpcengine.RawClient, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	if p.ctx.Err() != nil {
		p.mu.Unlock()
		return nil, nil, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		p.mu.Unlock()
		return nil, nil, err
	}
	entry, exists := p.entries[addr]
	if !exists {
		entry = &poolEntry{ready: make(chan struct{})}
		p.entries[addr] = entry
	}
	entry.users++
	entry.idleUntil = time.Time{}
	p.mu.Unlock()

	acquired := false
	defer func() {
		if !acquired {
			p.release(entry)
		}
	}()
	if !exists {
		// gRPC creates the channel without waiting for a network connection.
		// Creation belongs to the pool so concurrent callers can share it.
		p.create(addr, entry)
	}

	select {
	case <-p.ctx.Done():
		return nil, nil, ErrClosed
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-entry.ready:
	}
	if p.ctx.Err() != nil {
		return nil, nil, ErrClosed
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if entry.err != nil {
		return nil, nil, entry.err
	}
	if waitReady {
		if err := p.preflight(ctx, addr, entry.transport.conn); err != nil {
			return nil, nil, err
		}
	}
	if p.ctx.Err() != nil {
		return nil, nil, ErrClosed
	}
	acquired = true
	return entry.transport.client, func() { p.release(entry) }, nil
}

func (p *Pool) create(addr string, entry *poolEntry) {
	result, err := p.dial(p.ctx, addr)
	p.mu.Lock()
	if p.ctx.Err() != nil {
		err = ErrClosed
	} else if err != nil {
		delete(p.entries, addr)
	} else {
		entry.transport = result
	}
	entry.err = err
	close(entry.ready)
	p.mu.Unlock()
	if err != nil && result.conn != nil {
		_ = result.conn.Close()
	}
}

func (p *Pool) release(entry *poolEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry.users--
	if entry.users == 0 && entry.transport.conn != nil && p.ctx.Err() == nil {
		entry.idleUntil = time.Now().Add(p.idleTimeout)
		if p.idleTimer == nil {
			p.idleTimer = time.AfterFunc(p.idleTimeout, p.expireIdle)
		}
	}
}

func (p *Pool) expireIdle() {
	p.mu.Lock()
	p.idleTimer = nil
	now := time.Now()
	var next time.Time
	var expired []engineConn
	for addr, entry := range p.entries {
		if entry.idleUntil.IsZero() {
			continue
		}
		if !entry.idleUntil.After(now) {
			delete(p.entries, addr)
			expired = append(expired, entry.transport.conn)
		} else if next.IsZero() || entry.idleUntil.Before(next) {
			next = entry.idleUntil
		}
	}
	if !next.IsZero() {
		p.idleTimer = time.AfterFunc(time.Until(next), p.expireIdle)
	}
	p.mu.Unlock()
	for _, conn := range expired {
		_ = conn.Close()
	}
}

func (p *Pool) preflight(ctx context.Context, addr string, conn engineConn) error {
	preflightCtx, cancel := context.WithTimeout(ctx, p.dialTimeout)
	defer cancel()
	for {
		if err := preflightCtx.Err(); err != nil {
			return fmt.Errorf("engine transport preflight for %s: %w", addr, err)
		}
		state := conn.GetState()
		switch state {
		case connectivity.Ready:
			return nil
		case connectivity.Shutdown:
			return fmt.Errorf("engine transport for %s is shut down", addr)
		case connectivity.Idle, connectivity.TransientFailure:
			conn.Connect()
		}
		conn.WaitForStateChange(preflightCtx, state)
	}
}

// Close shuts all connections and prevents subsequent acquisitions.
func (p *Pool) Close() error {
	p.mu.Lock()
	p.cancel()
	if p.idleTimer != nil {
		p.idleTimer.Stop()
		p.idleTimer = nil
	}
	entries := p.entries
	p.entries = nil
	p.mu.Unlock()

	var firstErr error
	for _, entry := range entries {
		if entry.transport.conn != nil {
			if err := entry.transport.conn.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
