package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type recordingCreateCall struct {
	dvrID           uint64
	cameraID        uint64
	userID          uint64
	recordingType   recordingentity.RecordingType
	start           time.Time
	end             time.Time
	durationSeconds uint32
	filePath        string
}

type recordingUpdateCall struct {
	duration        *uint64
	recordingID     uint64
	status          string
	message         string
	sourceFrameRate string
}

type recordingLinkCall struct {
	recordingID            uint64
	replacementRecordingID uint64
}

type recordingRootCall struct {
	recordingID     uint64
	rootRecordingID uint64
}

type recordingStatusRepoSpy struct {
	recordings  map[uint64]recordingentity.Recording
	createCalls []recordingCreateCall
	updateCalls []recordingUpdateCall
	linkCalls   []recordingLinkCall
	rootCalls   []recordingRootCall
	createResp  recordingentity.Recording
	createErr   error
	getErr      error
}

func (s *recordingStatusRepoSpy) ListRecordings(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	items := make([]recordingentity.Recording, 0, len(s.recordings))
	for _, item := range s.recordings {
		items = append(items, item)
	}
	return items, pagination.Meta{Page: 1, PerPage: uint32(len(items)), Total: uint64(len(items))}, nil
}

func (s *recordingStatusRepoSpy) CreateRecording(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, recordingType recordingentity.RecordingType, start, end time.Time, durationSeconds uint32, filePath string) (recordingentity.Recording, error) {
	s.createCalls = append(s.createCalls, recordingCreateCall{
		dvrID:           dvrID,
		cameraID:        cameraID,
		userID:          userID,
		recordingType:   recordingType,
		start:           start,
		end:             end,
		durationSeconds: durationSeconds,
		filePath:        filePath,
	})
	if s.createErr != nil {
		return recordingentity.Recording{}, s.createErr
	}
	rec := s.createResp
	if rec.ID == 0 {
		rec.ID = uint64(100 + len(s.createCalls))
	}
	if rec.DvrID == 0 {
		rec.DvrID = dvrID
	}
	if rec.CameraID == 0 {
		rec.CameraID = cameraID
	}
	if rec.UserID == 0 {
		rec.UserID = userID
	}
	if rec.RecordingType == "" || rec.RecordingType == recordingentity.RecordingTypeUnspecified {
		rec.RecordingType = recordingType
	}
	if rec.StartTime.IsZero() {
		rec.StartTime = start
	}
	if rec.EndTime.IsZero() {
		rec.EndTime = end
	}
	if rec.DurationSeconds == 0 {
		rec.DurationSeconds = durationSeconds
	}
	if rec.FilePath == "" {
		rec.FilePath = filePath
	}
	if rec.RootRecordingID == 0 {
		rec.RootRecordingID = rec.ID
	}
	if s.recordings == nil {
		s.recordings = map[uint64]recordingentity.Recording{}
	}
	s.recordings[rec.ID] = rec
	return rec, nil
}

func (s *recordingStatusRepoSpy) GetRecording(_ context.Context, _ requestcontext.RequestContext, recordingID uint64) (recordingentity.Recording, error) {
	if s.getErr != nil {
		return recordingentity.Recording{}, s.getErr
	}
	rec, ok := s.recordings[recordingID]
	if !ok {
		return recordingentity.Recording{}, interfaces.ErrNotFound
	}
	return rec, nil
}

func (s *recordingStatusRepoSpy) ReserveRecordingContinuation(ctx context.Context, rctx requestcontext.RequestContext, id uint64, _ uint32) (recordingrepo.ContinuationReservation, error) {
	source := s.recordings[id]
	if source.ReplacementRecordingID != 0 {
		return recordingrepo.ContinuationReservation{Recording: s.recordings[source.ReplacementRecordingID], Message: "already_recovered"}, nil
	}
	rec, err := s.CreateRecording(ctx, rctx, source.DvrID, source.CameraID, source.UserID, source.RecordingType,
		s.createResp.StartTime, source.EndTime, s.createResp.DurationSeconds, "")
	if err != nil {
		return recordingrepo.ContinuationReservation{}, err
	}
	rec.Status = "pending"
	rec.RootRecordingID = source.ID
	rec.ContinuationGeneration = 1
	s.recordings[rec.ID] = rec
	_ = s.SetReplacementRecording(ctx, rctx, source.ID, rec.ID)
	return recordingrepo.ContinuationReservation{Recording: rec, Claimed: true, RemainingSeconds: rec.DurationSeconds}, nil
}

