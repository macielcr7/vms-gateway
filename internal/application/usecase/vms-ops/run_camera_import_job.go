package vmsops

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

const bulkOperationKindCameraImport = "catalog_camera_csv_import"

type CameraImportJobRowParams struct {
	RowNumber uint64
	Camera    cameraentity.Camera
}

type CameraImportJobParams struct {
	SourceName string
	Rows       []CameraImportJobRowParams
}

type cameraImportJobPayload struct {
	SourceName string `json:"source_name,omitempty"`
	TotalRows  uint32 `json:"total_rows"`
}

func (u Usecase) RunCameraImportJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	params CameraImportJobParams,
) (bulkjobentity.Job, error) {
	if u.Cameras == nil || u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if len(params.Rows) == 0 {
		return bulkjobentity.Job{}, interfaces.ErrInvalidArgument
	}

	rows, err := normalizeCameraImportRows(params.Rows)
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	scopeID := rctx.UserID
	if scopeID == 0 {
		scopeID = 1
	}

	requestPayload, err := json.Marshal(cameraImportJobPayload{
		SourceName: params.SourceName,
		TotalRows:  uint32(len(rows)),
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, len(rows))
	for _, row := range rows {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindRow,
			ResourceID:   row.RowNumber,
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  bulkOperationKindCameraImport,
		ScopeKind:      bulkOperationScopeKindUser,
		ScopeID:        scopeID,
		RequestPayload: string(requestPayload),
		Items:          items,
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	now := u.now()
	totalItems := uint32(len(rows))
	if _, err := u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:     stringPtr("running"),
		StartedAt:  &now,
		TotalItems: &totalItems,
	}); err != nil {
		return bulkjobentity.Job{}, err
	}
	job.TotalItems = totalItems
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"source_name": params.SourceName,
		"total_rows":  len(rows),
	})

	var succeeded, failed uint32
	processedAt := u.now()
	for _, row := range rows {
		created, createErr := u.Cameras.CreateCamera(ctx, rctx, row.Camera)
		if createErr != nil {
			failed++
			if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindRow, row.RowNumber, bulkjobrepo.UpdateItemParams{
				Status:        "failed",
				ResultMessage: createErr.Error(),
				ProcessedAt:   &processedAt,
			}); err != nil {
				return bulkjobentity.Job{}, err
			}
			continue
		}

		succeeded++
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindRow, row.RowNumber, bulkjobrepo.UpdateItemParams{
			Status:        "completed",
			ResultMessage: fmt.Sprintf("Câmera #%d criada com sucesso.", created.ID),
			ProcessedAt:   &processedAt,
		}); err != nil {
			return bulkjobentity.Job{}, err
		}
	}

	summary := fmt.Sprintf("%d câmera(s) criada(s) e %d falha(s).", succeeded, failed)
	return u.completeBulkOperationJob(ctx, rctx, job.ID, uint32(len(rows)), succeeded, failed, summary, true)
}

func normalizeCameraImportRows(rows []CameraImportJobRowParams) ([]CameraImportJobRowParams, error) {
	out := make([]CameraImportJobRowParams, 0, len(rows))
	seen := make(map[uint64]struct{}, len(rows))
	for _, row := range rows {
		if row.RowNumber == 0 {
			return nil, interfaces.ErrInvalidArgument
		}
		if _, ok := seen[row.RowNumber]; ok {
			return nil, interfaces.ErrInvalidArgument
		}
		seen[row.RowNumber] = struct{}{}
		current := row
		if err := current.Camera.Validate(); err != nil {
			return nil, interfaces.ErrInvalidArgument
		}
		out = append(out, current)
	}
	return out, nil
}
