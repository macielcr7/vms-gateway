package recording_recovery

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type Scope string

const (
	ScopeGlobal      Scope = "global"
	ScopeCondominium Scope = "condominium"
	ScopeDVR         Scope = "dvr"
	ScopeCamera      Scope = "camera"
)

type Mode string

const (
	ModeInherit  Mode = "inherit"
	ModeEnabled  Mode = "enabled"
	ModeDisabled Mode = "disabled"
)

type EffectiveSource string

const (
	EffectiveSourceScheduler   EffectiveSource = "scheduler"
	EffectiveSourceCondominium EffectiveSource = "condominium"
	EffectiveSourceDVR         EffectiveSource = "dvr"
	EffectiveSourceCamera      EffectiveSource = "camera"
)

type Report struct {
	Scope                                       Scope
	TargetID                                    uint64
	TargetName                                  string
	CondominiumID                               uint64
	DVRID                                       uint64
	Mode                                        Mode
	MaxSeconds                                  uint32
	Revision                                    uint64
	EffectiveMode                               Mode
	EffectiveSource                             EffectiveSource
	EffectiveMaxSeconds                         uint32
	RuntimeKnown                                bool
	SchedulerLimit                              uint32
	SchedulerMaxSeconds                         uint32
	Restricted                                  bool
	Allowed                                     bool
	ConversionEnabled                           bool
	Queued                                      uint32
	Running                                     uint32
	Attempts24h                                 uint32
	Recovered24h                                uint32
	Failed24h                                   uint32
	AvgSeconds24h                               uint32
	Available                                   uint32
	CapacityVisible                             bool
	StorageState, LastConclusiveState           string
	StorageObservedAt, LastConclusiveObservedAt *time.Time
	RecoveryBlocked, DVRBusy                    *bool
}

type UpdateParams struct {
	Scope         Scope
	TargetID      uint64
	CondominiumID uint64
	DVRID         uint64
	Mode          Mode
	MaxSeconds    uint32
	Revision      uint64
}

type Repository interface {
	GetRecordingRecovery(context.Context, requestcontext.RequestContext, Scope, uint64) (Report, error)
	SetRecordingRecovery(context.Context, requestcontext.RequestContext, UpdateParams) (Report, error)
}