func (s *recordingStatusRepoSpy) UpdateRecordingContinuation(context.Context, requestcontext.RequestContext, uint64, uint64, string, string, string, string, *uint64) (bool, bool, error) {
	panic("not used")
}

func (s *recordingStatusRepoSpy) UpdateRecordingStatus(_ context.Context, _ requestcontext.RequestContext, recordingID uint64, status, message, sourceFrameRate string, duration *uint64) error {
	s.updateCalls = append(s.updateCalls, recordingUpdateCall{
		recordingID:     recordingID,
		status:          status,
		message:         message,
		sourceFrameRate: sourceFrameRate,
		duration:        duration,
	})
	if s.recordings == nil {
		s.recordings = map[uint64]recordingentity.Recording{}
	}
	rec := s.recordings[recordingID]
	rec.ID = recordingID
	rec.Status = status
	rec.StatusMessage = message
	s.recordings[recordingID] = rec
	return nil
}

func (s *recordingStatusRepoSpy) SetReplacementRecording(_ context.Context, _ requestcontext.RequestContext, recordingID uint64, replacementRecordingID uint64) error {
	s.linkCalls = append(s.linkCalls, recordingLinkCall{
		recordingID:            recordingID,
		replacementRecordingID: replacementRecordingID,
	})
	if s.recordings == nil {
		s.recordings = map[uint64]recordingentity.Recording{}
	}
	rec := s.recordings[recordingID]
	rec.ID = recordingID
	rec.ReplacementRecordingID = replacementRecordingID
	s.recordings[recordingID] = rec
	return nil
}

func (s *recordingStatusRepoSpy) SetRootRecording(_ context.Context, _ requestcontext.RequestContext, recordingID uint64, rootRecordingID uint64) error {
	s.rootCalls = append(s.rootCalls, recordingRootCall{
		recordingID:     recordingID,
		rootRecordingID: rootRecordingID,
	})
	if s.recordings == nil {
		s.recordings = map[uint64]recordingentity.Recording{}
	}
	rec := s.recordings[recordingID]
	rec.ID = recordingID
	rec.RootRecordingID = rootRecordingID
	s.recordings[recordingID] = rec
	return nil
}

type completeRecordingAlertRepoSpy struct {
	inputs []alertrepo.UpsertInput
}

func (s *completeRecordingAlertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.inputs = append(s.inputs, input)
	return alertentity.Alert{ID: uint64(len(s.inputs))}, false, nil
}

