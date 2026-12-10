package authactivity

import (
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIAuthActivityLog(item activitylogrepo.ActivityLog) openapi.AuthActivityLog {
	out := openapi.AuthActivityLog{
		Id:           int64(item.ID),
		Action:       item.Action,
		ResourceType: item.ResourceType,
		CreatedAt:    item.CreatedAt,
	}
	if item.UserID != 0 {
		v := int64(item.UserID)
		out.UserId = &v
	}
	if item.ResourceID != 0 {
		v := int64(item.ResourceID)
		out.ResourceId = &v
	}
	if item.DetailsJSON != "" {
		v := item.DetailsJSON
		out.DetailsJson = &v
	}
	if item.IPAddress != "" {
		v := item.IPAddress
		out.IpAddress = &v
	}
	if item.UserAgent != "" {
		v := item.UserAgent
		out.UserAgent = &v
	}
	if item.SessionID != "" {
		v := item.SessionID
		out.SessionId = &v
	}
	return out
}
