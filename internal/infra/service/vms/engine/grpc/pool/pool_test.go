package pool

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
	"google.golang.org/grpc/connectivity"
)

type rawClientStub struct{}

func (rawClientStub) DiscoverDvrCatalogRaw(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (grpcengine.DiscoverDvrCatalogResult, error) {
	return grpcengine.DiscoverDvrCatalogResult{}, nil
}

func (rawClientStub) EnsureDvrSessionRaw(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error) {
	return grpcengine.EnsureDvrSessionResult{}, nil
}

func (rawClientStub) StartLiveRaw(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
	return grpcengine.StartLiveResult{}, nil
}
func (rawClientStub) StopLiveRaw(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (grpcengine.StopLiveResult, error) {
	return grpcengine.StopLiveResult{}, nil
}
func (rawClientStub) StartRecordRaw(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (grpcengine.StartRecordResult, error) {
	return grpcengine.StartRecordResult{}, nil
}
func (rawClientStub) DownloadReplayRaw(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (grpcengine.DownloadReplayResult, error) {
	return grpcengine.DownloadReplayResult{}, nil
}

type connectionStateStub struct {
	state     connectivity.State
	connectTo connectivity.State
	connects  int
	closeErr  error
	closes    atomic.Int64
}

func (c *connectionStateStub) GetState() connectivity.State { return c.state }

func (c *connectionStateStub) Connect() {
	c.connects++
	if c.connectTo != connectivity.Idle {
		c.state = c.connectTo
	}
}

func (c *connectionStateStub) WaitForStateChange(ctx context.Context, source connectivity.State) bool {
	if c.state != source {
		return true
	}
	<-ctx.Done()
	return false
}

func (c *connectionStateStub) Close() error {
	c.closes.Add(1)
	return c.closeErr
}

func poolEntryCount(p *Pool) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

func TestPool_AcquireReadyWaitsForTransportWithoutRPC(t *testing.T) {
	conn := &connectionStateStub{state: connectivity.Idle, connectTo: connectivity.Ready}
	p := New(time.Second, time.Second)
	t.Cleanup(func() { _ = p.Close() })
	p.dial = func(context.Context, string) (transport, error) {
		return transport{conn: conn, client: rawClientStub{}}, nil
	}

	_, release, err := p.AcquireReady(t.Context(), "engine:50052")
	if err != nil {
		t.Fatal(err)
	}
	release()
	if conn.connects != 1 || conn.state != connectivity.Ready {
		t.Fatalf("connects=%d state=%s", conn.connects, conn.state)
	}
}

func TestPool_AcquireReadyHonorsAttemptDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := &connectionStateStub{state: connectivity.TransientFailure}
		p := New(10*time.Millisecond, time.Second)
		t.Cleanup(func() { _ = p.Close() })
		p.dial = func(context.Context, string) (transport, error) {
			return transport{conn: conn, client: rawClientStub{}}, nil
		}

		_, _, err := p.AcquireReady(t.Context(), "engine:50052")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("AcquireReady() err=%v want deadline exceeded", err)
		}
	})
}

func TestPool_CoalescesColdAddressAndLetsWaitingCallerCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(time.Second, time.Second)
		t.Cleanup(func() { _ = p.Close() })
		dialDone := make(chan struct{})
		var dialCount atomic.Int64
		conn := &connectionStateStub{}
		p.dial = func(context.Context, string) (transport, error) {
			dialCount.Add(1)
			<-dialDone
			return transport{conn: conn, client: rawClientStub{}}, nil
		}

		const callerCount = 24
		results := make(chan error, callerCount)
		for range callerCount {
			go func() {
				_, release, err := p.Acquire(t.Context(), "engine:50052")
				if err == nil {
					release()
				}
				results <- err
			}()
		}
		synctest.Wait()
		waiterCtx, cancel := context.WithCancel(t.Context())
		defer cancel()
		waiter := make(chan error, 1)
		go func() {
			_, release, err := p.Acquire(waiterCtx, "engine:50052")
			if err == nil {
				release()
			}
			waiter <- err
		}()
		synctest.Wait()
		// Any caller can lead creation. Start the independently canceled waiter
		// after the original callers are parked on the shared attempt.
		if got := dialCount.Load(); got != 1 {
			close(dialDone)
			t.Fatalf("dials during overlap=%d want 1", got)
		}
		cancel()
		synctest.Wait()
		select {
		case err := <-waiter:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("waiting caller err=%v", err)
			}
		default:
			t.Error("canceled waiter stayed blocked on the shared dial")
		}
		close(dialDone)
		for range callerCount {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
		t.Logf("%d concurrent callers created %d channel", callerCount, dialCount.Load())
	})
}

