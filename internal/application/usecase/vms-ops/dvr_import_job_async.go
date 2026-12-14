package vmsops

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

const (
	bulkOperationKindDvrJSONImport           = "dvr_json_import"
	bulkOperationResourceKindDvrImportRecord = "dvr_import_record"

	dvrImportPhaseCreatingDvr = "creating_dvr"
	dvrImportPhaseDvrCreated  = "dvr_created"

	dvrImportRecordStatusCompleted = "completed"
	dvrImportRecordStatusPartial   = "partial"
	dvrImportRecordStatusFailed    = "failed"
)

type DvrJSONImportJobParams struct {
	SourceName          string
	ValidateAfterImport bool
	Records             []DvrJSONImportRecordParams
}

type DvrJSONImportRecordParams struct {
	ExternalRef string
	Dvr         dvrentity.Dvr
	Password    string
	Cameras     []DvrJSONImportCameraParams
}

type DvrJSONImportCameraParams struct {
	Channel                 uint32
	Name                    string
	Description             string
	Model                   string
	StreamType              cameraentity.StreamType
	Status                  cameraentity.CameraStatus
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

type dvrImportJobRequestPayload struct {
	SourceName          string `json:"source_name,omitempty"`
	ValidateAfterImport bool   `json:"validate_after_import"`
	TotalRecords        uint32 `json:"total_records"`
}

type dvrImportJobCameraSummary struct {
	Requested uint32 `json:"requested"`
	Created   uint32 `json:"created"`
	Failed    uint32 `json:"failed"`
}

type dvrImportJobCameraFailure struct {
	Channel uint32 `json:"channel"`
	Name    string `json:"name,omitempty"`
	Reason  string `json:"reason"`
}

type dvrImportJobValidationResult struct {
	Executed               bool     `json:"executed"`
	LoginOK                bool     `json:"login_ok"`
	SyncOK                 bool     `json:"sync_ok"`
	Message                string   `json:"message,omitempty"`
	CamerasNotRegistered   []uint32 `json:"cameras_not_registered,omitempty"`
	CamerasMissingOnDevice []uint32 `json:"cameras_missing_on_device,omitempty"`
	CamerasWithDiff        []uint32 `json:"cameras_with_diff,omitempty"`
}

type dvrImportJobItemResult struct {
	Phase         string                       `json:"phase,omitempty"`
	ExternalRef   string                       `json:"external_ref,omitempty"`
	DvrName       string                       `json:"dvr_name,omitempty"`
	IPAddress     string                       `json:"ip_address,omitempty"`
	DvrStatus     string                       `json:"dvr_status,omitempty"`
	DvrID         uint64                       `json:"dvr_id,omitempty"`
	DvrMessage    string                       `json:"dvr_message,omitempty"`
	CameraSummary dvrImportJobCameraSummary    `json:"camera_summary"`
	FailedCameras []dvrImportJobCameraFailure  `json:"failed_cameras,omitempty"`
	Validation    dvrImportJobValidationResult `json:"validation"`
}

type dvrImportJobAggregate struct {
	Finalized            uint32
	Completed            uint32
	Partial              uint32
	Failed               uint32
	CamerasNotRegistered uint32
}

func (u Usecase) EnqueueDvrImportJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	params DvrJSONImportJobParams,
) (bulkjobentity.Job, error) {
	if u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if len(params.Records) == 0 {
		return bulkjobentity.Job{}, interfaces.ErrInvalidArgument
	}

	records, err := normalizeDvrImportRecords(params.Records)
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	scopeID := rctx.UserID
	if scopeID == 0 {
		scopeID = 1
	}

	requestPayload, err := json.Marshal(dvrImportJobRequestPayload{
		SourceName:          strings.TrimSpace(params.SourceName),
		ValidateAfterImport: params.ValidateAfterImport,
		TotalRecords:        uint32(len(records)),
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, len(records))
	for index := range records {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindDvrImportRecord,
			ResourceID:   uint64(index + 1),
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  bulkOperationKindDvrJSONImport,
		ScopeKind:      bulkOperationScopeKindUser,
		ScopeID:        scopeID,
		RequestPayload: string(requestPayload),
		Items:          items,
		IncludeItems:   true,
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"source_name":           strings.TrimSpace(params.SourceName),
		"total_records":         len(records),
		"validate_after_import": params.ValidateAfterImport,
	})

	message := interfaces.DvrImportJobMessage{
		JobID:               job.ID,
		RequestedByUserID:   scopeID,
		RequestedAt:         u.now().Format(timeRFC3339),
		OperationKind:       bulkOperationKindDvrJSONImport,
		SourceName:          strings.TrimSpace(params.SourceName),
		ValidateAfterImport: params.ValidateAfterImport,
		Records:             make([]interfaces.DvrImportJobMessageRecord, 0, len(records)),
	}
	for index, record := range records {
		message.Records = append(message.Records, toDvrImportJobMessageRecord(uint64(index+1), record))
	}

	if u.DvrImportJobPublisher == nil {
		failed, failErr := u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
			Status:        stringPtr("failed"),
			StatusMessage: stringPtr("Fila de importação de DVRs indisponível."),
			CompletedAt:   timePtrValue(u.now()),
			IncludeItems:  true,
		})
		if failErr == nil {
			u.emitDvrImportAlert(ctx, rctx, failed.ID, dvrImportJobAggregate{Failed: uint32(len(records))})
			return failed, nil
		}
		return job, nil
	}

	if err := u.DvrImportJobPublisher.PublishDvrImport(ctx, message); err != nil {
		failed, failErr := u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
			Status:        stringPtr("failed"),
			StatusMessage: stringPtr("Não foi possível enfileirar a importação de DVRs."),
			CompletedAt:   timePtrValue(u.now()),
			IncludeItems:  true,
		})
		if failErr == nil {
			u.emitDvrImportAlert(ctx, rctx, failed.ID, dvrImportJobAggregate{Failed: uint32(len(records))})
			return failed, nil
		}
		return job, nil
	}

	return job, nil
}

