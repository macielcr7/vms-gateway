// Package videoreception accepts bounded, authenticated receiver telemetry.
package videoreception

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	reception "github.com/macielcr7/vms-gateway/internal/domain/entity/system/video_reception"
)

type Repository interface {
	Report(context.Context, requestcontext.RequestContext, []reception.Sample) (uint32, error)
	List(context.Context, requestcontext.RequestContext, uint64, uint32) (reception.History, error)
}

type Service struct{ Repo Repository }

const MaxBatch = 64

func (s Service) Report(ctx context.Context, actor requestcontext.RequestContext, samples []reception.Sample) (uint32, error) {
	if actor.UserID == 0 {
		return 0, interfaces.ErrUnauthorized
	}
	if len(samples) == 0 || len(samples) > MaxBatch {
		return 0, interfaces.ErrInvalidArgument
	}
	seen := make(map[uint64]bool, len(samples))
	now := time.Now()
	for _, sample := range samples {
		total := uint64(sample.Received) + uint64(sample.Lost)
		if sample.SessionID == 0 || sample.CameraID == 0 || seen[sample.SessionID] ||
			(sample.Profile != "main" && sample.Profile != "sub") || total < 100 || total > 1000000 ||
			sample.DurationMS < 4000 || sample.DurationMS > 20000 ||
			sample.ObservedAt.After(now.Add(5*time.Second)) || now.Sub(sample.ObservedAt) > 45*time.Second {
			return 0, interfaces.ErrInvalidArgument
		}
		seen[sample.SessionID] = true
	}
	if s.Repo == nil {
		return 0, interfaces.ErrUnavailable
	}
	return s.Repo.Report(ctx, actor, samples)
}

func (s Service) List(ctx context.Context, actor requestcontext.RequestContext, cameraID uint64, days int) (reception.History, error) {
	if actor.UserID == 0 {
		return reception.History{}, interfaces.ErrUnauthorized
	}
	if cameraID == 0 || (days != 1 && days != 7 && days != 30) {
		return reception.History{}, interfaces.ErrInvalidArgument
	}
	if s.Repo == nil {
		return reception.History{}, interfaces.ErrUnavailable
	}
	return s.Repo.List(ctx, actor, cameraID, uint32(days))
}
