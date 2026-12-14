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

const (
	bulkOperationKindDvrSyncPreviewBatch = "dvr_sync_preview_batch"
	bulkOperationResourceKindDvr         = "dvr"
)

type DvrSyncPreviewBatchJobParams struct {
	DvrIDs []uint64
}

type DvrSyncPreviewBatchJobItem struct {
	DvrID             uint64
	Status            string
	Message           string
	Preview           *DvrSyncPreviewOutput
	HasSuggestedPatch bool
}

type DvrSyncPreviewBatchJobResult struct {
	Job   bulkjobentity.Job
	Items []DvrSyncPreviewBatchJobItem
}

type dvrSyncPreviewBatchJobPayload struct {
	DvrIDs []uint64 `json:"dvr_ids"`
}

func (u Usecase) RunDvrSyncPreviewBatchJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	params DvrSyncPreviewBatchJobParams,
) (DvrSyncPreviewBatchJobResult, error) {
	if u.BulkOperationJobs == nil || u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
		return DvrSyncPreviewBatchJobResult{}, interfaces.ErrUnavailable
	}
	if len(params.DvrIDs) == 0 {
		return DvrSyncPreviewBatchJobResult{}, interfaces.ErrInvalidArgument
	}

	dvrIDs, err := normalizeDvrSyncPreviewBatchJobIDs(params.DvrIDs)
	if err != nil {
		return DvrSyncPreviewBatchJobResult{}, err
	}

	scopeID := rctx.UserID
	if scopeID == 0 {
		scopeID = 1
	}

	requestPayload, err := json.Marshal(dvrSyncPreviewBatchJobPayload{DvrIDs: dvrIDs})
	if err != nil {
		return DvrSyncPreviewBatchJobResult{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, len(dvrIDs))
	for _, dvrID := range dvrIDs {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindDvr,
			ResourceID:   dvrID,
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  bulkOperationKindDvrSyncPreviewBatch,
		ScopeKind:      bulkOperationScopeKindUser,
		ScopeID:        scopeID,
		RequestPayload: string(requestPayload),
		Items:          items,
	})
	if err != nil {
		return DvrSyncPreviewBatchJobResult{}, err
	}

	now := u.now()
	totalItems := uint32(len(dvrIDs))
	job, err = u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:     stringPtr("running"),
		StartedAt:  &now,
		TotalItems: &totalItems,
	})
	if err != nil {
		return DvrSyncPreviewBatchJobResult{}, err
	}
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"dvr_ids": append([]uint64(nil), dvrIDs...),
	})

	result := DvrSyncPreviewBatchJobResult{
		Job:   job,
		Items: make([]DvrSyncPreviewBatchJobItem, 0, len(dvrIDs)),
	}

	var succeeded, failed uint32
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
				return DvrSyncPreviewBatchJobResult{}, err
			}
			result.Items = append(result.Items, DvrSyncPreviewBatchJobItem{
				DvrID:             dvrID,
				Status:            "error",
				Message:           message,
				HasSuggestedPatch: false,
			})
			continue
		}

		succeeded++
		message := toDvrSyncPreviewBatchJobItemMessage(preview)
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindDvr, dvrID, bulkjobrepo.UpdateItemParams{
			Status:        "completed",
			ResultMessage: message,
			ProcessedAt:   &processedAt,
		}); err != nil {
			return DvrSyncPreviewBatchJobResult{}, err
		}
		result.Items = append(result.Items, DvrSyncPreviewBatchJobItem{
			DvrID:             dvrID,
			Status:            "ready",
			Message:           message,
			Preview:           &preview,
			HasSuggestedPatch: dvrSyncPreviewHasSuggestedPatch(preview),
		})
	}

	job, err = u.completeBulkOperationJob(
		ctx,
		rctx,
		job.ID,
		uint32(len(dvrIDs)),
		succeeded,
		failed,
		fmt.Sprintf("%d DVR(s) com prévia pronta e %d falha(s).", succeeded, failed),
		true,
	)
	if err != nil {
		return DvrSyncPreviewBatchJobResult{}, err
	}
	result.Job = job
	return result, nil
}

func normalizeDvrSyncPreviewBatchJobIDs(ids []uint64) ([]uint64, error) {
	out := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, interfaces.ErrInvalidArgument
		}
		if _, ok := seen[id]; ok {
			return nil, interfaces.ErrInvalidArgument
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func dvrSyncPreviewHasSuggestedPatch(preview DvrSyncPreviewOutput) bool {
	return preview.Dvr.SuggestedPatch.Model != nil ||
		preview.Dvr.SuggestedPatch.FirmwareVersion != nil ||
		preview.Dvr.SuggestedPatch.SerialNumber != nil ||
		preview.Dvr.SuggestedPatch.MaxChannels != nil
}

func toDvrSyncPreviewBatchJobItemMessage(preview DvrSyncPreviewOutput) string {
	patch := "não"
	if dvrSyncPreviewHasSuggestedPatch(preview) {
		patch = "sim"
	}
	return fmt.Sprintf(
		"Criar %d, atualizar %d, ignorados %d, patch DVR %s.",
		preview.Summary.ToCreate,
		preview.Summary.ToUpdate,
		preview.Summary.Unchanged,
		patch,
	)
}
