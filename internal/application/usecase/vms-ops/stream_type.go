package vmsops

import cameratype "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"

func toEngineStreamType(streamType cameratype.StreamType) uint32 {
	switch streamType {
	case cameratype.StreamTypeSub:
		return 2
	case cameratype.StreamTypeMain:
		fallthrough
	default:
		return 1
	}
}
