package videoreception

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	reception "github.com/macielcr7/vms-gateway/internal/domain/entity/system/video_reception"
)

type store struct {
	calls int
	actor requestcontext.RequestContext
}

func (s *store) Report(_ context.Context, actor requestcontext.RequestContext, samples []reception.Sample) (uint32, error) {
	s.calls++
	s.actor = actor
	return uint32(len(samples)), nil
}

func (s *store) List(_ context.Context, actor requestcontext.RequestContext, id uint64, days uint32) (reception.History, error) {
	s.calls++
	s.actor = actor
	return reception.History{AlertOpen: id == 5 && days == 7}, nil
}

func TestReceptionBatchAndScope(t *testing.T) {
	ctx := context.Background()
	valid := reception.Sample{SessionID: 7, CameraID: 5, Profile: "sub", Received: 98, Lost: 2, ObservedAt: time.Now(), DurationMS: 4000}
	r := new(store)
	service := Service{Repo: r}
	actor := requestcontext.RequestContext{UserID: 29, CondominiumID: 11}
	if _, err := service.Report(ctx, requestcontext.RequestContext{}, []reception.Sample{valid}); !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatal(err)
	}
	for _, change := range []func(*reception.Sample){
		func(s *reception.Sample) { s.SessionID = 0 }, func(s *reception.Sample) { s.CameraID = 0 }, func(s *reception.Sample) { s.Profile = "other" },
		func(s *reception.Sample) { s.Received-- }, func(s *reception.Sample) { s.Received = ^uint32(0) }, func(s *reception.Sample) { s.DurationMS = 3999 },
		func(s *reception.Sample) { s.DurationMS = 20001 }, func(s *reception.Sample) { s.ObservedAt = time.Now().Add(-time.Minute) },
		func(s *reception.Sample) { s.ObservedAt = time.Now().Add(time.Minute) },
	} {
		sample := valid
		change(&sample)
		if _, err := service.Report(ctx, actor, []reception.Sample{sample}); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Fatal(sample, err)
		}
	}
	for _, items := range [][]reception.Sample{nil, {valid, valid}, make([]reception.Sample, MaxBatch+1)} {
		if _, err := service.Report(ctx, actor, items); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Fatal(err)
		}
	}
	for _, days := range []int{-1, 0, 3, 31} {
		if _, err := service.List(ctx, actor, 5, days); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Fatal(err)
		}
	}
	if r.calls != 0 {
		t.Fatal("invalid data reached storage")
	}
	samples := make([]reception.Sample, MaxBatch)
	for i := range samples {
		samples[i] = valid
		samples[i].SessionID = uint64(i + 1)
	}
	n, err := service.Report(ctx, actor, samples)
	if err != nil || n != MaxBatch || r.calls != 1 || r.actor.CondominiumID != 11 || r.actor.UserID != 29 {
		t.Fatal(n, err, r)
	}
	history, err := service.List(ctx, actor, 5, 7)
	if err != nil || !history.AlertOpen || r.calls != 2 || r.actor.CondominiumID != 11 {
		t.Fatal(history, err)
	}
}
