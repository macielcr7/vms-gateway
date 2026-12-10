package vmsops

import (
	"context"
	"fmt"
	"sync"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

// MaxBatchItems is the maximum number of submitted items, including duplicates.
const MaxBatchItems = 100

const defaultBatchWorkers = 8

// BatchAdmission shares bounded start and control capacity across requests.
type BatchAdmission struct {
	starts  chan struct{}
	control chan struct{}
	perDVR  int
	mu      sync.Mutex
	dvrs    map[uint64]*dvrAdmission
}

type dvrAdmission struct {
	slots chan struct{}
	refs  int
}

// NewBatchAdmission creates per-process budgets for starts and stream control.
// Non-positive values use the default limits.
func NewBatchAdmission(starts, control, perDVR int) *BatchAdmission {
	if starts <= 0 {
		starts = 32
	}
	if control <= 0 {
		control = 8
	}
	if perDVR <= 0 {
		perDVR = 2
	}
	return &BatchAdmission{starts: make(chan struct{}, starts), control: make(chan struct{}, control), perDVR: perDVR, dvrs: make(map[uint64]*dvrAdmission)}
}

var defaultBatchAdmission = NewBatchAdmission(0, 0, 0)

func (u Usecase) batchAdmission() *BatchAdmission {
	if u.BatchAdmission != nil {
		return u.BatchAdmission
	}
	return defaultBatchAdmission
}

func acquireSlot(ctx context.Context, slots chan struct{}) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-slots
			return nil, err
		}
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *BatchAdmission) acquireStart(ctx context.Context, dvrID uint64) (func(), error) {
	a.mu.Lock()
	dvr := a.dvrs[dvrID]
	if dvr == nil {
		dvr = &dvrAdmission{slots: make(chan struct{}, a.perDVR)}
		a.dvrs[dvrID] = dvr
	}
	dvr.refs++
	a.mu.Unlock()
	releaseRef := func() {
		a.mu.Lock()
		dvr.refs--
		if dvr.refs == 0 {
			delete(a.dvrs, dvrID)
		}
		a.mu.Unlock()
	}
	// Acquire the DVR first so a busy DVR cannot occupy all shared slots.
	releaseDVR, err := acquireSlot(ctx, dvr.slots)
	if err != nil {
		releaseRef()
		return nil, err
	}
	releaseStart, err := acquireSlot(ctx, a.starts)
	if err != nil {
		releaseDVR()
		releaseRef()
		return nil, err
	}
	return func() { releaseStart(); releaseDVR(); releaseRef() }, nil
}

func (a *BatchAdmission) acquireControl(ctx context.Context) (func(), error) {
	return acquireSlot(ctx, a.control)
}

func validateBatchSize(count int) error {
	if count > MaxBatchItems {
		return fmt.Errorf("%w: batch exceeds %d items", interfaces.ErrInvalidArgument, MaxBatchItems)
	}
	return nil
}

// runBatch creates at most workers goroutines even if every item is eligible.
func runBatch[T any](items []T, workers int, process func(T)) {
	if len(items) == 0 {
		return
	}
	if workers <= 0 {
		workers = defaultBatchWorkers
	}
	if workers > len(items) {
		workers = len(items)
	}
	jobs := make(chan T, len(items))
	for _, item := range items {
		jobs <- item
	}
	close(jobs)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for item := range jobs {
				process(item)
			}
		}()
	}
	wg.Wait()
}

func uniqueIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	unique := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
	}
	return unique
}
