package dvrsync

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	bulkoperationjobsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/bulk_operation_jobs"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) PostV1VmsDvrDvrIdSyncPreview(c *gin.Context, dvrId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.sync.preview", "dvrs.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := validateSyncDvrID(dvrId); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.PreviewDvrSync(r.Context(), middleware.RequestContext(r), uint64(dvrId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.DvrSyncPreviewResponse{Data: toOpenAPIDvrSyncPreview(out)}, nil
	})
}

func (h Handler) PostV1VmsDvrsSyncPreviewJobs(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.sync.preview_batch", "dvrs.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req openapi.DvrSyncPreviewBatchJobRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if len(req.DvrIds) == 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "dvr_ids is required"}
		}

		dvrIDs := make([]uint64, 0, len(req.DvrIds))
		for _, dvrID := range req.DvrIds {
			if httpErr := validateSyncDvrID(dvrID); httpErr != nil {
				return 0, nil, httpErr
			}
			dvrIDs = append(dvrIDs, uint64(dvrID))
		}

		out, err := h.ctx.Deps.VmsUC.RunDvrSyncPreviewBatchJob(r.Context(), middleware.RequestContext(r), vmsops.DvrSyncPreviewBatchJobParams{
			DvrIDs: dvrIDs,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.DvrSyncPreviewBatchJobResponse{
			Data: toOpenAPIDvrSyncPreviewBatchJobResult(out),
		}, nil
	})
}

func (h Handler) PostV1VmsDvrsSyncApplyJobs(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.sync.apply_batch", "dvrs.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := h.requirePermission(r, "cameras.write"); httpErr != nil {
			return 0, nil, httpErr
		}

		var req openapi.DvrSyncApplyBatchJobRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if len(req.DvrIds) == 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "dvr_ids is required"}
		}

		dvrIDs := make([]uint64, 0, len(req.DvrIds))
		for _, dvrID := range req.DvrIds {
			if httpErr := validateSyncDvrID(dvrID); httpErr != nil {
				return 0, nil, httpErr
			}
			dvrIDs = append(dvrIDs, uint64(dvrID))
		}

		out, err := h.ctx.Deps.VmsUC.RunDvrSyncApplyBatchJob(r.Context(), middleware.RequestContext(r), vmsops.DvrSyncApplyBatchJobParams{
			DvrIDs: dvrIDs,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.DvrSyncApplyBatchJobResponse{
			Data: toOpenAPIDvrSyncApplyBatchJobResult(out),
		}, nil
	})
}

func (h Handler) PostV1VmsDvrsImportJobs(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		return h.requirePermission(r, "cameras.write")
	}}
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.import_jobs.enqueue", "dvrs.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.import_jobs.enqueue", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := h.requirePermission(r, "cameras.write"); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.PostV1VmsDvrsImportJobsJSONRequestBody
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if len(req.Dvrs) == 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "dvrs is required"}
			}

			params, httpErr := toDvrJsonImportJobParams(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			job, err := h.ctx.Deps.VmsUC.EnqueueDvrImportJob(r.Context(), middleware.RequestContext(r), params)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) PostV1VmsDvrDvrIdSyncApply(c *gin.Context, dvrId int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		if httpErr := h.requirePermission(r, "cameras.write"); httpErr != nil {
			return httpErr
		}
		var cached openapi.DvrSyncApplyResponse
		if err := json.Unmarshal(body, &cached); err != nil {
			return &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached DVR sync result is unavailable"}
		}
		cameraIDs := make([]uint64, 0, len(cached.Data.Items))
		for _, item := range cached.Data.Items {
			if item.CameraId > 0 {
				cameraIDs = append(cameraIDs, uint64(item.CameraId))
			}
		}
		return middleware.MapError(h.ctx.Deps.VmsUC.EnsureDvrCameraAccess(r.Context(), middleware.RequestContext(r), uint64(dvrId), cameraIDs))
	}}
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.sync.apply", "dvrs.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.sync.apply", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateSyncDvrID(dvrId); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := h.requirePermission(r, "cameras.write"); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.PostV1VmsDvrDvrIdSyncApplyJSONRequestBody
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := validateApplyRequest(req); httpErr != nil {
				return 0, nil, httpErr
			}

			out, err := h.ctx.Deps.VmsUC.ApplyDvrSync(r.Context(), middleware.RequestContext(r), toApplyInput(uint64(dvrId), req))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.DvrSyncApplyResponse{Data: toOpenAPIDvrSyncApplyResult(out)}, nil
		}),
	)
}

