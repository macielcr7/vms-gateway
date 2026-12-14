package vmsops

import (
	"context"
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

type recordingScheduleBatchRepoSpy struct {
	listByCameraID    map[uint64][]recordingscheduleentity.RecordingSchedule
	createErrByCamera map[uint64]error
	updateErrByID     map[uint64]error
	created           []recordingschedulerepo.Params
	updated           []struct {
		scheduleID uint64
		params     recordingschedulerepo.Params
	}
}

func (s *recordingScheduleBatchRepoSpy) ListRecordingSchedules(_ context.Context, _ requestcontext.RequestContext, filter recordingschedulerepo.ListFilter, _ pagination.Pagination) ([]recordingscheduleentity.RecordingSchedule, pagination.Meta, error) {
	if filter.ScheduleID != 0 {
		for _, items := range s.listByCameraID {
			for _, item := range items {
				if item.ID == filter.ScheduleID {
					return []recordingscheduleentity.RecordingSchedule{item}, pagination.Meta{Page: 1, PerPage: 1, Total: 1}, nil
				}
			}
		}
		return nil, pagination.Meta{Page: 1, PerPage: 1, Total: 0}, nil
	}
	items := s.listByCameraID[filter.CameraID]
	return items, pagination.Meta{Page: 1, PerPage: uint32(len(items)), Total: uint64(len(items))}, nil
}

func (s *recordingScheduleBatchRepoSpy) CreateRecordingSchedule(_ context.Context, _ requestcontext.RequestContext, params recordingschedulerepo.Params) (recordingscheduleentity.RecordingSchedule, error) {
	s.created = append(s.created, params)
	if err := s.createErrByCamera[params.CameraID]; err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	if s.listByCameraID == nil {
		s.listByCameraID = make(map[uint64][]recordingscheduleentity.RecordingSchedule)
	}
	item := recordingscheduleentity.RecordingSchedule{
		ID:            1000 + params.CameraID,
		DvrID:         params.DvrID,
		CameraID:      params.CameraID,
		UserID:        params.UserID,
		ScheduleName:  params.ScheduleName,
		ProfileID:     params.ProfileID,
		RetentionDays: params.RetentionDays,
		Enabled:       params.Enabled,
		StartTime:     params.StartTime,
		EndTime:       params.EndTime,
		DaysOfWeek:    append([]uint32(nil), params.DaysOfWeek...),
		Status:        params.Status,
	}
	s.listByCameraID[params.CameraID] = append(s.listByCameraID[params.CameraID], item)
	return item, nil
}

func (s *recordingScheduleBatchRepoSpy) UpdateRecordingSchedule(_ context.Context, _ requestcontext.RequestContext, scheduleID uint64, params recordingschedulerepo.Params) (recordingscheduleentity.RecordingSchedule, error) {
	s.updated = append(s.updated, struct {
		scheduleID uint64
		params     recordingschedulerepo.Params
	}{scheduleID: scheduleID, params: params})
	if err := s.updateErrByID[scheduleID]; err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	if s.listByCameraID == nil {
		s.listByCameraID = make(map[uint64][]recordingscheduleentity.RecordingSchedule)
	}
	item := recordingscheduleentity.RecordingSchedule{
		ID:            scheduleID,
		DvrID:         params.DvrID,
		CameraID:      params.CameraID,
		UserID:        params.UserID,
		ScheduleName:  params.ScheduleName,
		ProfileID:     params.ProfileID,
		RetentionDays: params.RetentionDays,
		Enabled:       params.Enabled,
		StartTime:     params.StartTime,
		EndTime:       params.EndTime,
		DaysOfWeek:    append([]uint32(nil), params.DaysOfWeek...),
		Status:        params.Status,
	}
	items := s.listByCameraID[params.CameraID]
	for index := range items {
		if items[index].ID == scheduleID {
			items[index] = item
			s.listByCameraID[params.CameraID] = items
			break
		}
	}
	return item, nil
}

func (s *recordingScheduleBatchRepoSpy) DeleteRecordingSchedule(_ context.Context, _ requestcontext.RequestContext, scheduleID uint64) (bool, error) {
	for cameraID, items := range s.listByCameraID {
		for index := range items {
			if items[index].ID == scheduleID {
				s.listByCameraID[cameraID] = append(append([]recordingscheduleentity.RecordingSchedule{}, items[:index]...), items[index+1:]...)
				return true, nil
			}
		}
	}
	return false, nil
}

type cameraGroupBindingRepoSpy struct {
	items     []cameragroupentity.CameraGroup
	err       error
	listCalls int
}

func (s *cameraGroupBindingRepoSpy) ListCameraGroups(context.Context, requestcontext.RequestContext) ([]cameragroupentity.CameraGroup, error) {
	s.listCalls++
	return s.items, s.err
}
func (s *cameraGroupBindingRepoSpy) CreateCameraGroup(context.Context, requestcontext.RequestContext, cameragrouprepo.CreateParams) (cameragroupentity.CameraGroup, error) {
	panic("unexpected call")
}
func (s *cameraGroupBindingRepoSpy) UpdateCameraGroup(context.Context, requestcontext.RequestContext, uint64, cameragrouprepo.UpdateParams) (cameragroupentity.CameraGroup, error) {
	panic("unexpected call")
}
func (s *cameraGroupBindingRepoSpy) DeleteCameraGroup(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}

func TestApplyCameraGroupRecordingSchedule_Unavailable(t *testing.T) {
	_, err := (Usecase{}).ApplyCameraGroupRecordingSchedule(context.Background(), requestcontext.RequestContext{}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName: "Expediente",
		Enabled:      true,
		StartTime:    "08:00:00",
		EndTime:      "18:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
		Status:       "active",
	})
	if !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyCameraGroupRecordingSchedule_NotFound(t *testing.T) {
	u := Usecase{
		CameraGroups:       cameraGroupListRepoStub{},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{},
	}

	_, err := u.ApplyCameraGroupRecordingSchedule(context.Background(), requestcontext.RequestContext{}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName: "Expediente",
		Enabled:      true,
		StartTime:    "08:00:00",
		EndTime:      "18:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
		Status:       "active",
	})
	if !errors.Is(err, interfaces.ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyCameraGroupRecordingSchedule_CreateAndUpdate(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:           501,
				CameraID:     21,
				ScheduleName: "Expediente",
			}},
			22: {},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	groups := &cameraGroupBindingRepoSpy{
		items: []cameragroupentity.CameraGroup{{
			ID:        7,
			DvrID:     10,
			CameraIDs: []uint64{21, 22, 21},
		}},
	}
	bindings := &recordingPolicyBindingRepoSpy{}
	u := Usecase{
		CameraGroups:            groups,
		RecordingPolicyBindings: bindings,
		RecordingSchedules:      repo,
	}

	result, err := u.ApplyCameraGroupRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 99}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName:  "Expediente",
		RetentionDays: 45,
		Enabled:       true,
		StartTime:     "08:00:00",
		EndTime:       "18:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("ApplyCameraGroupRecordingSchedule error: %v", err)
	}
	if result.Total != 2 || result.Created != 1 || result.Updated != 1 || result.Failed != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(repo.updated) != 1 || repo.updated[0].scheduleID != 501 {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if len(repo.created) != 1 || repo.created[0].CameraID != 22 || repo.created[0].UserID != 99 {
		t.Fatalf("created=%+v", repo.created)
	}
	if repo.created[0].ProfileID != 0 || repo.updated[0].params.ProfileID != 0 {
		t.Fatalf("created=%+v updated=%+v", repo.created, repo.updated)
	}
	if repo.created[0].RetentionDays != 0 || repo.updated[0].params.RetentionDays != 0 {
		t.Fatalf("created=%+v updated=%+v", repo.created, repo.updated)
	}
	if len(bindings.upserts) != 2 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if bindings.upserts[0].ScopeKind != "recording_schedule" || bindings.upserts[0].ScopeID != 501 || bindings.upserts[0].RecordingPolicyID != 0 || bindings.upserts[0].RetentionDays != 45 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if bindings.upserts[1].ScopeKind != "recording_schedule" || bindings.upserts[1].ScopeID != 1022 || bindings.upserts[1].RecordingPolicyID != 0 || bindings.upserts[1].RetentionDays != 45 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if len(bindings.deletes) != 1 || bindings.deletes[0].scopeKind != "camera_group" || bindings.deletes[0].scopeID != 7 {
		t.Fatalf("deletes=%+v", bindings.deletes)
	}
}

