package router

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	apihandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	grpcdbschedule "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording_schedule/grpcdb"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type coverageRouteClient struct {
	pb.VmsDatabaseMediaServiceClient
	requests []*pb.ListRecordingCoverageRequest
	mode     string
}

func (s *coverageRouteClient) ListRecordingCoverage(_ context.Context, req *pb.ListRecordingCoverageRequest, _ ...grpc.CallOption) (*pb.ListRecordingCoverageResponse, error) {
	s.requests = append(s.requests, req)
	if s.mode == "invalid" {
		return nil, status.Error(codes.InvalidArgument, "invalid page token")
	}
	start := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	row := &pb.RecordingCoverageObservation{ScheduleId: 7, CondominiumId: 11, DvrId: 22, CameraId: 33, State: "covered", ScheduledStart: timestamppb.New(start), ScheduledEnd: timestamppb.New(start.Add(time.Hour))}
	if s.mode == "truncated" {
		return &pb.ListRecordingCoverageResponse{Truncated: true, Items: []*pb.RecordingCoverageObservation{row}, NextPageToken: "YQ"}, nil
	}
	if s.mode == "oversized" {
		return &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row, row}}, nil
	}
	if req.GetPageToken() == "" {
		return &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row}, NextPageToken: "Y3Vyc29yLTE"}, nil
	}
	return &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row}}, nil
}

func coverageRouteFixture(client *coverageRouteClient, rbac *recoveryRouteRBAC) http.Handler {
	gin.SetMode(gin.TestMode)
	cfg := config.Config{}
	deps := apishared.Dependencies{
		TokenVerifier: recoveryRouteTokenVerifier{}, AuthSessions: recoveryRouteSessions{}, RBAC: rbac,
		VmsUC: vmsops.Usecase{RecordingSchedules: grpcdbschedule.New(&grpcdbshared.Client{Media: client})},
	}
	return NewEngine(cfg, deps, apihandler.New(cfg, deps))
}

const coverageRouteWindow = "/v1/vms/recording-coverage?from=2026-01-01T00%3A00%3A00Z&to=2026-01-02T00%3A00%3A00Z"

func TestRecordingCoverageRoutePassesPagesAndFiltersToGRPC(t *testing.T) {
	client := &coverageRouteClient{}
	rbac := &recoveryRouteRBAC{}
	router := coverageRouteFixture(client, rbac)
	query := coverageRouteWindow + "&condominium_id=11&dvr_id=22&camera_id=33&page_size=1"
	first := recoveryRequest(router, http.MethodGet, query, "")
	var response struct {
		Items         []json.RawMessage `json:"items"`
		Truncated     bool              `json:"truncated"`
		NextPageToken string            `json:"next_page_token"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &response); err != nil || first.Code != http.StatusOK || len(response.Items) != 1 || response.Truncated || response.NextPageToken != "Y3Vyc29yLTE" {
		t.Fatalf("first page status=%d body=%s error=%v", first.Code, first.Body.String(), err)
	}
	second := recoveryRequest(router, http.MethodGet, query+"&page_token="+response.NextPageToken, "")
	if second.Code != http.StatusOK || strings.Contains(second.Body.String(), `"next_page_token"`) || len(client.requests) != 2 {
		t.Fatalf("second page status=%d body=%s calls=%d", second.Code, second.Body.String(), len(client.requests))
	}
	for i, req := range client.requests {
		if req.GetPageSize() != 1 || req.GetCondominiumId() != 11 || req.GetDvrId() != 22 || req.GetCameraId() != 33 || req.GetContext().GetUserId() != 2 ||
			!req.GetFrom().AsTime().Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || !req.GetTo().AsTime().Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) ||
			(i == 0 && req.GetPageToken() != "") || (i == 1 && req.GetPageToken() != "Y3Vyc29yLTE") {
			t.Fatalf("page %d request=%+v", i, req)
		}
	}
	if strings.Join(rbac.calls, ",") != "recording_schedules.read,recordings.read,replays.read,recording_schedules.read,recordings.read,replays.read" {
		t.Fatalf("permission checks=%v", rbac.calls)
	}
}

func TestRecordingCoverageRouteRejectsInvalidPagination(t *testing.T) {
	client := &coverageRouteClient{}
	router := coverageRouteFixture(client, &recoveryRouteRBAC{})
	for _, query := range []string{
		"&page_size=0", "&page_size=501", "&page_size=", "&page_size=not-a-number",
		"&page_size=1&page_size=2", "&page_token=YQ", "&page_size=1&page_token=",
		"&page_size=1&page_token=YQ%3D%3D", "&page_size=1&page_token=A",
		"&page_size=1&page_token=YQ&page_token=Yg", "&page_size=1&page_token=" + strings.Repeat("A", 257),
	} {
		response := recoveryRequest(router, http.MethodGet, coverageRouteWindow+query, "")
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"bad_request"`) {
			t.Fatalf("query=%q status=%d body=%s", query, response.Code, response.Body.String())
		}
	}
	if len(client.requests) != 0 {
		t.Fatalf("invalid queries reached gRPC: %d", len(client.requests))
	}
}

func TestRecordingCoverageRoutePreservesTruncationAndAuthorization(t *testing.T) {
	for _, query := range []string{"", "&page_size=1"} {
		client := &coverageRouteClient{mode: "truncated"}
		response := recoveryRequest(coverageRouteFixture(client, &recoveryRouteRBAC{}), http.MethodGet, coverageRouteWindow+query, "")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"items":[]`) || !strings.Contains(response.Body.String(), `"truncated":true`) || strings.Contains(response.Body.String(), "next_page_token") || len(client.requests) != 1 {
			t.Fatalf("query=%q status=%d body=%s calls=%d", query, response.Code, response.Body.String(), len(client.requests))
		}
		if query == "" && (client.requests[0].GetPageSize() != 0 || client.requests[0].GetPageToken() != "") {
			t.Fatalf("legacy request gained pagination: %+v", client.requests[0])
		}
	}
	for _, denied := range []string{"recording_schedules.read", "recordings.read", "replays.read"} {
		client := &coverageRouteClient{}
		response := recoveryRequest(coverageRouteFixture(client, &recoveryRouteRBAC{denied: denied}), http.MethodGet, coverageRouteWindow+"&page_size=1", "")
		if response.Code != http.StatusForbidden || len(client.requests) != 0 {
			t.Fatalf("denied=%s status=%d calls=%d body=%s", denied, response.Code, len(client.requests), response.Body.String())
		}
	}
}

func TestRecordingCoverageRouteRejectsInvalidOrOversizedBackendPage(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want int
	}{
		{"invalid", http.StatusBadRequest},
		{"oversized", http.StatusServiceUnavailable},
	} {
		client := &coverageRouteClient{mode: tc.mode}
		response := recoveryRequest(coverageRouteFixture(client, &recoveryRouteRBAC{}), http.MethodGet, coverageRouteWindow+"&page_size=1&page_token=YQ", "")
		if response.Code != tc.want || len(client.requests) != 1 {
			t.Fatalf("mode=%s status=%d calls=%d body=%s", tc.mode, response.Code, len(client.requests), response.Body.String())
		}
	}
}