func (u Usecase) ProcessDvrImportJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	message interfaces.DvrImportJobMessage,
) error {
	if u.BulkOperationJobs == nil || u.Dvrs == nil || u.Cameras == nil {
		return interfaces.ErrUnavailable
	}
	if message.JobID == 0 || len(message.Records) == 0 {
		return interfaces.ErrInvalidArgument
	}

	job, err := u.BulkOperationJobs.GetBulkOperationJobSummary(ctx, rctx, message.JobID)
	if err != nil {
		return err
	}
	switch job.Status {
	case "completed", "failed", "partial":
		return nil
	}

	startedAt := u.now()
	if job.Status != "running" {
		_, err = u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
			Status:     stringPtr("running"),
			StartedAt:  &startedAt,
			TotalItems: uint32Ptr(uint32(len(message.Records))),
		})
		if err != nil {
			return err
		}
	}

	records := make(map[uint64]interfaces.DvrImportJobMessageRecord, len(message.Records))
	for _, record := range message.Records {
		records[record.ResourceID] = record
	}

	var aggregate dvrImportJobAggregate
	var afterID uint64
	for len(records) > 0 {
		page, err := u.BulkOperationJobs.ListBulkOperationJobItems(ctx, rctx, job.ID, afterID, 50)
		if err != nil {
			return err
		}
		for _, current := range page.Items {
			record, ok := records[current.ResourceID]
			if !ok || current.ResourceKind != bulkOperationResourceKindDvrImportRecord {
				continue
			}
			delete(records, current.ResourceID)
			if current.Status == "completed" || current.Status == "failed" {
				aggregateDvrImportResult(&aggregate, parseDvrImportJobItemResult(current.ResultMessage))
				continue
			}

			result, finalStatus, err := u.processDvrImportRecord(ctx, rctx, job.ID, current, record, message.ValidateAfterImport)
			if err != nil {
				return err
			}
			processedAt := u.now()
			if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvrImportRecord, record.ResourceID, bulkjobrepo.UpdateItemParams{
				Status:        finalStatus,
				ResultMessage: mustMarshalDvrImportJobItemResult(result),
				ProcessedAt:   &processedAt,
			}); err != nil {
				return err
			}
			aggregateDvrImportResult(&aggregate, result)
		}
		if page.NextAfterItemID == 0 {
			break
		}
		afterID = page.NextAfterItemID
	}
	if len(records) > 0 {
		return fmt.Errorf("%w: %d DVR import job records have no persisted item", interfaces.ErrNotFound, len(records))
	}

	summary := formatDvrImportJobSummary(aggregate)
	job, err = u.completeBulkOperationJob(
		ctx,
		rctx,
		job.ID,
		uint32(len(message.Records)),
		aggregate.Completed,
		aggregate.Partial+aggregate.Failed,
		summary,
		false,
	)
	if err != nil {
		return err
	}

	u.emitDvrImportAlert(ctx, rctx, job.ID, aggregate)
	return nil
}

