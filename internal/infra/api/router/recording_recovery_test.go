package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	authsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	apihandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

type recoveryRouteTokenVerifier struct{}

func (recoveryRouteTokenVerifier) VerifyAccessToken(string, time.Time) (sessionentity.Session, error) {
	return sessionentity.Session{SessionID: 1, UserID: 2, RoleID: 3, IsActive: true, ExpiresAt: time.Now().UTC().Add(time.Hour)}, nil
}

type recoveryRouteSessions struct{ authsessionrepo.Repository }

func (recoveryRouteSessions) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return sessionentity.Session{SessionID: 1, UserID: 2, RoleID: 3, IsActive: true, ExpiresAt: time.Now().UTC().Add(time.Hour)}, nil
}

type recoveryRouteRBAC struct {
	denied string
	calls  []string
}

func (r *recoveryRouteRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	r.calls = append(r.calls, permission)
	return permission != r.denied, nil
}

type recoveryRouteRepo struct {
	getReport recordingrecoveryrepo.Report
	setReport recordingrecoveryrepo.Report
	setErr    error
	getCalls  int
	setCalls  int
}

func (r *recoveryRouteRepo) GetRecordingRecovery(_ context.Context, _ requestcontext.RequestContext, _ recordingrecoveryrepo.Scope, _ uint64) (recordingrecoveryrepo.Report, error) {
	r.getCalls++
	return r.getReport, nil
}

func (r *recoveryRouteRepo) SetRecordingRecovery(_ context.Context, _ requestcontext.RequestContext, _ recordingrecoveryrepo.UpdateParams) (recordingrecoveryrepo.Report, error) {
	r.setCalls++
	return r.setReport, r.setErr
}

func recoveryRouteFixture(rbac *recoveryRouteRBAC, repo *recoveryRouteRepo) http.Handler {
	gin.SetMode(gin.TestMode)
	cfg := config.Config{}
	deps := apishared.Dependencies{
		TokenVerifier: recoveryRouteTokenVerifier{},
		AuthSessions:  recoveryRouteSessions{},
		RBAC:          rbac,
		VmsUC:         vmsops.Usecase{RecordingRecovery: repo},
	}
	return NewEngine(cfg, deps, apihandler.New(cfg, deps))
}

func recoveryRouteReport(scope recordingrecoveryrepo.Scope, targetID, condominiumID, dvrID uint64, mode recordingrecoveryrepo.Mode, maxSeconds uint32, revision uint64) recordingrecoveryrepo.Report {
	return recordingrecoveryrepo.Report{
		Scope: scope, TargetID: targetID, TargetName: "Target", CondominiumID: condominiumID, DVRID: dvrID,
		Mode: mode, MaxSeconds: maxSeconds, Revision: revision,
		EffectiveMode: recordingrecoveryrepo.ModeEnabled, EffectiveSource: recordingrecoveryrepo.EffectiveSourceScheduler,
		EffectiveMaxSeconds: 600, RuntimeKnown: true, SchedulerLimit: 10, SchedulerMaxSeconds: 3600,
		Allowed: true, ConversionEnabled: true, Attempts24h: 8, Recovered24h: 6, Failed24h: 2,
		Available: 9, CapacityVisible: true,
	}
}

func recoveryRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer token")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	return resp
}

