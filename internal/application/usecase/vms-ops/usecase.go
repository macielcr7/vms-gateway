package vmsops

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	configrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/config"
	bulkoperationjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
	livewalllayoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_wall_layout"
	periodrecordingrequestrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/period_recording_request"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	recordingpolicyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy"
	recordingpolicybindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type ConversionUpdatePatch struct {
	ConversionStatus             string
	ExpectedConversionStatus     *string
	ExpectedConversionGeneration *uint64
}

type RecordingConversionRepository interface {
	UpdateRecordingConversion(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, patch ConversionUpdatePatch) (bool, error)
}

type ReplayConversionRepository interface {
	UpdateReplaySessionConversion(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, patch ConversionUpdatePatch) (bool, error)
}

type Usecase struct {
	AutomaticDVRIDs               map[uint64]bool
	Dvrs                          dvrrepo.Repository
	Cameras                       camerarepo.Repository
	Alerts                        alertrepo.Repository
	Configs                       configrepo.Repository
	CameraGroups                  cameragrouprepo.Repository
	BulkOperationJobs             bulkoperationjobrepo.Repository
	EvidenceArtifacts             evidenceartifactrepo.Repository
	ActivityLogs                  activitylogrepo.Repository
	LiveWallLayouts               livewalllayoutrepo.Repository
	LiveStreamSessions            livestreamsessionrepo.Repository
	PeriodRecordingRequests       periodrecordingrequestrepo.Repository
	RecordingPolicies             recordingpolicyrepo.Repository
	RecordingPolicyBindings       recordingpolicybindingrepo.Repository
	RecordingSchedules            recordingschedulerepo.Repository
	RecordingRecovery             recordingrecoveryrepo.Repository
	Recordings                    recordingrepo.Repository
	RecordingConversions          RecordingConversionRepository
	ReplaySessions                replaysessionrepo.Repository
	ReplayConversions             ReplayConversionRepository
	Engine                        interfaces.EnginePort
	ManualConversionPublisher     interfaces.ManualConversionPublisher
	DvrImportJobPublisher         interfaces.DvrImportJobPublisher
	ReplayMaxRangeProvider        interfaces.ReplayMaxRangeProvider
	LiveStreamObserver            interfaces.LiveStreamObserver
	BatchAdmission                *BatchAdmission
	BatchWorkers                  int
	StatusWriteTimeout            time.Duration
	PauseLiveStreamReconciliation bool

	PerCameraTimeout                        time.Duration
	GlobalTimeout                           time.Duration
	LiveStartTimeout                        time.Duration
	LiveStreamSessionTTLSeconds             uint32
	RecordingFailoverAutoContinueEnabled    bool
	RecordingFailoverAutoContinueMinSeconds uint32
	Now                                     func() time.Time
}