func (u Usecase) processDvrImportRecord(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	jobID uint64,
	item bulkjobentity.JobItem,
	record interfaces.DvrImportJobMessageRecord,
	validateAfterImport bool,
) (dvrImportJobItemResult, string, error) {
	interim := parseDvrImportJobItemResult(item.ResultMessage)
	result := dvrImportJobItemResult{
		ExternalRef: record.ExternalRef,
		DvrName:     strings.TrimSpace(record.Name),
		IPAddress:   strings.TrimSpace(record.Dvr.IPAddress),
		Validation: dvrImportJobValidationResult{
			Executed: validateAfterImport,
		},
		CameraSummary: dvrImportJobCameraSummary{
			Requested: uint32(len(record.Cameras)),
		},
	}

	if jobID == 0 {
		jobID = item.JobID
	}

	dvrID := interim.DvrID
	if dvrID == 0 && item.Status == "running" {
		found, ok, err := u.findDvrForRunningImport(ctx, rctx, record)
		if err != nil {
			return dvrImportJobItemResult{}, "", err
		}
		if ok {
			dvrID = found.ID
		}
	}

	if dvrID == 0 {
		runningAt := u.now()
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, jobID, bulkOperationResourceKindDvrImportRecord, record.ResourceID, bulkjobrepo.UpdateItemParams{
			Status:        "running",
			ResultMessage: mustMarshalDvrImportJobItemResult(dvrImportJobItemResult{Phase: dvrImportPhaseCreatingDvr, ExternalRef: record.ExternalRef, DvrName: result.DvrName, IPAddress: result.IPAddress}),
			ProcessedAt:   &runningAt,
		}); err != nil {
			return dvrImportJobItemResult{}, "", err
		}

		created, createErr := u.Dvrs.CreateDvr(ctx, rctx, dvrentity.Dvr{
			Name:            result.DvrName,
			Description:     strings.TrimSpace(record.Description),
			IPAddress:       strings.TrimSpace(record.Dvr.IPAddress),
			Port:            record.Dvr.Port,
			Username:        strings.TrimSpace(record.Dvr.Username),
			Manufacturer:    strings.TrimSpace(record.Dvr.Manufacturer),
			Model:           strings.TrimSpace(record.Dvr.Model),
			Status:          dvrentity.DvrStatus(strings.TrimSpace(record.Status)),
			MaxChannels:     record.MaxChannels,
			FirmwareVersion: "",
			SerialNumber:    "",
		}, record.Dvr.Password)
		if createErr != nil {
			result.DvrStatus = dvrImportRecordStatusFailed
			result.DvrMessage = createErr.Error()
			return result, "failed", nil
		}
		dvrID = created.ID
		createdAt := u.now()
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, jobID, bulkOperationResourceKindDvrImportRecord, record.ResourceID, bulkjobrepo.UpdateItemParams{
			Status: "running",
			ResultMessage: mustMarshalDvrImportJobItemResult(dvrImportJobItemResult{
				Phase:       dvrImportPhaseDvrCreated,
				ExternalRef: record.ExternalRef,
				DvrName:     result.DvrName,
				IPAddress:   result.IPAddress,
				DvrID:       dvrID,
			}),
			ProcessedAt: &createdAt,
		}); err != nil {
			return dvrImportJobItemResult{}, "", err
		}
	}

	result.DvrID = dvrID

	existingCameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return dvrImportJobItemResult{}, "", err
	}
	existingByChannel := make(map[uint32]cameraentity.Camera, len(existingCameras))
	for _, camera := range existingCameras {
		existingByChannel[camera.Channel] = camera
	}

	for _, current := range record.Cameras {
		if _, ok := existingByChannel[current.Channel]; ok {
			result.CameraSummary.Created++
			continue
		}

		created, createErr := u.Cameras.CreateCamera(ctx, rctx, cameraentity.Camera{
			DvrID:                   dvrID,
			Channel:                 current.Channel,
			Name:                    strings.TrimSpace(current.Name),
			Description:             strings.TrimSpace(current.Description),
			Model:                   strings.TrimSpace(current.Model),
			StreamType:              cameraentity.StreamType(strings.TrimSpace(current.StreamType)),
			Status:                  cameraentity.CameraStatus(strings.TrimSpace(current.Status)),
			RecordingEnabled:        current.RecordingEnabled,
			StreamingEnabled:        current.StreamingEnabled,
			ContinuousStreamEnabled: current.ContinuousStreamEnabled,
		})
		if createErr != nil {
			result.CameraSummary.Failed++
			result.FailedCameras = append(result.FailedCameras, dvrImportJobCameraFailure{
				Channel: current.Channel,
				Name:    strings.TrimSpace(current.Name),
				Reason:  createErr.Error(),
			})
			continue
		}
		existingByChannel[created.Channel] = created
		result.CameraSummary.Created++
	}

	if validateAfterImport {
		validation, err := u.validateImportedDvr(ctx, rctx, dvrID)
		if err != nil {
			result.Validation = dvrImportJobValidationResult{
				Executed: true,
				LoginOK:  false,
				SyncOK:   false,
				Message:  err.Error(),
			}
		} else {
			result.Validation = validation
		}
	}

	result.DvrStatus = dvrImportRecordStatusCompleted
	result.DvrMessage = "DVR e câmeras importados com sucesso."
	if result.CameraSummary.Failed > 0 {
		result.DvrStatus = dvrImportRecordStatusPartial
		result.DvrMessage = "DVR importado com falhas em câmeras."
	}
	if validateAfterImport && (!result.Validation.LoginOK || !result.Validation.SyncOK) {
		result.DvrStatus = dvrImportRecordStatusPartial
		if result.Validation.Message != "" {
			result.DvrMessage = result.Validation.Message
		} else {
			result.DvrMessage = "DVR importado com divergências na validação."
		}
	}

	if result.DvrStatus == dvrImportRecordStatusCompleted {
		return result, "completed", nil
	}
	return result, "failed", nil
}