func toOpenAPIDvrSyncPreviewBatchJobResult(in vmsops.DvrSyncPreviewBatchJobResult) openapi.DvrSyncPreviewBatchJobResult {
	items := make([]openapi.DvrSyncPreviewBatchJobItem, 0, len(in.Items))
	for _, item := range in.Items {
		out := openapi.DvrSyncPreviewBatchJobItem{
			DvrId:             int64(item.DvrID),
			Status:            openapi.DvrSyncPreviewBatchJobItemStatus(item.Status),
			HasSuggestedPatch: item.HasSuggestedPatch,
		}
		if item.Message != "" {
			out.Message = &item.Message
		}
		if item.Preview != nil {
			preview := toOpenAPIDvrSyncPreview(*item.Preview)
			out.Preview = &preview
		}
		items = append(items, out)
	}
	return openapi.DvrSyncPreviewBatchJobResult{
		Job:   bulkoperationjobsh.ToOpenAPIBulkOperationJob(in.Job),
		Items: items,
	}
}

func toOpenAPIDvrSyncApplyBatchJobResult(in vmsops.DvrSyncApplyBatchJobResult) openapi.DvrSyncApplyBatchJobResult {
	items := make([]openapi.DvrSyncApplyBatchJobItem, 0, len(in.Items))
	for _, item := range in.Items {
		out := openapi.DvrSyncApplyBatchJobItem{
			DvrId:  int64(item.DvrID),
			Status: openapi.DvrSyncApplyBatchJobItemStatus(item.Status),
		}
		if item.Message != "" {
			out.Message = &item.Message
		}
		if item.Result != nil {
			result := toOpenAPIDvrSyncApplyResult(*item.Result)
			out.Result = &result
		}
		items = append(items, out)
	}
	return openapi.DvrSyncApplyBatchJobResult{
		Job:   bulkoperationjobsh.ToOpenAPIBulkOperationJob(in.Job),
		Items: items,
	}
}

func (h Handler) requirePermission(r *http.Request, permission string) *middleware.HTTPError {
	if strings.TrimSpace(permission) == "" {
		return nil
	}
	if h.ctx.Deps.RBAC == nil {
		return &middleware.HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "rbac dependency unavailable"}
	}
	ok, err := h.ctx.Deps.RBAC.HasPermission(r.Context(), middleware.RequestContext(r), middleware.RoleID(r), permission, time.Now().UTC())
	if err != nil {
		return &middleware.HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "rbac dependency unavailable"}
	}
	if !ok {
		return &middleware.HTTPError{Status: http.StatusForbidden, Code: "forbidden", Message: "missing permission"}
	}
	return nil
}

func validateSyncDvrID(dvrID int64) *middleware.HTTPError {
	return shared.ValidateStruct(struct {
		DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
	}{DvrID: dvrID})
}

func validateApplyRequest(req openapi.DvrSyncApplyRequest) *middleware.HTTPError {
	if req.DvrPatch != nil {
		if req.DvrPatch.Model != nil {
			value := strings.TrimSpace(*req.DvrPatch.Model)
			if httpErr := shared.ValidateStruct(struct {
				Model string `json:"model" valid:"stringlength(0|100)"`
			}{Model: value}); httpErr != nil {
				return httpErr
			}
		}
		if req.DvrPatch.FirmwareVersion != nil {
			value := strings.TrimSpace(*req.DvrPatch.FirmwareVersion)
			if httpErr := shared.ValidateStruct(struct {
				FirmwareVersion string `json:"firmware_version" valid:"stringlength(0|50)"`
			}{FirmwareVersion: value}); httpErr != nil {
				return httpErr
			}
		}
		if req.DvrPatch.SerialNumber != nil {
			value := strings.TrimSpace(*req.DvrPatch.SerialNumber)
			if httpErr := shared.ValidateStruct(struct {
				SerialNumber string `json:"serial_number" valid:"stringlength(0|100)"`
			}{SerialNumber: value}); httpErr != nil {
				return httpErr
			}
		}
		if req.DvrPatch.MaxChannels != nil {
			if httpErr := shared.ValidateStruct(struct {
				MaxChannels int `json:"max_channels" valid:"range(1|2147483647)"`
			}{MaxChannels: *req.DvrPatch.MaxChannels}); httpErr != nil {
				return httpErr
			}
		}
	}

	for i, item := range req.Cameras {
		if httpErr := shared.ValidateStruct(struct {
			Channel int `json:"channel" valid:"range(0|2147483647)"`
		}{Channel: item.Channel}); httpErr != nil {
			return shared.PrefixValidationError("cameras["+itoa(i)+"]", httpErr)
		}
		name := strings.TrimSpace(item.Name)
		if httpErr := shared.ValidateStruct(struct {
			Name string `json:"name" valid:"required,stringlength(1|100)"`
		}{Name: name}); httpErr != nil {
			return shared.PrefixValidationError("cameras["+itoa(i)+"]", httpErr)
		}
		description := strings.TrimSpace(shared.StringPtr(item.Description))
		if httpErr := shared.ValidateStruct(struct {
			Description string `json:"description" valid:"stringlength(0|255)"`
		}{Description: description}); httpErr != nil {
			return shared.PrefixValidationError("cameras["+itoa(i)+"]", httpErr)
		}
		streamType := strings.ToLower(strings.TrimSpace(string(item.StreamType)))
		if httpErr := shared.ValidateStruct(struct {
			StreamType string `json:"stream_type" valid:"required,in(main|sub)"`
		}{StreamType: streamType}); httpErr != nil {
			return shared.PrefixValidationError("cameras["+itoa(i)+"]", httpErr)
		}
	}

	return nil
}

