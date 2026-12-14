package vmsops

import (
	"context"
	"math"
	"sort"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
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

	suspended, err := u.preloadSuspensions(ctx, rctx)
	if err != nil {
		return nil, err
	}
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
			if u.AutomaticDVRIDs != nil && !u.AutomaticDVRIDs[listedDvr.ID] {
				continue
			}
			if blockedAt, ok := suspended[listedDvr.ID]; ok && !listedDvr.UpdatedAt.After(blockedAt) {
				continue
			}
			if listedDvr.Status == dvrentity.DvrStatusOffline || listedDvr.Status == dvrentity.DvrStatusInactive {
				continue
			}

			cameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, listedDvr.ID)
			if err != nil {
				return nil, err
			}

			if len(cameras) == 0 {
				continue
			}
			viewers, err := u.desiredLiveViewers(ctx, rctx, listedDvr.ID, cameras)
			if err != nil {
				return nil, err
			}
			desiredCameras := make([]DesiredLiveCamera, 0, len(cameras))
			for _, listedCamera := range cameras {
				if !eligibleLiveCamera(listedCamera, listedDvr.ID) {
					continue
				}
				demand := viewers[listedCamera.ID]
				if !listedCamera.ContinuousStreamEnabled && demand.count == 0 {
					continue
				}
				streamType := demand.profile
				if streamType == "" {
					streamType = listedCamera.StreamType
				}
				desiredCameras = append(desiredCameras, DesiredLiveCamera{
					CameraID:                listedCamera.ID,
					Channel:                 listedCamera.Channel,
					StreamType:              toEngineStreamType(streamType),
					ContinuousStreamEnabled: listedCamera.ContinuousStreamEnabled,
					ActiveLiveSessionCount:  demand.count,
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

type liveViewers struct {
	count   uint32
	profile camera.StreamType
}

func eligibleLiveCamera(cam camera.Camera, dvrID uint64) bool {
	return cam.DvrID == dvrID && cam.StreamingEnabled && cam.Status != camera.CameraStatusOffline && cam.Status != camera.CameraStatusInactive
}

// desiredLiveViewers reads counts and profiles in one session page per DVR.
// The database sorts by expiration and ID, just like the single-camera lookup.
// Heartbeats can move rows between offset pages, so never combine partial pages
// when deciding whether the Engine should keep or restart a producer.
func (u Usecase) desiredLiveViewers(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, cameras []camera.Camera) (map[uint64]liveViewers, error) {
	const limit = 100
	sessions, meta, err := u.LiveStreamSessions.ListLiveStreamSessions(ctx, rctx, pagination.Pagination{Page: 1, PerPage: limit}, livestreamsessionrepo.ListFilter{DvrID: dvrID, OnlyActive: true})
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]liveViewers)
	if len(sessions) < limit && meta.Total <= uint64(len(sessions)) {
		for _, s := range sessions {
			if s.DvrID != dvrID {
				continue
			}
			v := out[s.CameraID]
			v.count++
			if v.profile == "" {
				v.profile, _ = explicitSessionStreamType(s)
			}
			out[s.CameraID] = v
		}
		return out, nil
	}
	// A full or incomplete page may omit entire cameras. Fall back to exact
	// counts in that case, bounding memory even for very large viewer counts.
	for _, cam := range cameras {
		if !eligibleLiveCamera(cam, dvrID) {
			continue
		}
		viewers, err := u.desiredLiveViewersForCamera(ctx, rctx, cam)
		if err != nil {
			return nil, err
		}
		if viewers.count > 0 {
			out[cam.ID] = viewers
		}
	}
	return out, nil
}

// A camera may move to another DVR before its previous sessions expire.
// Use the same pair for the total and for every page of the profile search.
func (u Usecase) desiredLiveViewersForCamera(ctx context.Context, rctx requestcontext.RequestContext, cam camera.Camera) (liveViewers, error) {
	const limit = 100
	filter := livestreamsessionrepo.ListFilter{DvrID: cam.DvrID, CameraID: cam.ID, OnlyActive: true}
	var viewers liveViewers
	for page := uint32(1); ; page++ {
		sessions, meta, err := u.LiveStreamSessions.ListLiveStreamSessions(ctx, rctx, pagination.Pagination{Page: page, PerPage: limit}, filter)
		if err != nil {
			return liveViewers{}, err
		}
		if page == 1 {
			// A short page is complete and newer than the separate SQL count.
			viewers.count = uint32(len(sessions))
			if len(sessions) == limit && meta.Total > limit {
				viewers.count = uint32(min(meta.Total, math.MaxUint32))
			}
		}
		for _, s := range sessions {
			if profile, ok := explicitSessionStreamType(s); ok {
				viewers.profile = profile
				return viewers, nil
			}
		}
		if len(sessions) < limit || uint64(page)*limit >= uint64(viewers.count) {
			return viewers, nil
		}
	}
}
