package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingpolicyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

var _ recordingpolicyrepo.Repository = (*Repository)(nil)

func (r *Repository) ListRecordingPolicies(ctx context.Context, rctx requestcontext.RequestContext) ([]recordingprofile.Profile, error) {
	resp, err := r.client.Media.ListRecordingPolicies(ctx, &mediapb.ListRecordingPoliciesRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	items := make([]recordingprofile.Profile, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapRecordingPolicy(item)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, mapped)
	}
	return items, nil
}

func (r *Repository) ReplaceRecordingPolicies(ctx context.Context, rctx requestcontext.RequestContext, items []recordingprofile.Profile) error {
	payload := make([]*mediapb.RecordingPolicy, 0, len(items))
	for _, item := range items {
		createdAt := item.CreatedAt
		updatedAt := item.UpdatedAt
		payload = append(payload, &mediapb.RecordingPolicy{
			Id:              item.ID,
			Name:            item.Name,
			Description:     item.Description,
			Enabled:         item.Enabled,
			Status:          item.Status,
			RetentionDays:   item.RetentionDays,
			StartTime:       item.StartTime,
			EndTime:         item.EndTime,
			DaysOfWeek:      append([]uint32(nil), item.DaysOfWeek...),
			CreatedByUserId: item.CreatedBy,
			UpdatedByUserId: item.UpdatedBy,
			CreatedAt:       grpcdbshared.TimeToTsOptional(&createdAt),
			UpdatedAt:       grpcdbshared.TimeToTsOptional(&updatedAt),
		})
	}

	_, err := r.client.Media.ReplaceRecordingPolicies(ctx, &mediapb.ReplaceRecordingPoliciesRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Items:   payload,
	})
	if err != nil {
		return grpcdbshared.MapGRPCError(err)
	}
	return nil
}

func mapRecordingPolicy(item *mediapb.RecordingPolicy) (recordingprofile.Profile, error) {
	if item == nil {
		return recordingprofile.Profile{}, fmt.Errorf("missing recording policy in response")
	}
	return recordingprofile.Profile{
		ID:            item.GetId(),
		Name:          item.GetName(),
		Description:   item.GetDescription(),
		Enabled:       item.GetEnabled(),
		Status:        item.GetStatus(),
		RetentionDays: item.GetRetentionDays(),
		StartTime:     item.GetStartTime(),
		EndTime:       item.GetEndTime(),
		DaysOfWeek:    append([]uint32(nil), item.GetDaysOfWeek()...),
		CreatedBy:     item.GetCreatedByUserId(),
		UpdatedBy:     item.GetUpdatedByUserId(),
		CreatedAt:     grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:     grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}, nil
}