func toApplyInput(dvrID uint64, req openapi.DvrSyncApplyRequest) vmsops.DvrSyncApplyInput {
	out := vmsops.DvrSyncApplyInput{
		DvrID:             dvrID,
		UpdateDvrMetadata: req.UpdateDvrMetadata,
		Cameras:           make([]vmsops.DvrSyncApplyCameraInput, 0, len(req.Cameras)),
	}
	if req.DvrPatch != nil {
		out.DvrPatch = toSuggestedPatch(*req.DvrPatch)
	}
	for _, item := range req.Cameras {
		out.Cameras = append(out.Cameras, vmsops.DvrSyncApplyCameraInput{
			Channel:     uint32(item.Channel),
			Selected:    item.Selected,
			Name:        strings.TrimSpace(item.Name),
			Description: strings.TrimSpace(shared.StringPtr(item.Description)),
			StreamType:  cameraentity.StreamType(strings.ToLower(strings.TrimSpace(string(item.StreamType)))),
		})
	}
	return out
}

func toSuggestedPatch(in openapi.DvrSyncSuggestedDvrPatch) vmsops.DvrSyncSuggestedPatch {
	out := vmsops.DvrSyncSuggestedPatch{
		Model:           trimStringPointer(in.Model),
		FirmwareVersion: trimStringPointer(in.FirmwareVersion),
		SerialNumber:    trimStringPointer(in.SerialNumber),
	}
	if in.MaxChannels != nil {
		value := uint32(*in.MaxChannels)
		out.MaxChannels = &value
	}
	return out
}

func toDvrJsonImportJobParams(req openapi.DvrJsonImportJobRequest) (vmsops.DvrJSONImportJobParams, *middleware.HTTPError) {
	out := vmsops.DvrJSONImportJobParams{
		SourceName:          strings.TrimSpace(shared.StringPtr(req.SourceName)),
		ValidateAfterImport: true,
		Records:             make([]vmsops.DvrJSONImportRecordParams, 0, len(req.Dvrs)),
	}
	if req.Options != nil && req.Options.ValidateAfterImport != nil {
		out.ValidateAfterImport = *req.Options.ValidateAfterImport
	}

	for index, item := range req.Dvrs {
		record, httpErr := toDvrJsonImportRecordParams(item)
		if httpErr != nil {
			return vmsops.DvrJSONImportJobParams{}, shared.PrefixValidationError("dvrs["+itoa(index)+"]", httpErr)
		}
		out.Records = append(out.Records, record)
	}

	return out, nil
}