func (u Usecase) validateImportedDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvrImportJobValidationResult, error) {
	result := dvrImportJobValidationResult{Executed: true}
	if u.Engine == nil {
		return result, interfaces.ErrUnavailable
	}

	dvrRuntime, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		return result, err
	}

	ok, check, err := u.Engine.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{
		Dvr: toEngineDvrRuntime(dvrRuntime),
	})
	if err != nil {
		return result, err
	}
	result.LoginOK = ok
	if !ok {
		if strings.TrimSpace(check.Message) != "" {
			result.Message = strings.TrimSpace(check.Message)
		} else {
			result.Message = "login no DVR falhou"
		}
		result.SyncOK = false
		return result, nil
	}

	preview, err := u.PreviewDvrSync(ctx, rctx, dvrID)
	if err != nil {
		return result, err
	}

	result.LoginOK = true
	for _, item := range preview.Cameras {
		switch item.Action {
		case "create":
			result.CamerasNotRegistered = append(result.CamerasNotRegistered, item.Channel)
		case "update":
			result.CamerasWithDiff = append(result.CamerasWithDiff, item.Channel)
		}
	}

	existingCameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return result, err
	}
	discoveredChannels := make(map[uint32]struct{}, len(preview.Dvr.Discovered.Cameras))
	for _, item := range preview.Dvr.Discovered.Cameras {
		discoveredChannels[item.Channel] = struct{}{}
	}
	for _, item := range existingCameras {
		if _, ok := discoveredChannels[item.Channel]; !ok {
			result.CamerasMissingOnDevice = append(result.CamerasMissingOnDevice, item.Channel)
		}
	}

	result.SyncOK = len(result.CamerasNotRegistered) == 0 &&
		len(result.CamerasWithDiff) == 0 &&
		len(result.CamerasMissingOnDevice) == 0 &&
		preview.Summary.Errors == 0
	if result.SyncOK {
		result.Message = "login ok e câmeras sincronizadas"
	} else {
		result.Message = "login ok, mas existem divergências entre o catálogo e o DVR"
	}
	return result, nil
}