func (s *completeRecordingAlertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (s *completeRecordingAlertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (s *completeRecordingAlertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

type recordingEngineSpy struct {
	startRecordCalls int
	startRecordInput interfaces.StartRecordInput
	accepted         bool
	message          string
	err              error
}

func (s *recordingEngineSpy) DiscoverDvrCatalog(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	panic("not used")
}

func (s *recordingEngineSpy) EnsureDvrSession(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	panic("not used")
}

func (s *recordingEngineSpy) StartLive(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
	panic("not used")
}

func (s *recordingEngineSpy) StopLive(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (bool, string, error) {
	panic("not used")
}

func (s *recordingEngineSpy) StartRecord(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartRecordInput) (bool, string, uint64, error) {
	s.startRecordCalls++
	s.startRecordInput = in
	return s.accepted, s.message, in.RecordingID, s.err
}

func (s *recordingEngineSpy) DownloadReplay(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	panic("not used")
}

func TestCompleteRecording_Unavailable(t *testing.T) {
	err := (Usecase{}).CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{RecordingID: 1, Status: "completed"})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestCompleteRecording_InvalidArgument(t *testing.T) {
	u := Usecase{Recordings: &recordingStatusRepoSpy{}}
	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{RecordingID: 1, Status: "processing"})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestCompleteRecording_Success(t *testing.T) {
	captured := uint64(59321)
	repo := &recordingStatusRepoSpy{}
	u := Usecase{Recordings: repo}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID:        77,
		Status:             " COMPLETED ",
		SourceFrameRate:    "30000/1001",
		CapturedDurationMS: &captured,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(repo.updateCalls) != 1 {
		t.Fatalf("calls=%d", len(repo.updateCalls))
	}
	if repo.updateCalls[0].recordingID != 77 {
		t.Fatalf("recordingID=%d", repo.updateCalls[0].recordingID)
	}
	if repo.updateCalls[0].status != terminalStatusCompleted {
		t.Fatalf("status=%q", repo.updateCalls[0].status)
	}
	if repo.updateCalls[0].message != "" {
		t.Fatalf("message=%q want empty", repo.updateCalls[0].message)
	}
	if got := repo.updateCalls[0].duration; got == nil || *got != captured {
		t.Fatal("missing measured duration")
	}
	if repo.updateCalls[0].sourceFrameRate != "30000/1001" {
		t.Fatalf("sourceFrameRate=%q want 30000/1001", repo.updateCalls[0].sourceFrameRate)
	}
}

func TestCompleteRecording_FailedPersistsStatusMessage(t *testing.T) {
	repo := &recordingStatusRepoSpy{}
	u := Usecase{Recordings: repo}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_aborted_after_dvr_lease_loss_owned_by_other",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if repo.updateCalls[0].status != terminalStatusFailed {
		t.Fatalf("status=%q", repo.updateCalls[0].status)
	}
	if repo.updateCalls[0].message != "recording_aborted_after_dvr_lease_loss_owned_by_other" {
		t.Fatalf("message=%q", repo.updateCalls[0].message)
	}
}

func TestCompleteRecording_FailedLeaseLossEmitsAlert(t *testing.T) {
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {ID: 77, DvrID: 10, CameraID: 21},
		},
	}
	alerts := &completeRecordingAlertRepoSpy{}
	u := Usecase{Recordings: repo, Alerts: alerts}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_aborted_after_dvr_lease_loss_owned_by_other",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(alerts.inputs) != 3 {
		t.Fatalf("alerts=%d want 3", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "RECORDING_INTERRUPTED" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
	if alerts.inputs[0].ResourceType == nil || *alerts.inputs[0].ResourceType != "recording" {
		t.Fatalf("resource_type=%v", alerts.inputs[0].ResourceType)
	}
	if alerts.inputs[0].ResourceID == nil || *alerts.inputs[0].ResourceID != 77 {
		t.Fatalf("resource_id=%v", alerts.inputs[0].ResourceID)
	}
	if alerts.inputs[1].ResourceType == nil || *alerts.inputs[1].ResourceType != "dvr" {
		t.Fatalf("second resource_type=%v", alerts.inputs[1].ResourceType)
	}
	if alerts.inputs[1].ResourceID == nil || *alerts.inputs[1].ResourceID != 10 {
		t.Fatalf("second resource_id=%v", alerts.inputs[1].ResourceID)
	}
	if alerts.inputs[2].ResourceType == nil || *alerts.inputs[2].ResourceType != "camera" {
		t.Fatalf("third resource_type=%v", alerts.inputs[2].ResourceType)
	}
	if alerts.inputs[2].ResourceID == nil || *alerts.inputs[2].ResourceID != 21 {
		t.Fatalf("third resource_id=%v", alerts.inputs[2].ResourceID)
	}
}

func TestCompleteRecording_FailedGenericMessageDoesNotEmitAlert(t *testing.T) {
	repo := &recordingStatusRepoSpy{}
	alerts := &completeRecordingAlertRepoSpy{}
	u := Usecase{Recordings: repo, Alerts: alerts}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_stopped_without_data",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(alerts.inputs) != 0 {
		t.Fatalf("alerts=%d want 0", len(alerts.inputs))
	}
}

func TestCompleteRecording_FailedInterruptedAutoContinueCreatesReplacementSegment(t *testing.T) {
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC)
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:            77,
				DvrID:         10,
				CameraID:      20,
				UserID:        30,
				EndTime:       now.Add(90 * time.Second),
				RecordingType: recordingentity.RecordingTypeManual,
				Status:        "processing",
			},
		},
		createResp: recordingentity.Recording{ID: 88, FilePath: "media/recordings/recovery-88.dav", StartTime: now, DurationSeconds: 90},
	}
	engine := &recordingEngineSpy{accepted: true}
	u := Usecase{
		Dvrs:                                    fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, IPAddress: "127.0.0.1", Port: 37777, Username: "u", Password: "p", Manufacturer: "dahua", Status: dvr.DvrStatusActive}},
		Cameras:                                 fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Channel: 4, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:                              repo,
		Engine:                                  engine,
		RecordingFailoverAutoContinueEnabled:    true,
		RecordingFailoverAutoContinueMinSeconds: 15,
		Now:                                     func() time.Time { return now },
	}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_aborted_after_dvr_lease_loss_owned_by_other",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(repo.createCalls) != 1 {
		t.Fatalf("createCalls=%d want 1", len(repo.createCalls))
	}
	if repo.createCalls[0].durationSeconds != 90 {
		t.Fatalf("durationSeconds=%d want 90", repo.createCalls[0].durationSeconds)
	}
	if !repo.createCalls[0].start.Equal(now) {
		t.Fatalf("start=%v want %v", repo.createCalls[0].start, now)
	}
	if len(repo.updateCalls) != 1 {
		t.Fatalf("updateCalls=%d want only the original callback", len(repo.updateCalls))
	}
	if repo.updateCalls[0].recordingID != 77 || repo.updateCalls[0].status != terminalStatusFailed {
		t.Fatalf("first update=%+v", repo.updateCalls[0])
	}
	if engine.startRecordCalls != 1 {
		t.Fatalf("startRecordCalls=%d want 1", engine.startRecordCalls)
	}
	if engine.startRecordInput.RecordingID != 88 {
		t.Fatalf("recordingID=%d want 88", engine.startRecordInput.RecordingID)
	}
	if engine.startRecordInput.DurationSeconds != 90 {
		t.Fatalf("engine duration=%d want 90", engine.startRecordInput.DurationSeconds)
	}
	if engine.startRecordInput.ContinuationGeneration != 1 || !engine.startRecordInput.ScheduledEnd.Equal(now.Add(90*time.Second)) {
		t.Fatalf("unexpected engine continuation: %+v", engine.startRecordInput)
	}
	if len(repo.linkCalls) != 1 {
		t.Fatalf("linkCalls=%d want 1", len(repo.linkCalls))
	}
	if repo.linkCalls[0].recordingID != 77 || repo.linkCalls[0].replacementRecordingID != 88 {
		t.Fatalf("linkCall=%+v", repo.linkCalls[0])
	}
}