func TestPool_ExpiresIdleChurnAndProtectsActiveReferences(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(time.Second, time.Second)
		t.Cleanup(func() { _ = p.Close() })
		conns := map[string]*connectionStateStub{}
		p.dial = func(_ context.Context, addr string) (transport, error) {
			conn := &connectionStateStub{}
			conns[addr] = conn
			return transport{conn: conn, client: rawClientStub{}}, nil
		}

		_, releaseActive, err := p.Acquire(t.Context(), "active")
		if err != nil {
			t.Fatal(err)
		}
		const addresses = 64
		for index := range addresses {
			addr := fmt.Sprintf("rotated-%d", index)
			_, release, err := p.Acquire(t.Context(), addr)
			if err != nil {
				t.Fatal(err)
			}
			release()
		}
		before := poolEntryCount(p)
		time.Sleep(defaultIdleTimeout + time.Millisecond)
		synctest.Wait()
		after := poolEntryCount(p)
		if after != 1 || conns["active"].closes.Load() != 0 {
			t.Fatalf("pool after churn retained %d entries; active closes=%d", after, conns["active"].closes.Load())
		}
		for addr, conn := range conns {
			if addr != "active" && conn.closes.Load() != 1 {
				t.Fatalf("%s closed %d times", addr, conn.closes.Load())
			}
		}
		t.Logf("idle expiry reduced pool from %d addresses to %d while one RPC held its reference", before, after)
		releaseActive()
		time.Sleep(defaultIdleTimeout + time.Millisecond)
		synctest.Wait()
		if poolEntryCount(p) != 0 || conns["active"].closes.Load() != 1 {
			t.Fatalf("released entry was retained")
		}
		previous := conns["active"]
		_, release, err := p.Acquire(t.Context(), "active")
		if err != nil {
			t.Fatal(err)
		}
		release()
		if previous == conns["active"] {
			t.Fatal("expired address must create a new connection")
		}
	})
}

func TestPool_CloseIsTerminalAcrossAConcurrentDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(time.Second, time.Second)
		conn := &connectionStateStub{closeErr: errors.New("boom")}
		late := &connectionStateStub{}
		dialDone := make(chan struct{})
		p.dial = func(ctx context.Context, addr string) (transport, error) {
			if addr == "open-address" {
				return transport{conn: conn, client: rawClientStub{}}, nil
			}
			<-dialDone
			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Error("pool close did not cancel the dial context")
			}
			return transport{conn: late, client: rawClientStub{}}, nil
		}
		_, release, err := p.Acquire(t.Context(), "open-address")
		if err != nil {
			t.Fatal(err)
		}
		release()
		result := make(chan error, 1)
		go func() {
			_, _, err := p.Acquire(t.Context(), "late-address")
			result <- err
		}()
		synctest.Wait()
		closeErr := p.Close()
		close(dialDone)
		if !errors.Is(closeErr, conn.closeErr) {
			t.Errorf("Close err=%v", closeErr)
		}
		if err := <-result; !errors.Is(err, ErrClosed) {
			t.Fatalf("late dial Acquire err=%v", err)
		}
		if count := poolEntryCount(p); conn.closes.Load() != 1 || late.closes.Load() != 1 || count != 0 {
			t.Fatalf("close counts open=%d late=%d, addresses=%d", conn.closes.Load(), late.closes.Load(), count)
		}
		if _, _, err := p.Acquire(t.Context(), "open-address"); !errors.Is(err, ErrClosed) {
			t.Fatalf("Acquire after Close err=%v", err)
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close again err=%v", err)
		}
	})
}
