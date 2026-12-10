package camera

import (
	"strings"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPICamera(c camera.Camera) openapi.Camera {
	out := openapi.Camera{
		Id:     int64(c.ID),
		DvrId:  int64(c.DvrID),
		Name:   c.Name,
		Status: openapi.CameraStatus(c.Status),
	}

	ch := int(c.Channel)
	out.Channel = &ch
	out.Description = shared.StringPtrIfNonEmpty(c.Description)
	out.Model = shared.StringPtrIfNonEmpty(c.Model)

	if st := strings.TrimSpace(string(c.StreamType)); st != "" && c.StreamType != camera.StreamTypeUnspecified {
		v := openapi.CameraStreamType(st)
		out.StreamType = &v
	}

	out.RecordingEnabled = shared.BoolPtrIfTrue(c.RecordingEnabled)
	out.StreamingEnabled = shared.BoolPtrIfTrue(c.StreamingEnabled)
	out.ContinuousStreamEnabled = shared.BoolPtrIfTrue(c.ContinuousStreamEnabled)

	out.CreatedAt = shared.TimePtrIfNonZero(c.CreatedAt)
	out.UpdatedAt = shared.TimePtrIfNonZero(c.UpdatedAt)
	return out
}
