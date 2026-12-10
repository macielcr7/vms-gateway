package vmsops

import (
	"context"
	"sort"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

const desiredLiveDvrsPerPage uint32 = 100

type DesiredLiveCamera struct {
	CameraID                uint64
	Channel                 uint32
	StreamType              uint32
	ContinuousStreamEnabled bool
	ActiveLiveSessionCount  uint32
}

type DesiredLiveDvr struct {
	Dvr     dvrentity.Dvr
	Cameras []DesiredLiveCamera
}

func (u Usecase) ListDesiredLiveDvrs(ctx context.Context, rctx requestcontext.RequestContext) ([]DesiredLiveDvr, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.LiveStreamSessions == nil {
		return nil, interfaces.ErrUnavailable
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	page := uint32(1)
	out := make([]DesiredLiveDvr, 0)

	for {
		dvrs, meta, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: desiredLiveDvrsPerPage,
		}, "", "")
		if err != nil {
			return nil, err
		}
		if len(dvrs) == 0 {
			break
		}

		for _, listedDvr := range dvrs {
			if listedDvr.Status == dvrentity.DvrStatusOffline || listedDvr.Status == dvrentity.DvrStatusInactive {
				continue
			}

			cameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, listedDvr.ID)
			if err != nil {
				return nil, err
			}

			desiredCameras := make([]DesiredLiveCamera, 0, len(cameras))
			for _, listedCamera := range cameras {
				if listedCamera.Status == camera.CameraStatusOffline || listedCamera.Status == camera.CameraStatusInactive {
					continue
				}
				if !listedCamera.StreamingEnabled {
					continue
				}

				activeLiveSessionCount, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(ctx, rctx, listedCamera.ID)
				if err != nil {
					return nil, err
				}
				if !listedCamera.ContinuousStreamEnabled && activeLiveSessionCount == 0 {
					continue
				}

				streamType := listedCamera.StreamType
				if activeLiveSessionCount > 0 {
					activeStreamType, found, err := u.activeEffectiveStreamTypeForCamera(ctx, rctx, listedCamera)
					if err != nil {
						return nil, err
					}
					if found {
						streamType = activeStreamType
					}
				}

				desiredCameras = append(desiredCameras, DesiredLiveCamera{
					CameraID:                listedCamera.ID,
					Channel:                 listedCamera.Channel,
					StreamType:              toEngineStreamType(streamType),
					ContinuousStreamEnabled: listedCamera.ContinuousStreamEnabled,
					ActiveLiveSessionCount:  activeLiveSessionCount,
				})
			}

			if len(desiredCameras) == 0 {
				continue
			}

			runtimeDvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, listedDvr.ID)
			if err != nil {
				return nil, err
			}
			runtimeDvr.Manufacturer = dvrentity.NormalizeManufacturer(runtimeDvr.Manufacturer)

			sort.Slice(desiredCameras, func(i, j int) bool {
				if desiredCameras[i].ActiveLiveSessionCount != desiredCameras[j].ActiveLiveSessionCount {
					return desiredCameras[i].ActiveLiveSessionCount > desiredCameras[j].ActiveLiveSessionCount
				}
				return desiredCameras[i].CameraID < desiredCameras[j].CameraID
			})

			out = append(out, DesiredLiveDvr{
				Dvr:     runtimeDvr,
				Cameras: desiredCameras,
			})
		}

		if meta.PerPage == 0 || uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
			break
		}
		page++
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Dvr.ID < out[j].Dvr.ID
	})

	return out, nil
}
