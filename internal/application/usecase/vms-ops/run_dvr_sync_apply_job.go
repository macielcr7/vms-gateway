package vmsops

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

const bulkOperationKindDvrSyncApplyBatch = "dvr_sync_apply_batch"

type DvrSyncApplyBatchJobParams struct {
	DvrIDs []uint64
}

type DvrSyncApplyBatchJobItem struct {
	DvrID   uint64
	Status  string
	Message string
	Result  *DvrSyncApplyOutput
}

type DvrSyncApplyBatchJobResult struct {
	Job   bulkjobentity.Job
	Items []DvrSyncApplyBatchJobItem
}

type dvrSyncApplyBatchJobPayload struct {
	DvrIDs []uint64 `json:"dvr_ids"`
}

func (u Usecase) RunDvrSyncApplyBatchJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	params DvrSyncApplyBatchJobParams,
) (DvrSyncApplyBatchJobResult, error) {
	if u.BulkOperationJobs == nil || u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
		return DvrSyncApplyBatchJobResult{}, interfaces.ErrUnavailable
	}
	if len(params.DvrIDs) == 0 {
		return DvrSyncApplyBatchJobResult{}, interfaces.ErrInvalidArgument
	}

	dvrIDs, err := normalizeDvrSyncPreviewBatchJobIDs(params.DvrIDs)
	if err != nil {
		return DvrSyncApplyBatchJobResult{}, err
	}

	scopeID := rctx.UserID
	if scopeID == 0 {
		scopeID = 1
	}

	requestPayload, err := json.Marshal(dvrSyncApplyBatchJobPayload{DvrIDs: dvrIDs})
	if err != nil {
		return DvrSyncApplyBatchJobResult{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, len(dvrIDs))
	for _, dvrID := range dvrIDs {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindDvr,
			ResourceID:   dvrID,
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  bulkOperationKindDvrSyncApplyBatch,
		ScopeKind:      bulkOperationScopeKindUser,
		ScopeID:        scopeID,
		RequestPayload: string(requestPayload),
		Items:          items,
	})
	if err != nil {
		return DvrSyncApplyBatchJobResult{}, err
	}

	now := u.now()
	totalItems := uint32(len(dvrIDs))
	job, err = u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:     stringPtr("running"),
		StartedAt:  &now,
		TotalItems: &totalItems,
	})
	if err != nil {
		return DvrSyncApplyBatchJobResult{}, err
	}
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"dvr_ids": append([]uint64(nil), dvrIDs...),
	})

	result := DvrSyncApplyBatchJobResult{
		Job:   job,
		Items: make([]DvrSyncApplyBatchJobItem, 0, len(dvrIDs)),
	}

	var applied, skipped, failed uint32
	for _, dvrID := range dvrIDs {
		processedAt := u.now()

		preview, previewErr := u.PreviewDvrSync(ctx, rctx, dvrID)
		if previewErr != nil {
			failed++
			message := previewErr.Error()
			if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvr, dvrID, bulkjobrepo.UpdateItemParams{
				Status:        "failed",
				ResultMessage: message,
				ProcessedAt:   &processedAt,
			}); err != nil {
				return DvrSyncApplyBatchJobResult{}, err
			}
			result.Items = append(result.Items, DvrSyncApplyBatchJobItem{
				DvrID:   dvrID,
				Status:  "error",
				Message: message,
			})
			continue
		}

		if !dvrSyncPreviewHasPendingChanges(preview) {
			skipped++
			message := "Nenhuma pendência encontrada para aplicar."
			if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvr, dvrID, bulkjobrepo.UpdateItemParams{
				Status:        "skipped",
				ResultMessage: message,
				ProcessedAt:   &processedAt,
			}); err != nil {
				return DvrSyncApplyBatchJobResult{}, err
			}
			result.Items = append(result.Items, DvrSyncApplyBatchJobItem{
				DvrID:   dvrID,
				Status:  "skipped",
				Message: message,
			})
			continue
		}

		applyOut, applyErr := u.ApplyDvrSync(ctx, rctx, buildDefaultDvrSyncApplyInput(dvrID, preview))
		if applyErr != nil {
			failed++
			message := applyErr.Error()
			if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvr, dvrID, bulkjobrepo.UpdateItemParams{
				Status:        "failed",
				ResultMessage: message,
				ProcessedAt:   &processedAt,
			}); err != nil {
				return DvrSyncApplyBatchJobResult{}, err
			}
			result.Items = append(result.Items, DvrSyncApplyBatchJobItem{
				DvrID:   dvrID,
				Status:  "error",
				Message: message,
			})
			continue
		}

		applied++
		message := toDvrSyncApplyBatchJobItemMessage(applyOut)
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvr, dvrID, bulkjobrepo.UpdateItemParams{
			Status:        "completed",
			ResultMessage: message,
			ProcessedAt:   &processedAt,
		}); err != nil {
			return DvrSyncApplyBatchJobResult{}, err
		}
		result.Items = append(result.Items, DvrSyncApplyBatchJobItem{
			DvrID:   dvrID,
			Status:  "applied",
			Message: message,
			Result:  &applyOut,
		})
	}

	job, err = u.completeBulkOperationJob(
		ctx,
		rctx,
		job.ID,
		uint32(len(dvrIDs)),
		applied,
		failed,
		fmt.Sprintf("%d DVR(s) aplicado(s), %d sem pendência e %d falha(s).", applied, skipped, failed),
		true,
	)
	if err != nil {
		return DvrSyncApplyBatchJobResult{}, err
	}
	result.Job = job
	return result, nil
}

func buildDefaultDvrSyncApplyInput(dvrID uint64, preview DvrSyncPreviewOutput) DvrSyncApplyInput {
	cameras := make([]DvrSyncApplyCameraInput, 0, len(preview.Cameras))
	for _, item := range preview.Cameras {
		cameras = append(cameras, DvrSyncApplyCameraInput{
			Channel:     item.Channel,
			Selected:    item.DefaultSelected,
			Name:        item.SuggestedName,
			Description: item.SuggestedDescription,
			StreamType:  item.SuggestedStreamType,
		})
	}
	return DvrSyncApplyInput{
		DvrID:             dvrID,
		UpdateDvrMetadata: dvrSyncPreviewHasSuggestedPatch(preview),
		DvrPatch:          preview.Dvr.SuggestedPatch,
		Cameras:           cameras,
	}
}

func dvrSyncPreviewHasPendingChanges(preview DvrSyncPreviewOutput) bool {
	return preview.Summary.ToCreate > 0 || preview.Summary.ToUpdate > 0 || dvrSyncPreviewHasSuggestedPatch(preview)
}

func toDvrSyncApplyBatchJobItemMessage(out DvrSyncApplyOutput) string {
	return fmt.Sprintf(
		"Aplicado em lote: %d câmera(s) criada(s), %d atualizada(s), %d ignorada(s).",
		out.Created,
		out.Updated,
		out.Skipped,
	)
}