func toDvrJsonImportRecordParams(req openapi.DvrJsonImportRecordRequest) (vmsops.DvrJSONImportRecordParams, *middleware.HTTPError) {
	input := dvrentity.Dvr{
		Name:         strings.TrimSpace(req.Name),
		Description:  strings.TrimSpace(shared.StringPtr(req.Description)),
		IPAddress:    strings.TrimSpace(req.IpAddress),
		Username:     strings.TrimSpace(req.Username),
		Manufacturer: dvrentity.NormalizeManufacturer(string(req.Manufacturer)),
		Model:        strings.TrimSpace(shared.StringPtr(req.Model)),
	}
	if req.Port != nil {
		input.Port = uint32(*req.Port)
	}
	if req.Status != nil {
		input.Status = dvrentity.DvrStatus(strings.ToLower(strings.TrimSpace(string(*req.Status))))
	}
	if req.MaxChannels != nil {
		input.MaxChannels = uint32(*req.MaxChannels)
	}
	if err := input.Validate(); err != nil {
		return vmsops.DvrJSONImportRecordParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}

	record := vmsops.DvrJSONImportRecordParams{
		ExternalRef: strings.TrimSpace(shared.StringPtr(req.ExternalRef)),
		Dvr:         input,
		Password:    strings.TrimSpace(shared.StringPtr(req.Password)),
		Cameras:     make([]vmsops.DvrJSONImportCameraParams, 0, len(dvrJsonImportCameras(req.Cameras))),
	}
	for index, item := range dvrJsonImportCameras(req.Cameras) {
		cameraInput, httpErr := toDvrJsonImportCameraParams(item)
		if httpErr != nil {
			return vmsops.DvrJSONImportRecordParams{}, shared.PrefixValidationError("cameras["+itoa(index)+"]", httpErr)
		}
		record.Cameras = append(record.Cameras, cameraInput)
	}
	return record, nil
}