func normalizeDvrImportRecords(records []DvrJSONImportRecordParams) ([]DvrJSONImportRecordParams, error) {
	out := make([]DvrJSONImportRecordParams, 0, len(records))
	for _, record := range records {
		current := record
		current.ExternalRef = strings.TrimSpace(current.ExternalRef)
		current.Password = strings.TrimSpace(current.Password)
		if err := current.Dvr.Validate(); err != nil {
			return nil, interfaces.ErrInvalidArgument
		}
		seenChannels := make(map[uint32]struct{}, len(current.Cameras))
		normalizedCameras := make([]DvrJSONImportCameraParams, 0, len(current.Cameras))
		for _, camera := range current.Cameras {
			if camera.Channel == 0 {
				return nil, interfaces.ErrInvalidArgument
			}
			if _, ok := seenChannels[camera.Channel]; ok {
				return nil, interfaces.ErrInvalidArgument
			}
			seenChannels[camera.Channel] = struct{}{}
			item := camera
			candidate := cameraentity.Camera{
				DvrID:                   1,
				Channel:                 item.Channel,
				Name:                    item.Name,
				Description:             item.Description,
				Model:                   item.Model,
				StreamType:              item.StreamType,
				Status:                  item.Status,
				RecordingEnabled:        item.RecordingEnabled,
				StreamingEnabled:        item.StreamingEnabled,
				ContinuousStreamEnabled: item.ContinuousStreamEnabled,
			}
			if err := candidate.Validate(); err != nil {
				return nil, interfaces.ErrInvalidArgument
			}
			item.Name = candidate.Name
			item.Description = candidate.Description
			item.Model = candidate.Model
			item.StreamType = candidate.StreamType
			item.Status = candidate.Status
			normalizedCameras = append(normalizedCameras, item)
		}
		current.Cameras = normalizedCameras
		out = append(out, current)
	}
	return out, nil
}

func toDvrImportJobMessageRecord(resourceID uint64, record DvrJSONImportRecordParams) interfaces.DvrImportJobMessageRecord {
	out := interfaces.DvrImportJobMessageRecord{
		ResourceID:  resourceID,
		ExternalRef: record.ExternalRef,
		Dvr: interfaces.DvrRuntime{
			IPAddress:    record.Dvr.IPAddress,
			Port:         record.Dvr.Port,
			Username:     record.Dvr.Username,
			Password:     record.Password,
			Manufacturer: record.Dvr.Manufacturer,
			Model:        record.Dvr.Model,
		},
		Name:        record.Dvr.Name,
		Description: record.Dvr.Description,
		Status:      string(record.Dvr.Status),
		MaxChannels: record.Dvr.MaxChannels,
		Cameras:     make([]interfaces.DvrImportJobMessageCamera, 0, len(record.Cameras)),
	}
	for _, camera := range record.Cameras {
		out.Cameras = append(out.Cameras, interfaces.DvrImportJobMessageCamera{
			Channel:                 camera.Channel,
			Name:                    camera.Name,
			Description:             camera.Description,
			Model:                   camera.Model,
			StreamType:              string(camera.StreamType),
			Status:                  string(camera.Status),
			RecordingEnabled:        camera.RecordingEnabled,
			StreamingEnabled:        camera.StreamingEnabled,
			ContinuousStreamEnabled: camera.ContinuousStreamEnabled,
		})
	}
	return out
}

