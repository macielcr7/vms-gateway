package vmsops

import (
	"context"
	"sort"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type DvrSyncSuggestedPatch struct {
	Model           *string
	FirmwareVersion *string
	SerialNumber    *string
	MaxChannels     *uint32
}

type DvrSyncPreviewDvr struct {
	ID              uint64
	Name            string
	Description     string
	IPAddress       string
	Port            uint32
	Username        string
	Manufacturer    string
	Model           string
	FirmwareVersion string
	SerialNumber    string
	Status          dvrentity.DvrStatus
	MaxChannels     uint32
}

type DvrSyncExistingCamera struct {
	ID                      uint64
	Name                    string
	Description             string
	StreamType              cameraentity.StreamType
	Status                  cameraentity.CameraStatus
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

type DvrSyncPreviewCamera struct {
	Channel              uint32
	DiscoveredName       string
	ExistingCamera       *DvrSyncExistingCamera
	SuggestedName        string
	SuggestedDescription string
	SuggestedStreamType  cameraentity.StreamType
	Action               string
	DefaultSelected      bool
	ReadOK               bool
	SdkError             uint32
}

type DvrSyncPreviewSummary struct {
	DiscoveredChannels uint32
	NamedChannels      uint32
	ExistingCameras    uint32
	ToCreate           uint32
	ToUpdate           uint32
	Unchanged          uint32
	Errors             uint32
}

type DvrSyncPreviewOutput struct {
	Dvr struct {
		Catalog        DvrSyncPreviewDvr
		Discovered     interfaces.DvrCatalogSnapshot
		SuggestedPatch DvrSyncSuggestedPatch
	}
	Cameras []DvrSyncPreviewCamera
	Summary DvrSyncPreviewSummary
}

type DvrSyncApplyCameraInput struct {
	Channel     uint32
	Selected    bool
	Name        string
	Description string
	StreamType  cameraentity.StreamType
}

type DvrSyncApplyInput struct {
	DvrID             uint64
	UpdateDvrMetadata bool
	DvrPatch          DvrSyncSuggestedPatch
	Cameras           []DvrSyncApplyCameraInput
}

type DvrSyncApplyItem struct {
	Channel  uint32
	Action   string
	CameraID uint64
	Name     string
}

type DvrSyncApplyOutput struct {
	DvrUpdated bool
	Created    uint32
	Updated    uint32
	Skipped    uint32
	Items      []DvrSyncApplyItem
}

func (u Usecase) PreviewDvrSync(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (DvrSyncPreviewOutput, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
		return DvrSyncPreviewOutput{}, interfaces.ErrUnavailable
	}
	if dvrID == 0 {
		return DvrSyncPreviewOutput{}, interfaces.ErrInvalidArgument
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		return DvrSyncPreviewOutput{}, err
	}
	if !isDvrCatalogSyncSupported(dvr.Manufacturer) {
		return DvrSyncPreviewOutput{}, interfaces.ErrNotImplemented
	}

	ok, snapshot, message, err := u.Engine.DiscoverDvrCatalog(ctx, rctx, interfaces.DiscoverDvrCatalogInput{
		Dvr: toEngineDvrRuntime(dvr),
	})
	if err != nil {
		return DvrSyncPreviewOutput{}, err
	}
	if !ok {
		switch strings.TrimSpace(message) {
		case "ownership_conflict":
			return DvrSyncPreviewOutput{}, interfaces.ErrConflict
		default:
			return DvrSyncPreviewOutput{}, interfaces.ErrUnavailable
		}
	}

	existingCameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return DvrSyncPreviewOutput{}, err
	}

	existingByChannel := make(map[uint32]cameraentity.Camera, len(existingCameras))
	for _, item := range existingCameras {
		existingByChannel[item.Channel] = item
	}

	out := DvrSyncPreviewOutput{}
	out.Dvr.Catalog = DvrSyncPreviewDvr{
		ID:              dvr.ID,
		Name:            dvr.Name,
		Description:     dvr.Description,
		IPAddress:       dvr.IPAddress,
		Port:            dvr.Port,
		Username:        dvr.Username,
		Manufacturer:    dvr.Manufacturer,
		Model:           dvr.Model,
		FirmwareVersion: dvr.FirmwareVersion,
		SerialNumber:    dvr.SerialNumber,
		Status:          dvr.Status,
		MaxChannels:     dvr.MaxChannels,
	}
	out.Dvr.Discovered = snapshot
	out.Dvr.SuggestedPatch = buildSuggestedDvrPatch(dvr, snapshot)
	out.Summary.DiscoveredChannels = snapshot.ReportedChannels
	out.Summary.NamedChannels = snapshot.NamedChannels
	out.Summary.ExistingCameras = uint32(len(existingCameras))

	for _, discovered := range snapshot.Cameras {
		if !discovered.ReadOK || strings.TrimSpace(discovered.Name) == "" {
			out.Summary.Errors++
			continue
		}

		item := DvrSyncPreviewCamera{
			Channel:        discovered.Channel,
			DiscoveredName: strings.TrimSpace(discovered.Name),
			SuggestedName:  strings.TrimSpace(discovered.Name),
			ReadOK:         discovered.ReadOK,
			SdkError:       discovered.SdkError,
		}

		existing, exists := existingByChannel[discovered.Channel]
		if !exists {
			item.Action = "create"
			item.DefaultSelected = true
			item.SuggestedDescription = ""
			item.SuggestedStreamType = cameraentity.StreamTypeMain
			out.Summary.ToCreate++
			out.Cameras = append(out.Cameras, item)
			continue
		}

		streamType := existing.StreamType
		if streamType == "" || streamType == cameraentity.StreamTypeUnspecified {
			streamType = cameraentity.StreamTypeMain
		}
		item.ExistingCamera = &DvrSyncExistingCamera{
			ID:                      existing.ID,
			Name:                    existing.Name,
			Description:             existing.Description,
			StreamType:              streamType,
			Status:                  existing.Status,
			RecordingEnabled:        existing.RecordingEnabled,
			StreamingEnabled:        existing.StreamingEnabled,
			ContinuousStreamEnabled: existing.ContinuousStreamEnabled,
		}
		item.SuggestedDescription = strings.TrimSpace(existing.Description)
		item.SuggestedStreamType = streamType
		needsUpdate := strings.TrimSpace(existing.Name) != item.SuggestedName ||
			existing.Description != item.SuggestedDescription ||
			existing.StreamType != item.SuggestedStreamType
		if needsUpdate {
			item.Action = "update"
			item.DefaultSelected = true
			out.Summary.ToUpdate++
		} else {
			item.Action = "unchanged"
			out.Summary.Unchanged++
		}
		out.Cameras = append(out.Cameras, item)
	}

	sort.Slice(out.Cameras, func(i, j int) bool {
		if out.Cameras[i].Channel != out.Cameras[j].Channel {
			return out.Cameras[i].Channel < out.Cameras[j].Channel
		}
		return out.Cameras[i].SuggestedName < out.Cameras[j].SuggestedName
	})
	return out, nil
}

func (u Usecase) ApplyDvrSync(ctx context.Context, rctx requestcontext.RequestContext, in DvrSyncApplyInput) (DvrSyncApplyOutput, error) {
	if u.Dvrs == nil || u.Cameras == nil {
		return DvrSyncApplyOutput{}, interfaces.ErrUnavailable
	}
	if in.DvrID == 0 {
		return DvrSyncApplyOutput{}, interfaces.ErrInvalidArgument
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, in.DvrID)
	if err != nil {
		return DvrSyncApplyOutput{}, err
	}
	if !isDvrCatalogSyncSupported(dvr.Manufacturer) {
		return DvrSyncApplyOutput{}, interfaces.ErrNotImplemented
	}

	existingCameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, in.DvrID)
	if err != nil {
		return DvrSyncApplyOutput{}, err
	}
	existingByChannel := make(map[uint32]cameraentity.Camera, len(existingCameras))
	for _, item := range existingCameras {
		existingByChannel[item.Channel] = item
	}

	out := DvrSyncApplyOutput{}
	if in.UpdateDvrMetadata {
		patch := toDvrPatch(in.DvrPatch)
		if hasDvrPatch(patch) {
			if _, err := u.Dvrs.UpdateDvr(ctx, rctx, in.DvrID, patch); err != nil {
				return DvrSyncApplyOutput{}, err
			}
			out.DvrUpdated = true
		}
	}

	for _, item := range in.Cameras {
		if !item.Selected {
			out.Skipped++
			continue
		}

		name := strings.TrimSpace(item.Name)
		if name == "" {
			return DvrSyncApplyOutput{}, interfaces.ErrInvalidArgument
		}
		description := strings.TrimSpace(item.Description)
		streamType := normalizeSyncStreamType(item.StreamType)
		if streamType == cameraentity.StreamTypeUnspecified {
			return DvrSyncApplyOutput{}, interfaces.ErrInvalidArgument
		}

		existing, exists := existingByChannel[item.Channel]
		if !exists {
			camera := cameraentity.Camera{
				DvrID:                   in.DvrID,
				Channel:                 item.Channel,
				Name:                    name,
				Description:             description,
				StreamType:              streamType,
				Status:                  cameraentity.CameraStatusActive,
				RecordingEnabled:        true,
				StreamingEnabled:        true,
				ContinuousStreamEnabled: false,
			}
			if err := camera.Validate(); err != nil {
				return DvrSyncApplyOutput{}, interfaces.ErrInvalidArgument
			}
			created, err := u.Cameras.CreateCamera(ctx, rctx, camera)
			if err != nil {
				return DvrSyncApplyOutput{}, err
			}
			out.Created++
			out.Items = append(out.Items, DvrSyncApplyItem{
				Channel:  item.Channel,
				Action:   "created",
				CameraID: created.ID,
				Name:     created.Name,
			})
			continue
		}

		patch := cameraentity.CameraPatch{
			Name:        &name,
			Description: &description,
			StreamType:  &streamType,
		}
		updated, err := u.Cameras.UpdateCamera(ctx, rctx, existing.ID, patch)
		if err != nil {
			return DvrSyncApplyOutput{}, err
		}
		out.Updated++
		out.Items = append(out.Items, DvrSyncApplyItem{
			Channel:  item.Channel,
			Action:   "updated",
			CameraID: updated.ID,
			Name:     updated.Name,
		})
	}

	sort.Slice(out.Items, func(i, j int) bool {
		if out.Items[i].Channel != out.Items[j].Channel {
			return out.Items[i].Channel < out.Items[j].Channel
		}
		return out.Items[i].CameraID < out.Items[j].CameraID
	})
	return out, nil
}

