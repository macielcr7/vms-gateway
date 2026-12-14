package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	"github.com/macielcr7/vms-gateway/internal/config"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	externalevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/external_event"
	authsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	externaleventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/external_event"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type accessTokenVerifierStub struct {
	session sessionentity.Session
	err     error
}

func (s accessTokenVerifierStub) VerifyAccessToken(_ string, _ time.Time) (sessionentity.Session, error) {
	return s.session, s.err
}

type authSessionRepoStub struct {
	session sessionentity.Session
	err     error
}

var _ authsessionrepo.Repository = authSessionRepoStub{}

func (s authSessionRepoStub) CreateSession(context.Context, requestcontext.RequestContext, uint64, uint64, string, time.Time, string, string) (uint64, error) {
	panic("not used")
}

func (s authSessionRepoStub) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return s.session, s.err
}

func (s authSessionRepoStub) GetSessionByRefreshTokenHash(context.Context, requestcontext.RequestContext, string) (sessionentity.Session, error) {
	panic("not used")
}

func (s authSessionRepoStub) RotateSessionRefreshToken(context.Context, requestcontext.RequestContext, uint64, string, time.Time) error {
	panic("not used")
}

func (s authSessionRepoStub) LogoutSession(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s authSessionRepoStub) LogoutUserSessions(context.Context, requestcontext.RequestContext, uint64) (uint64, error) {
	panic("not used")
}

type rbacCheckerStub struct {
	allowed bool
	err     error
}

func (s rbacCheckerStub) HasPermission(context.Context, requestcontext.RequestContext, uint64, string, time.Time) (bool, error) {
	return s.allowed, s.err
}

type cameraRepoStub struct {
	byID map[uint64]cameraentity.Camera
}

var _ camerarepo.Repository = cameraRepoStub{}

func (s cameraRepoStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("not used")
}

func (s cameraRepoStub) GetCamera(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (cameraentity.Camera, error) {
	item, ok := s.byID[cameraID]
	if !ok {
		return cameraentity.Camera{}, interfaces.ErrNotFound
	}
	return item, nil
}

func (s cameraRepoStub) CreateCamera(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error) {
	panic("not used")
}

func (s cameraRepoStub) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	panic("not used")
}

func (s cameraRepoStub) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s cameraRepoStub) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	panic("not used")
}

type dvrRepoStub struct {
	byID map[uint64]dvrentity.Dvr
}

var _ dvrrepo.Repository = dvrRepoStub{}

func (s dvrRepoStub) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	panic("not used")
}

func (s dvrRepoStub) GetDvr(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) (dvrentity.Dvr, error) {
	item, ok := s.byID[dvrID]
	if !ok {
		return dvrentity.Dvr{}, interfaces.ErrNotFound
	}
	return item, nil
}

func (s dvrRepoStub) CreateDvr(context.Context, requestcontext.RequestContext, dvrentity.Dvr, string) (dvrentity.Dvr, error) {
	panic("not used")
}

func (s dvrRepoStub) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvrentity.DvrPatch) (dvrentity.Dvr, error) {
	panic("not used")
}

func (s dvrRepoStub) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s dvrRepoStub) GetDvrRuntime(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	panic("not used")
}

type alertRepoSpy struct {
	lastInput alertrepo.UpsertInput
	alert     alertentity.Alert
	dedup     bool
	err       error
}

var _ alertrepo.Repository = (*alertRepoSpy)(nil)

func (s *alertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.lastInput = input
	return s.alert, s.dedup, s.err
}