func TestRecordingRecoveryRoutesRequireAllReadAndWritePermissions(t *testing.T) {
	readRepo := &recoveryRouteRepo{getReport: recoveryRouteReport(recordingrecoveryrepo.ScopeGlobal, 0, 0, 0, recordingrecoveryrepo.ModeInherit, 0, 2)}
	readRBAC := &recoveryRouteRBAC{denied: "replays.read"}
	readRouter := recoveryRouteFixture(readRBAC, readRepo)
	readResponse := recoveryRequest(readRouter, http.MethodGet, "/v1/vms/recording-recovery?scope=global", "")
	if readResponse.Code != http.StatusForbidden || readRepo.getCalls != 0 {
		t.Fatalf("GET denied permission status=%d calls=%d body=%s", readResponse.Code, readRepo.getCalls, readResponse.Body.String())
	}
	if strings.Join(readRBAC.calls, ",") != "recording_schedules.read,recordings.read,replays.read" {
		t.Fatalf("GET permission checks=%v", readRBAC.calls)
	}

	setRepo := &recoveryRouteRepo{}
	setRBAC := &recoveryRouteRBAC{denied: "replays.write"}
	setRouter := recoveryRouteFixture(setRBAC, setRepo)
	body := `{"scope":"dvr","target_id":7,"condominium_id":12,"dvr_id":7,"mode":"enabled","max_seconds":300,"revision":2}`
	setResponse := recoveryRequest(setRouter, http.MethodPut, "/v1/vms/recording-recovery", body)
	if setResponse.Code != http.StatusForbidden || setRepo.setCalls != 0 {
		t.Fatalf("PUT denied permission status=%d calls=%d body=%s", setResponse.Code, setRepo.setCalls, setResponse.Body.String())
	}
	if strings.Join(setRBAC.calls, ",") != "media_conversion_config.write,recording_schedules.read,recordings.read,replays.read,replays.write" {
		t.Fatalf("PUT permission checks=%v", setRBAC.calls)
	}
}

func TestRecordingRecoveryRoutesReturnFlatReportAndAcceptScopedUpdate(t *testing.T) {
	readRepo := &recoveryRouteRepo{getReport: recoveryRouteReport(recordingrecoveryrepo.ScopeGlobal, 0, 0, 0, recordingrecoveryrepo.ModeInherit, 0, 2)}
	readRouter := recoveryRouteFixture(&recoveryRouteRBAC{}, readRepo)
	readResponse := recoveryRequest(readRouter, http.MethodGet, "/v1/vms/recording-recovery?scope=global", "")
	if readResponse.Code != http.StatusOK || !strings.Contains(readResponse.Body.String(), `"scope":"global"`) || strings.Contains(readResponse.Body.String(), `"data"`) {
		t.Fatalf("GET status=%d body=%s", readResponse.Code, readResponse.Body.String())
	}

	setRepo := &recoveryRouteRepo{setReport: recoveryRouteReport(recordingrecoveryrepo.ScopeDVR, 7, 12, 7, recordingrecoveryrepo.ModeEnabled, 300, 3)}
	setRouter := recoveryRouteFixture(&recoveryRouteRBAC{}, setRepo)
	body := `{"scope":"dvr","target_id":7,"condominium_id":12,"dvr_id":7,"mode":"enabled","max_seconds":300,"revision":2}`
	setResponse := recoveryRequest(setRouter, http.MethodPut, "/v1/vms/recording-recovery", body)
	if setResponse.Code != http.StatusOK || setRepo.setCalls != 1 || !strings.Contains(setResponse.Body.String(), `"revision":3`) {
		t.Fatalf("PUT status=%d calls=%d body=%s", setResponse.Code, setRepo.setCalls, setResponse.Body.String())
	}

	staleRepo := &recoveryRouteRepo{setErr: interfaces.ErrConflict}
	staleRouter := recoveryRouteFixture(&recoveryRouteRBAC{}, staleRepo)
	staleResponse := recoveryRequest(staleRouter, http.MethodPut, "/v1/vms/recording-recovery", body)
	if staleResponse.Code != http.StatusConflict || !strings.Contains(staleResponse.Body.String(), "reload before updating") {
		t.Fatalf("stale PUT status=%d body=%s", staleResponse.Code, staleResponse.Body.String())
	}

	missingRevision := `{"scope":"dvr","target_id":7,"condominium_id":12,"dvr_id":7,"mode":"enabled","max_seconds":300}`
	missingRevisionResponse := recoveryRequest(setRouter, http.MethodPut, "/v1/vms/recording-recovery", missingRevision)
	if missingRevisionResponse.Code != http.StatusBadRequest || setRepo.setCalls != 1 {
		t.Fatalf("missing revision status=%d calls=%d body=%s", missingRevisionResponse.Code, setRepo.setCalls, missingRevisionResponse.Body.String())
	}
}