func buildSuggestedDvrPatch(dvr dvrentity.Dvr, snapshot interfaces.DvrCatalogSnapshot) DvrSyncSuggestedPatch {
	var out DvrSyncSuggestedPatch

	model := strings.TrimSpace(snapshot.DeviceTypeSDKEx)
	if model == "" {
		model = strings.TrimSpace(snapshot.DeviceTypeSDK)
	}
	if model != "" && model != strings.TrimSpace(dvr.Model) {
		out.Model = &model
	}

	firmware := strings.TrimSpace(snapshot.SoftwareVersion)
	if firmware != "" && firmware != strings.TrimSpace(dvr.FirmwareVersion) {
		out.FirmwareVersion = &firmware
	}

	serial := strings.TrimSpace(snapshot.SerialNumber)
	if serial != "" && serial != strings.TrimSpace(dvr.SerialNumber) {
		out.SerialNumber = &serial
	}

	if snapshot.ReportedChannels > 0 && snapshot.ReportedChannels != dvr.MaxChannels {
		value := snapshot.ReportedChannels
		out.MaxChannels = &value
	}

	return out
}

func normalizeSyncStreamType(value cameraentity.StreamType) cameraentity.StreamType {
	switch strings.ToLower(strings.TrimSpace(string(value))) {
	case "", string(cameraentity.StreamTypeMain):
		return cameraentity.StreamTypeMain
	case string(cameraentity.StreamTypeSub):
		return cameraentity.StreamTypeSub
	default:
		return cameraentity.StreamTypeUnspecified
	}
}

func toDvrPatch(in DvrSyncSuggestedPatch) dvrentity.DvrPatch {
	return dvrentity.DvrPatch{
		Model:           in.Model,
		FirmwareVersion: in.FirmwareVersion,
		SerialNumber:    in.SerialNumber,
		MaxChannels:     in.MaxChannels,
	}
}

func hasDvrPatch(in dvrentity.DvrPatch) bool {
	return in.Model != nil || in.FirmwareVersion != nil || in.SerialNumber != nil || in.MaxChannels != nil
}

func isDvrCatalogSyncSupported(manufacturer string) bool {
	switch dvrentity.NormalizeManufacturer(manufacturer) {
	case dvrentity.ManufacturerDahua, dvrentity.ManufacturerHikvision:
		return true
	default:
		return false
	}
}
