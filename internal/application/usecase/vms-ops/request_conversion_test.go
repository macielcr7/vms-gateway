package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type recordingRepoStub struct {
	item          recordingentity.Recording
	getErr        error
	updated       bool
	updatePatch   ConversionUpdatePatch
	updateCalls   int
	refreshedItem recordingentity.Recording
}

func (s *recordingRepoStub) ListRecordings(context.Context, requestcontext.RequestContext, pagination.Pagination, recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	panic("unexpected call")
}
func (s *recordingRepoStub) CreateRecording(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, recordingentity.RecordingType, time.Time, time.Time, uint32, string) (recordingentity.Recording, error) {
	panic("unexpected call")
}
func (s *recordingRepoStub) GetRecording(_ context.Context, _ requestcontext.RequestContext, _ uint64) (recordingentity.Recording, error) {
	if s.getErr != nil {
		return recordingentity.Recording{}, s.getErr
	}
	if s.updateCalls == 0 {
		return s.item, nil
	}
	if s.refreshedItem.ID != 0 {
		return s.refreshedItem, nil
	}
	item := s.item
	item.ConversionStatus = "queued"
	return item, nil
}
func (s *recordingRepoStub) UpdateRecordingStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string, *uint64) error {
	panic("unexpected call")
}
func (s *recordingRepoStub) SetReplacementRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("unexpected call")
}
func (s *recordingRepoStub) SetRootRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("unexpected call")
}
func (s *recordingRepoStub) UpdateRecordingConversion(_ context.Context, _ requestcontext.RequestContext, _ uint64, patch ConversionUpdatePatch) (bool, error) {
	s.updateCalls++
	s.updatePatch = patch
	return s.updated, nil
}

type replayRepoStub struct {
	item          replaysessionentity.ReplaySession
	getErr        error
	updated       bool
	updatePatch   ConversionUpdatePatch
	updateCalls   int
	refreshedItem replaysessionentity.ReplaySession
}

func (s *replayRepoStub) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	panic("unexpected call")
}
func (s *replayRepoStub) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	panic("unexpected call")
}
func (s *replayRepoStub) GetReplaySession(_ context.Context, _ requestcontext.RequestContext, _ uint64) (replaysessionentity.ReplaySession, error) {
	if s.getErr != nil {
		return replaysessionentity.ReplaySession{}, s.getErr
	}
	if s.updateCalls == 0 {
		return s.item, nil
	}
	if s.refreshedItem.ID != 0 {
		return s.refreshedItem, nil
	}
	item := s.item
	item.ConversionStatus = "queued"
	return item, nil
}
func (s *replayRepoStub) UpdateReplaySessionStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string) error {
	panic("unexpected call")
}
func (s *replayRepoStub) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("unexpected call")
}
func (s *replayRepoStub) UpdateReplaySessionConversion(_ context.Context, _ requestcontext.RequestContext, _ uint64, patch ConversionUpdatePatch) (bool, error) {
	s.updateCalls++
	s.updatePatch = patch
	return s.updated, nil
}

type publisherStub struct {
	recordingCalls  int
	replayCalls     int
	err             error
	sourceFrameRate string
}

func (s *publisherStub) PublishRecording(_ context.Context, _ uint64, _, sourceFrameRate string) error {
	s.recordingCalls++
	s.sourceFrameRate = sourceFrameRate
	return s.err
}

func (s *publisherStub) PublishReplay(_ context.Context, _ uint64, _, sourceFrameRate string) error {
	s.replayCalls++
	s.sourceFrameRate = sourceFrameRate
	return s.err
}

func TestRequestRecordingConversion_QueuesAndPublishes(t *testing.T) {
	recordings := &recordingRepoStub{
		item: recordingentity.Recording{
			ID:               9,
			Status:           "completed",
			FilePath:         "recordings/9.dav",
			ConversionStatus: "pending",
			SourceFrameRate:  "30000/1001",
		},
		updated: true,
	}
	publisher := &publisherStub{}
	uc := Usecase{
		Recordings:                recordings,
		RecordingConversions:      recordings,
		ManualConversionPublisher: publisher,
	}

	got, err := uc.RequestRecordingConversion(context.Background(), requestcontext.RequestContext{}, 9)
	if err != nil {
		t.Fatalf("RequestRecordingConversion error: %v", err)
	}
	if got.ConversionStatus != "queued" {
		t.Fatalf("conversion_status=%q want queued", got.ConversionStatus)
	}
	if recordings.updatePatch.ConversionStatus != "queued" {
		t.Fatalf("unexpected patch: %+v", recordings.updatePatch)
	}
	if publisher.recordingCalls != 1 {
		t.Fatalf("recordingCalls=%d want 1", publisher.recordingCalls)
	}
	if publisher.sourceFrameRate != "30000/1001" {
		t.Fatalf("sourceFrameRate=%q want 30000/1001", publisher.sourceFrameRate)
	}
}