func toDvrJsonImportCameraParams(req openapi.DvrJsonImportCameraRequest) (vmsops.DvrJSONImportCameraParams, *middleware.HTTPError) {
	input := cameraentity.Camera{
		DvrID:                   1,
		Channel:                 uint32(req.Channel),
		Name:                    strings.TrimSpace(req.Name),
		Description:             strings.TrimSpace(shared.StringPtr(req.Description)),
		Model:                   strings.TrimSpace(shared.StringPtr(req.Model)),
		RecordingEnabled:        boolPtrValue(req.RecordingEnabled, true),
		StreamingEnabled:        boolPtrValue(req.StreamingEnabled, true),
		ContinuousStreamEnabled: boolPtrValue(req.ContinuousStreamEnabled, false),
	}
	if req.StreamType != nil {
		input.StreamType = cameraentity.StreamType(strings.ToLower(strings.TrimSpace(string(*req.StreamType))))
	}
	if req.Status != nil {
		input.Status = cameraentity.CameraStatus(strings.ToLower(strings.TrimSpace(string(*req.Status))))
	}
	if err := input.Validate(); err != nil {
		return vmsops.DvrJSONImportCameraParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	return vmsops.DvrJSONImportCameraParams{
		Channel:                 input.Channel,
		Name:                    input.Name,
		Description:             input.Description,
		Model:                   input.Model,
		StreamType:              input.StreamType,
		Status:                  input.Status,
		RecordingEnabled:        input.RecordingEnabled,
		StreamingEnabled:        input.StreamingEnabled,
		ContinuousStreamEnabled: input.ContinuousStreamEnabled,
	}, nil
}

func dvrJsonImportCameras(items *[]openapi.DvrJsonImportCameraRequest) []openapi.DvrJsonImportCameraRequest {
	if items == nil {
		return nil
	}
	return *items
}

func boolPtrValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func toOpenAPIDvrSyncPreview(in vmsops.DvrSyncPreviewOutput) openapi.DvrSyncPreview {
	out := openapi.DvrSyncPreview{
		Dvr: openapi.DvrSyncPreviewDvrEnvelope{
			Catalog:        toOpenAPISyncDvr(in.Dvr.Catalog),
			Discovered:     toOpenAPIDiscoveredDvr(in.Dvr.Discovered),
			SuggestedPatch: toOpenAPIDvrPatch(in.Dvr.SuggestedPatch),
		},
		Cameras: make([]openapi.DvrSyncPreviewCamera, 0, len(in.Cameras)),
		Summary: openapi.DvrSyncPreviewSummary{
			DiscoveredChannels: int(in.Summary.DiscoveredChannels),
			NamedChannels:      int(in.Summary.NamedChannels),
			ExistingCameras:    int(in.Summary.ExistingCameras),
			ToCreate:           int(in.Summary.ToCreate),
			ToUpdate:           int(in.Summary.ToUpdate),
			Unchanged:          int(in.Summary.Unchanged),
			Errors:             int(in.Summary.Errors),
		},
	}

	for _, item := range in.Cameras {
		out.Cameras = append(out.Cameras, openapi.DvrSyncPreviewCamera{
			Action:               openapi.DvrSyncPreviewCameraAction(item.Action),
			Channel:              int(item.Channel),
			DefaultSelected:      item.DefaultSelected,
			DiscoveredName:       item.DiscoveredName,
			ExistingCamera:       toOpenAPIExistingCamera(item.ExistingCamera),
			ReadOk:               item.ReadOK,
			SdkError:             int(item.SdkError),
			SuggestedDescription: item.SuggestedDescription,
			SuggestedName:        item.SuggestedName,
			SuggestedStreamType:  openapi.DvrSyncPreviewCameraSuggestedStreamType(item.SuggestedStreamType),
		})
	}

	return out
}

func toOpenAPIDvrSyncApplyResult(in vmsops.DvrSyncApplyOutput) openapi.DvrSyncApplyResult {
	out := openapi.DvrSyncApplyResult{
		Created:    int(in.Created),
		DvrUpdated: in.DvrUpdated,
		Items:      make([]openapi.DvrSyncApplyItem, 0, len(in.Items)),
		Skipped:    int(in.Skipped),
		Updated:    int(in.Updated),
	}
	for _, item := range in.Items {
		out.Items = append(out.Items, openapi.DvrSyncApplyItem{
			Action:   openapi.DvrSyncApplyItemAction(item.Action),
			CameraId: int64(item.CameraID),
			Channel:  int(item.Channel),
			Name:     item.Name,
		})
	}
	return out
}

func toOpenAPISyncDvr(in vmsops.DvrSyncPreviewDvr) openapi.Dvr {
	out := openapi.Dvr{
		Id:           int64(in.ID),
		Name:         in.Name,
		IpAddress:    in.IPAddress,
		Username:     in.Username,
		Manufacturer: openapi.DvrManufacturer(dvrentity.NormalizeManufacturer(in.Manufacturer)),
		Status:       openapi.DvrStatus(in.Status),
	}
	out.Description = shared.StringPtrIfNonEmpty(in.Description)
	out.Model = shared.StringPtrIfNonEmpty(in.Model)
	out.FirmwareVersion = shared.StringPtrIfNonEmpty(in.FirmwareVersion)
	out.SerialNumber = shared.StringPtrIfNonEmpty(in.SerialNumber)
	out.Port = shared.IntPtrIfNonZero(in.Port)
	out.MaxChannels = shared.IntPtrIfNonZero(in.MaxChannels)
	return out
}

func toOpenAPIDiscoveredDvr(in interfaces.DvrCatalogSnapshot) openapi.DvrSyncDiscoveredDvr {
	out := openapi.DvrSyncDiscoveredDvr{
		Cameras:          make([]openapi.DvrSyncDiscoveredCamera, 0, len(in.Cameras)),
		DeviceTypeSdk:    in.DeviceTypeSDK,
		DeviceTypeSdkEx:  in.DeviceTypeSDKEx,
		MachineName:      in.MachineName,
		NamedChannels:    int(in.NamedChannels),
		ReportedChannels: int(in.ReportedChannels),
		SerialNumber:     in.SerialNumber,
		SoftwareVersion:  in.SoftwareVersion,
		Vendor:           in.Vendor,
	}
	for _, item := range in.Cameras {
		out.Cameras = append(out.Cameras, openapi.DvrSyncDiscoveredCamera{
			Channel:  int(item.Channel),
			Name:     item.Name,
			ReadOk:   item.ReadOK,
			SdkError: int(item.SdkError),
		})
	}
	return out
}

func toOpenAPIDvrPatch(in vmsops.DvrSyncSuggestedPatch) openapi.DvrSyncSuggestedDvrPatch {
	out := openapi.DvrSyncSuggestedDvrPatch{
		Model:           trimStringPointer(in.Model),
		FirmwareVersion: trimStringPointer(in.FirmwareVersion),
		SerialNumber:    trimStringPointer(in.SerialNumber),
	}
	if in.MaxChannels != nil {
		value := int(*in.MaxChannels)
		out.MaxChannels = &value
	}
	return out
}

func toOpenAPIExistingCamera(in *vmsops.DvrSyncExistingCamera) *openapi.DvrSyncExistingCamera {
	if in == nil {
		return nil
	}
	return &openapi.DvrSyncExistingCamera{
		ContinuousStreamEnabled: in.ContinuousStreamEnabled,
		Description:             in.Description,
		Id:                      int64(in.ID),
		Name:                    in.Name,
		RecordingEnabled:        in.RecordingEnabled,
		Status:                  openapi.DvrSyncExistingCameraStatus(in.Status),
		StreamType:              openapi.DvrSyncExistingCameraStreamType(in.StreamType),
		StreamingEnabled:        in.StreamingEnabled,
	}
}

func trimStringPointer[T ~string](in *T) *string {
	if in == nil {
		return nil
	}
	value := strings.TrimSpace(string(*in))
	if value == "" {
		return nil
	}
	return &value
}

func itoa(v int) string {
	return strconv.Itoa(v)
}