func TestApplyCameraGroupRecordingSchedule_BestEffort(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {},
			22: {},
		},
		createErrByCamera: map[uint64]error{
			22: errors.New("camera offline"),
		},
		updateErrByID: map[uint64]error{},
	}
	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        7,
				DvrID:     10,
				CameraIDs: []uint64{21, 22},
			}},
		},
		RecordingSchedules: repo,
	}

	result, err := u.ApplyCameraGroupRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 1}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName: "Noturno",
		Enabled:      true,
		StartTime:    "22:00:00",
		EndTime:      "06:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5, 6, 7},
		Status:       "active",
	})
	if err != nil {
		t.Fatalf("ApplyCameraGroupRecordingSchedule error: %v", err)
	}
	if result.Total != 2 || result.Created != 1 || result.Failed != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestApplyCameraGroupRecordingSchedule_ProfileBindingMatchesBeforeName(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:           701,
				CameraID:     21,
				DvrID:        10,
				ProfileID:    9,
				ScheduleName: "Noturno legado",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        7,
				DvrID:     10,
				CameraIDs: []uint64{21},
			}},
		},
		RecordingSchedules: repo,
	}

	result, err := u.ApplyCameraGroupRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 1}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName: "Noturno atualizado",
		ProfileID:    9,
		Enabled:      true,
		StartTime:    "22:00:00",
		EndTime:      "06:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5, 6, 7},
		Status:       "active",
	})
	if err != nil {
		t.Fatalf("ApplyCameraGroupRecordingSchedule error: %v", err)
	}
	if result.Created != 0 || result.Updated != 1 || len(repo.created) != 0 || len(repo.updated) != 1 {
		t.Fatalf("result=%+v created=%+v updated=%+v", result, repo.created, repo.updated)
	}
	if repo.updated[0].scheduleID != 701 || repo.updated[0].params.ScheduleName != "Noturno atualizado" || repo.updated[0].params.ProfileID != 0 {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if repo.updated[0].params.RetentionDays != 0 {
		t.Fatalf("updated=%+v", repo.updated)
	}
}
