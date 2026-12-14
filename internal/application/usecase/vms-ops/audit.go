package vmsops

import (
	"context"
	"encoding/json"
	"sort"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
)

const (
	auditActionBulkOperationJobCreated  = "vms.bulk_operation_job.created"
	auditActionRecordingPolicyUpdated   = "vms.recording_policy.updated"
	auditActionRecordingRecoveryUpdated = "vms.recording_recovery.updated"
	auditActionRecordingProfileCreated  = "vms.recording_profile.created"
	auditActionRecordingProfileUpdated  = "vms.recording_profile.updated"
	auditActionRecordingProfileDeleted  = "vms.recording_profile.deleted"
	auditActionRecordingProfileApplied  = "vms.recording_profile.applied_camera"
)

func (u Usecase) recordVMSAudit(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) {
	if u.ActivityLogs == nil {
		return
	}
	_, _ = u.ActivityLogs.Create(ctx, rctx, input)
}

func (u Usecase) recordBulkOperationJobCreatedAudit(ctx context.Context, rctx requestcontext.RequestContext, job bulkjobentity.Job, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	details["job_id"] = job.ID
	details["operation_kind"] = job.OperationKind
	details["scope_kind"] = job.ScopeKind
	details["scope_id"] = job.ScopeID
	details["total_items"] = job.TotalItems

	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionBulkOperationJobCreated,
		ResourceType: "bulk_operation_job",
		ResourceID:   job.ID,
		DetailsJSON:  mustMarshalVMSAuditDetails(details),
		IPAddress:    rctx.IP,
		UserAgent:    rctx.UserAgent,
	})
}

func mustMarshalVMSAuditDetails(details map[string]any) string {
	raw, err := json.Marshal(details)
	if err != nil {
		return ""
	}
	return string(raw)
}

func sortedMapKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