func (s *alertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (s *alertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (s *alertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

type externalEventRepoSpy struct {
	lastInput externalevententity.RecordInput
	item      externalevententity.ExternalEvent
	err       error
}

var _ externaleventrepo.Repository = (*externalEventRepoSpy)(nil)

func (s *externalEventRepoSpy) RecordExternalEvent(_ context.Context, _ requestcontext.RequestContext, input externalevententity.RecordInput) (externalevententity.ExternalEvent, error) {
	s.lastInput = input
	return s.item, s.err
}

func intPtr(v int) *int { return &v }

func TestListFilterFromParams_AllowsZeroOffset(t *testing.T) {
	severity := openapi.Critical
	source := "vms-engine"
	alertType := "CAMERA_OFFLINE"
	filter, httpErr := listFilterFromParams(openapi.GetV1SystemAlertsParams{
		Limit:     intPtr(50),
		Offset:    intPtr(0),
		Severity:  &severity,
		Source:    &source,
		AlertType: &alertType,
	})
	if httpErr != nil {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
	if filter.Limit != 50 {
		t.Fatalf("limit=%d", filter.Limit)
	}
	if filter.Offset != 0 {
		t.Fatalf("offset=%d", filter.Offset)
	}
	if filter.Severity == nil || *filter.Severity != "critical" {
		t.Fatalf("severity=%v", filter.Severity)
	}
	if filter.Source == nil || *filter.Source != "vms-engine" {
		t.Fatalf("source=%v", filter.Source)
	}
	if filter.AlertType == nil || *filter.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%v", filter.AlertType)
	}
}

func TestListFilterFromParams_RejectsNegativeOffset(t *testing.T) {
	_, httpErr := listFilterFromParams(openapi.GetV1SystemAlertsParams{
		Offset: intPtr(-1),
	})
	if httpErr == nil {
		t.Fatalf("expected validation error")
	}
}

func TestListFilterFromParams_RejectsNonPositiveLimit(t *testing.T) {
	_, httpErr := listFilterFromParams(openapi.GetV1SystemAlertsParams{
		Limit: intPtr(0),
	})
	if httpErr == nil {
		t.Fatalf("expected validation error")
	}
}

func TestListDeviceHealthFilterFromParams_MapsEventType(t *testing.T) {
	eventType := openapi.SystemDeviceHealthEventType("repeated")
	filter, httpErr := listDeviceHealthFilterFromParams(openapi.GetV1SystemDeviceHealthEventsParams{
		ResourceType: "dvr",
		ResourceId:   10,
		EventType:    &eventType,
	})
	if httpErr != nil {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
	if filter.EventType == nil || *filter.EventType != "repeated" {
		t.Fatalf("event_type=%v", filter.EventType)
	}
}

func TestListDeviceHealthFilterFromExportParams_RejectsInvalidRange(t *testing.T) {
	startAt := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	endAt := startAt.Add(-time.Hour)
	_, httpErr := listDeviceHealthFilterFromExportParams(openapi.GetV1SystemDeviceHealthEventsExportParams{
		ResourceType: "camera",
		ResourceId:   21,
		StartAt:      &startAt,
		EndAt:        &endAt,
	})
	if httpErr == nil {
		t.Fatalf("expected validation error")
	}
}

func TestValidateExternalEventResourceSelection_RejectsMultipleTargets(t *testing.T) {
	cameraID := uint64(10)
	dvrID := uint64(20)
	httpErr := validateExternalEventResourceSelection(externalEventIngestRequestDTO{
		CameraID: &cameraID,
		DvrID:    &dvrID,
	})
	if httpErr == nil {
		t.Fatalf("expected validation error")
	}
}

func TestAlertSeverityFromRaw_MapsValues(t *testing.T) {
	if got := alertSeverityFromRaw(" HIGH "); got != alertentity.SeverityHigh {
		t.Fatalf("severity=%q", got)
	}
	if got := alertSeverityFromRaw("unknown"); got != "" {
		t.Fatalf("severity=%q", got)
	}
}

func TestHandler_PostV1SystemExternalEvents_UpsertsCameraAlert(t *testing.T) {
	gin.SetMode(gin.TestMode)

	alertRepo := &alertRepoSpy{
		alert: alertentity.Alert{
			ID:        77,
			AlertType: "ACCESS_DENIED",
			Severity:  alertentity.SeverityHigh,
			Title:     "Access denied",
			Message:   "badge rejected",
			Source:    "access-control",
		},
		dedup: true,
	}
	externalEventRepo := &externalEventRepoSpy{
		item: externalevententity.ExternalEvent{ID: 901, AlertID: 77},
	}

	ctx := handlershared.NewContext(config.Config{}, handlershared.Dependencies{
		CatalogUC: cataloguc.Usecase{
			Cameras: cameraRepoStub{
				byID: map[uint64]cameraentity.Camera{
					44: {ID: 44, DvrID: 12, Name: "Cam 44"},
				},
			},
			Dvrs: dvrRepoStub{byID: map[uint64]dvrentity.Dvr{}},
		},
		SystemUC: systemuc.Usecase{
			Alerts:         alertRepo,
			ExternalEvents: externalEventRepo,
		},
		TokenVerifier: accessTokenVerifierStub{
			session: sessionentity.Session{SessionID: 7, UserID: 11, RoleID: 9},
		},
		AuthSessions: authSessionRepoStub{
			session: sessionentity.Session{
				SessionID: 7,
				UserID:    11,
				RoleID:    9,
				IsActive:  true,
				ExpiresAt: time.Now().UTC().Add(time.Hour),
			},
		},
		RBAC: rbacCheckerStub{allowed: true},
	})
	h := New(ctx)

	body := `{"event_type":" ACCESS_DENIED ","severity":"HIGH","title":" Access denied ","message":" badge rejected ","source":" access-control ","camera_id":44}`
	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/system/external-events", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	c.Request = req

	h.PostV1SystemExternalEvents(c)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}

	if alertRepo.lastInput.AlertType != "ACCESS_DENIED" {
		t.Fatalf("alert_type=%q", alertRepo.lastInput.AlertType)
	}
	if alertRepo.lastInput.Severity != alertentity.SeverityHigh {
		t.Fatalf("severity=%q", alertRepo.lastInput.Severity)
	}
	if alertRepo.lastInput.ResourceType == nil || *alertRepo.lastInput.ResourceType != "camera" {
		t.Fatalf("resource_type=%v", alertRepo.lastInput.ResourceType)
	}
	if alertRepo.lastInput.ResourceID == nil || *alertRepo.lastInput.ResourceID != 44 {
		t.Fatalf("resource_id=%v", alertRepo.lastInput.ResourceID)
	}
	if externalEventRepo.lastInput.AlertID != 77 {
		t.Fatalf("external alert_id=%d", externalEventRepo.lastInput.AlertID)
	}
	if externalEventRepo.lastInput.EventType != "ACCESS_DENIED" {
		t.Fatalf("external event_type=%q", externalEventRepo.lastInput.EventType)
	}
	if externalEventRepo.lastInput.RawPayloadJSON == "" {
		t.Fatalf("expected raw payload to be forwarded")
	}

	var resp openapi.ExternalEventIngestResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Data.Id != 77 || !resp.Deduplicated || resp.ExternalEventId == nil || *resp.ExternalEventId != 901 {
		t.Fatalf("response=%+v", resp)
	}
}

func TestHandler_PostV1SystemExternalEvents_ReturnsNotFoundForMissingCamera(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx := handlershared.NewContext(config.Config{}, handlershared.Dependencies{
		CatalogUC: cataloguc.Usecase{
			Cameras: cameraRepoStub{byID: map[uint64]cameraentity.Camera{}},
			Dvrs:    dvrRepoStub{byID: map[uint64]dvrentity.Dvr{}},
		},
		SystemUC: systemuc.Usecase{
			Alerts: &alertRepoSpy{},
		},
		TokenVerifier: accessTokenVerifierStub{
			session: sessionentity.Session{SessionID: 7, UserID: 11, RoleID: 9},
		},
		AuthSessions: authSessionRepoStub{
			session: sessionentity.Session{
				SessionID: 7,
				UserID:    11,
				RoleID:    9,
				IsActive:  true,
				ExpiresAt: time.Now().UTC().Add(time.Hour),
			},
		},
		RBAC: rbacCheckerStub{allowed: true},
	})
	h := New(ctx)

	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/system/external-events", bytes.NewBufferString(`{"event_type":"ACCESS_DENIED","severity":"high","title":"Access denied","message":"badge rejected","source":"access-control","camera_id":999}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	c.Request = req

	h.PostV1SystemExternalEvents(c)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}

	var resp middleware.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if resp.Error.Code != "not_found" {
		t.Fatalf("response=%+v", resp)
	}
}