func (u Usecase) findDvrForRunningImport(ctx context.Context, rctx requestcontext.RequestContext, record interfaces.DvrImportJobMessageRecord) (dvrentity.Dvr, bool, error) {
	items, _, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{
		Page:    1,
		PerPage: 20,
		Query:   strings.TrimSpace(record.Dvr.IPAddress),
	}, dvrentity.DvrStatusUnspecified, "")
	if err != nil {
		return dvrentity.Dvr{}, false, err
	}
	for _, item := range items {
		if item.IPAddress == strings.TrimSpace(record.Dvr.IPAddress) && item.Port == record.Dvr.Port {
			return item, true, nil
		}
	}
	return dvrentity.Dvr{}, false, nil
}

func aggregateDvrImportResult(aggregate *dvrImportJobAggregate, result dvrImportJobItemResult) {
	if aggregate == nil {
		return
	}
	switch result.DvrStatus {
	case dvrImportRecordStatusCompleted:
		aggregate.Finalized++
		aggregate.Completed++
	case dvrImportRecordStatusPartial:
		aggregate.Finalized++
		aggregate.Partial++
	case dvrImportRecordStatusFailed:
		aggregate.Failed++
	}
	aggregate.CamerasNotRegistered += uint32(len(result.Validation.CamerasNotRegistered))
}

func formatDvrImportJobSummary(summary dvrImportJobAggregate) string {
	return fmt.Sprintf(
		"%d DVR(s) finalizado(s), %d DVR(s) falharam e %d câmera(s) não cadastrada(s).",
		summary.Finalized,
		summary.Failed,
		summary.CamerasNotRegistered,
	)
}

func (u Usecase) emitDvrImportAlert(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, summary dvrImportJobAggregate) {
	if jobID == 0 {
		return
	}
	resourceType := "bulk_operation_job"
	resourceID := jobID
	input := alertrepo.UpsertInput{
		AlertType:    "DVR_IMPORT_FINISHED",
		Severity:     alertentity.SeverityLow,
		Title:        "Importação de DVRs finalizada",
		Message:      formatDvrImportJobSummary(summary),
		Source:       alertSourceService,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	}
	if summary.Partial > 0 {
		input.AlertType = "DVR_IMPORT_PARTIAL"
		input.Severity = alertentity.SeverityMedium
		input.Title = "Importação de DVRs finalizada com pendências"
	}
	if summary.Failed > 0 {
		input.AlertType = "DVR_IMPORT_FAILED"
		input.Severity = alertentity.SeverityHigh
		input.Title = "Importação de DVRs falhou"
	}
	u.emitAlert(ctx, rctx, input)
}

func parseDvrImportJobItemResult(value string) dvrImportJobItemResult {
	if strings.TrimSpace(value) == "" {
		return dvrImportJobItemResult{}
	}
	var out dvrImportJobItemResult
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return dvrImportJobItemResult{DvrMessage: value}
	}
	return out
}

func mustMarshalDvrImportJobItemResult(value dvrImportJobItemResult) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return `{"dvr_status":"failed","dvr_message":"falha ao serializar resultado da importação"}`
	}
	return string(payload)
}

func uint32Ptr(value uint32) *uint32 {
	return &value
}

func timePtrValue(value time.Time) *time.Time {
	return &value
}

const timeRFC3339 = "2006-01-02T15:04:05Z07:00"