func TestManualRequeuePreservesGenerationAndSurvivesPublishFailure(t *testing.T) {
	for _, kind := range []string{"recording", "replay"} {
		t.Run(kind, func(t *testing.T) {
			publisher := &publisherStub{err: errors.New("rabbitmq unavailable")}
			if kind == "recording" {
				repo := &recordingRepoStub{item: recordingentity.Recording{ID: 9, Status: "completed", FilePath: "recordings/9.dav", ConversionStatus: "failed", ConversionGeneration: 17}, updated: true}
				out, err := (Usecase{Recordings: repo, RecordingConversions: repo, ManualConversionPublisher: publisher}).RequestRecordingConversion(context.Background(), requestcontext.RequestContext{}, 9)
				if err != nil || out.ConversionStatus != "queued" || repo.updatePatch.ExpectedConversionGeneration == nil || *repo.updatePatch.ExpectedConversionGeneration != 17 || publisher.recordingCalls != 1 {
					t.Fatalf("out=%+v patch=%+v err=%v", out, repo.updatePatch, err)
				}
				return
			}
			repo := &replayRepoStub{item: replaysessionentity.ReplaySession{ID: 15, Status: "completed", FilePath: "replays/15.dav", ConversionStatus: "skipped", ConversionGeneration: 21, SourceFrameRate: "12/1"}, updated: true}
			out, err := (Usecase{ReplaySessions: repo, ReplayConversions: repo, ManualConversionPublisher: publisher}).RequestReplayConversion(context.Background(), requestcontext.RequestContext{}, 15)
			if err != nil || out.ConversionStatus != "queued" || repo.updatePatch.ExpectedConversionGeneration == nil || *repo.updatePatch.ExpectedConversionGeneration != 21 || publisher.replayCalls != 1 {
				t.Fatalf("out=%+v patch=%+v err=%v", out, repo.updatePatch, err)
			}
			if publisher.sourceFrameRate != "12/1" {
				t.Fatalf("sourceFrameRate=%q want 12/1", publisher.sourceFrameRate)
			}
		})
	}
}

func TestRequestRecordingConversion_RejectsNonCompletedMedia(t *testing.T) {
	recordings := &recordingRepoStub{
		item: recordingentity.Recording{
			ID:               9,
			Status:           "processing",
			FilePath:         "recordings/9.dav",
			ConversionStatus: "pending",
		},
	}
	uc := Usecase{
		Recordings:           recordings,
		RecordingConversions: recordings,
	}

	_, err := uc.RequestRecordingConversion(context.Background(), requestcontext.RequestContext{}, 9)
	if !errors.Is(err, interfaces.ErrConflict) {
		t.Fatalf("err=%v want %v", err, interfaces.ErrConflict)
	}
}

func TestRequestReplayConversion_IsIdempotentForQueuedState(t *testing.T) {
	replays := &replayRepoStub{
		item: replaysessionentity.ReplaySession{
			ID:               15,
			Status:           "completed",
			FilePath:         "replays/15.dav",
			ConversionStatus: "queued",
		},
	}
	publisher := &publisherStub{}
	uc := Usecase{
		ReplaySessions:            replays,
		ReplayConversions:         replays,
		ManualConversionPublisher: publisher,
	}

	got, err := uc.RequestReplayConversion(context.Background(), requestcontext.RequestContext{}, 15)
	if err != nil {
		t.Fatalf("RequestReplayConversion error: %v", err)
	}
	if got.ConversionStatus != "queued" {
		t.Fatalf("conversion_status=%q want queued", got.ConversionStatus)
	}
	if replays.updateCalls != 0 {
		t.Fatalf("updateCalls=%d want 0", replays.updateCalls)
	}
	if publisher.replayCalls != 0 {
		t.Fatalf("replayCalls=%d want 0", publisher.replayCalls)
	}
}
