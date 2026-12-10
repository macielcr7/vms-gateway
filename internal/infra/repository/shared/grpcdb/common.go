package grpcdb

import (
	"fmt"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ToCommonRequestContext(rctx requestcontext.RequestContext) *commonpb.RequestContext {
	return &commonpb.RequestContext{
		CorrelationId:  rctx.CorrelationID,
		RequestId:      rctx.RequestID,
		IdempotencyKey: rctx.IdempotencyKey,
		SourceService:  rctx.SourceService,
		UserId:         rctx.UserID,
		RoleId:         rctx.RoleID,
		CondominiumId:  rctx.CondominiumID,
	}
}

func ToPortsDvrStatus(s commonpb.DvrStatus) dvr.DvrStatus {
	switch s {
	case commonpb.DvrStatus_DVR_STATUS_ACTIVE:
		return dvr.DvrStatusActive
	case commonpb.DvrStatus_DVR_STATUS_INACTIVE:
		return dvr.DvrStatusInactive
	case commonpb.DvrStatus_DVR_STATUS_ERROR:
		return dvr.DvrStatusError
	case commonpb.DvrStatus_DVR_STATUS_OFFLINE:
		return dvr.DvrStatusOffline
	default:
		return dvr.DvrStatusUnspecified
	}
}

func ToCommonDvrStatus(s dvr.DvrStatus) commonpb.DvrStatus {
	switch s {
	case dvr.DvrStatusActive:
		return commonpb.DvrStatus_DVR_STATUS_ACTIVE
	case dvr.DvrStatusInactive:
		return commonpb.DvrStatus_DVR_STATUS_INACTIVE
	case dvr.DvrStatusError:
		return commonpb.DvrStatus_DVR_STATUS_ERROR
	case dvr.DvrStatusOffline:
		return commonpb.DvrStatus_DVR_STATUS_OFFLINE
	default:
		return commonpb.DvrStatus_DVR_STATUS_UNSPECIFIED
	}
}

func ToPortsCameraStatus(s commonpb.CameraStatus) camera.CameraStatus {
	switch s {
	case commonpb.CameraStatus_CAMERA_STATUS_ACTIVE:
		return camera.CameraStatusActive
	case commonpb.CameraStatus_CAMERA_STATUS_INACTIVE:
		return camera.CameraStatusInactive
	case commonpb.CameraStatus_CAMERA_STATUS_ERROR:
		return camera.CameraStatusError
	case commonpb.CameraStatus_CAMERA_STATUS_OFFLINE:
		return camera.CameraStatusOffline
	default:
		return camera.CameraStatusUnspecified
	}
}

func ToCommonCameraStatus(s camera.CameraStatus) commonpb.CameraStatus {
	switch s {
	case camera.CameraStatusActive:
		return commonpb.CameraStatus_CAMERA_STATUS_ACTIVE
	case camera.CameraStatusInactive:
		return commonpb.CameraStatus_CAMERA_STATUS_INACTIVE
	case camera.CameraStatusError:
		return commonpb.CameraStatus_CAMERA_STATUS_ERROR
	case camera.CameraStatusOffline:
		return commonpb.CameraStatus_CAMERA_STATUS_OFFLINE
	default:
		return commonpb.CameraStatus_CAMERA_STATUS_UNSPECIFIED
	}
}

func ToPortsStreamType(s commonpb.StreamType) camera.StreamType {
	switch s {
	case commonpb.StreamType_STREAM_TYPE_MAIN:
		return camera.StreamTypeMain
	case commonpb.StreamType_STREAM_TYPE_SUB:
		return camera.StreamTypeSub
	default:
		return camera.StreamTypeUnspecified
	}
}

func ToCommonStreamType(s camera.StreamType) commonpb.StreamType {
	switch s {
	case camera.StreamTypeMain:
		return commonpb.StreamType_STREAM_TYPE_MAIN
	case camera.StreamTypeSub:
		return commonpb.StreamType_STREAM_TYPE_SUB
	default:
		return commonpb.StreamType_STREAM_TYPE_UNSPECIFIED
	}
}

func TsToTime(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime().UTC()
}

func TimeToTsOptional(value *time.Time) *timestamppb.Timestamp {
	if value == nil || value.IsZero() {
		return nil
	}
	return timestamppb.New(value.UTC())
}

func ToPortsEntityStatus(s iampb.EntityStatus) status.EntityStatus {
	switch s {
	case iampb.EntityStatus_ENTITY_STATUS_ACTIVE:
		return status.EntityStatusActive
	case iampb.EntityStatus_ENTITY_STATUS_INACTIVE:
		return status.EntityStatusInactive
	default:
		return status.EntityStatusUnspecified
	}
}

func ToIamEntityStatus(s status.EntityStatus) iampb.EntityStatus {
	switch s {
	case status.EntityStatusActive:
		return iampb.EntityStatus_ENTITY_STATUS_ACTIVE
	case status.EntityStatusInactive:
		return iampb.EntityStatus_ENTITY_STATUS_INACTIVE
	default:
		return iampb.EntityStatus_ENTITY_STATUS_UNSPECIFIED
	}
}

func RequiredString(fieldName, v string) error {
	if v == "" {
		return fmt.Errorf("%s is required", fieldName)
	}
	return nil
}