func TestCompleteRecording_FailedInterruptedAutoContinueSkipsShortRemaining(t *testing.T) {
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC)
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:            77,
				DvrID:         10,
				CameraID:      20,
				UserID:        30,
				EndTime:       now.Add(10 * time.Second),
				RecordingType: recordingentity.RecordingTypeManual,
				Status:        "processing",
			},
		},
	}
	engine := &recordingEngineSpy{accepted: true}
	u := Usecase{
		Dvrs:                                    fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:                                 fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Channel: 4, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:                              repo,
		Engine:                                  engine,
		RecordingFailoverAutoContinueEnabled:    true,
		RecordingFailoverAutoContinueMinSeconds: 15,
		Now:                                     func() time.Time { return now },
	}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_aborted_after_dvr_lease_loss_owned_by_other",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(repo.createCalls) != 0 {
		t.Fatalf("createCalls=%d want 0", len(repo.createCalls))
	}
	if engine.startRecordCalls != 0 {
		t.Fatalf("startRecordCalls=%d want 0", engine.startRecordCalls)
	}
	if len(repo.linkCalls) != 0 {
		t.Fatalf("linkCalls=%d want 0", len(repo.linkCalls))
	}
}

func TestCompleteRecording_FailedInterruptedAutoContinueSkipsDuplicateCallback(t *testing.T) {
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:                     77,
				DvrID:                  10,
				CameraID:               20,
				UserID:                 30,
				Status:                 terminalStatusFailed,
				StatusMessage:          "recording_aborted_after_dvr_lease_loss_owned_by_other",
				ReplacementRecordingID: 88,
				EndTime:                time.Date(2026, 3, 12, 15, 1, 30, 0, time.UTC),
				RecordingType:          recordingentity.RecordingTypeManual,
			},
			88: {ID: 88, Status: "processing", ContinuationGeneration: 1},
		},
	}
	engine := &recordingEngineSpy{accepted: true}
	u := Usecase{
		Dvrs:                                    fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:                                 fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Channel: 4, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:                              repo,
		Engine:                                  engine,
		RecordingFailoverAutoContinueEnabled:    true,
		RecordingFailoverAutoContinueMinSeconds: 15,
		Now:                                     func() time.Time { return time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC) },
	}

	err := u.CompleteRecording(context.Background(), requestcontext.RequestContext{}, CompleteRecordingInput{
		RecordingID: 77,
		Status:      "failed",
		Message:     "recording_aborted_after_dvr_lease_loss_owned_by_other",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(repo.createCalls) != 0 {
		t.Fatalf("createCalls=%d want 0", len(repo.createCalls))
	}
	if engine.startRecordCalls != 0 {
		t.Fatalf("startRecordCalls=%d want 0", engine.startRecordCalls)
	}
	if len(repo.linkCalls) != 0 {
		t.Fatalf("linkCalls=%d want 0", len(repo.linkCalls))
	}
}

var _ recordingrepo.Repository = (*recordingStatusRepoSpy)(nil)
var _ alertrepo.Repository = (*completeRecordingAlertRepoSpy)(nil)
var _ interfaces.EnginePort = (*recordingEngineSpy)(nil)
