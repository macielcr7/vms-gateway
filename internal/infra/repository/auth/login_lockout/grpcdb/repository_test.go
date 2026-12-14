package grpcdb

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	loginlockoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/login_lockout"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeAuthClient struct {
	getReq      *authpb.GetLoginLockoutStateRequest
	registerReq *authpb.RegisterLoginFailureRequest
	clearReq    *authpb.ClearLoginLockoutStateRequest
}

func (f *fakeAuthClient) AuthenticateUser(context.Context, *authpb.AuthenticateUserRequest, ...grpc.CallOption) (*authpb.AuthenticateUserResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) AuthenticateServiceAccount(context.Context, *authpb.AuthenticateServiceAccountRequest, ...grpc.CallOption) (*authpb.AuthenticateServiceAccountResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) GetLoginLockoutState(_ context.Context, in *authpb.GetLoginLockoutStateRequest, _ ...grpc.CallOption) (*authpb.GetLoginLockoutStateResponse, error) {
	f.getReq = in
	return &authpb.GetLoginLockoutStateResponse{
		State: &authpb.LoginLockoutState{
			Active:            true,
			FailuresInWindow:  3,
			LockoutLevel:      2,
			LockedUntil:       timestamppb.New(time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)),
			RetryAfterSeconds: 60,
		},
	}, nil
}
func (f *fakeAuthClient) RegisterLoginFailure(_ context.Context, in *authpb.RegisterLoginFailureRequest, _ ...grpc.CallOption) (*authpb.RegisterLoginFailureResponse, error) {
	f.registerReq = in
	return &authpb.RegisterLoginFailureResponse{
		State:            &authpb.LoginLockoutState{Active: true},
		LockoutTriggered: true,
	}, nil
}
func (f *fakeAuthClient) ClearLoginLockoutState(_ context.Context, in *authpb.ClearLoginLockoutStateRequest, _ ...grpc.CallOption) (*authpb.ClearLoginLockoutStateResponse, error) {
	f.clearReq = in
	return &authpb.ClearLoginLockoutStateResponse{}, nil
}
func (f *fakeAuthClient) CreateSessionForGeneration(context.Context, *authpb.CreateSessionForGenerationRequest, ...grpc.CallOption) (*authpb.CreateSessionForGenerationResponse, error) {
	return nil, nil
}

func (f *fakeAuthClient) CreateSession(context.Context, *authpb.CreateSessionRequest, ...grpc.CallOption) (*authpb.CreateSessionResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) GetSessionByRefreshTokenHash(context.Context, *authpb.GetSessionByRefreshTokenHashRequest, ...grpc.CallOption) (*authpb.GetSessionByRefreshTokenHashResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) GetSessionById(context.Context, *authpb.GetSessionByIdRequest, ...grpc.CallOption) (*authpb.GetSessionByIdResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) RotateSessionRefreshToken(context.Context, *authpb.RotateSessionRefreshTokenRequest, ...grpc.CallOption) (*authpb.RotateSessionRefreshTokenResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) RotateSessionRefreshTokenIfCurrent(context.Context, *authpb.RotateSessionRefreshTokenIfCurrentRequest, ...grpc.CallOption) (*authpb.RotateSessionRefreshTokenIfCurrentResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) LogoutSession(context.Context, *authpb.LogoutSessionRequest, ...grpc.CallOption) (*authpb.LogoutSessionResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) LogoutUserSessions(context.Context, *authpb.LogoutUserSessionsRequest, ...grpc.CallOption) (*authpb.LogoutUserSessionsResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) CreateUserActivityLog(context.Context, *authpb.CreateUserActivityLogRequest, ...grpc.CallOption) (*authpb.CreateUserActivityLogResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) ListUserActivityLogs(context.Context, *authpb.ListUserActivityLogsRequest, ...grpc.CallOption) (*authpb.ListUserActivityLogsResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) ListUserActivityLogsPage(context.Context, *authpb.ListUserActivityLogsPageRequest, ...grpc.CallOption) (*authpb.ListUserActivityLogsPageResponse, error) {
	return nil, nil
}
func (f *fakeAuthClient) CountUserActivityLogs(context.Context, *authpb.CountUserActivityLogsRequest, ...grpc.CallOption) (*authpb.CountUserActivityLogsResponse, error) {
	return nil, nil
}

func TestRepository_MapsLockoutRequestsAndResponses(t *testing.T) {
	t.Parallel()

	client := &fakeAuthClient{}
	repo := New(&grpcdbshared.Client{Auth: client})
	now := time.Date(2026, 3, 14, 11, 0, 0, 0, time.UTC)

	state, err := repo.GetState(context.Background(), requestcontext.RequestContext{CorrelationID: "corr-1"}, " user@example.com ", " 127.0.0.1 ", now)
	if err != nil {
		t.Fatalf("GetState error: %v", err)
	}
	if client.getReq == nil || client.getReq.GetUsernameOrEmail() != "user@example.com" || client.getReq.GetIpAddress() != "127.0.0.1" {
		t.Fatalf("getReq=%+v", client.getReq)
	}
	if !state.Active || state.FailuresInWindow != 3 || state.LockoutLevel != 2 || state.RetryAfter != time.Minute {
		t.Fatalf("state=%+v", state)
	}

	nextState, triggered, err := repo.RegisterFailure(context.Background(), requestcontext.RequestContext{}, " user@example.com ", " 127.0.0.1 ", now, loginlockoutrepo.Policy{
		Threshold:          5,
		WindowSeconds:      300,
		BaseLockoutSeconds: 60,
		MaxLockoutSeconds:  1800,
	})
	if err != nil {
		t.Fatalf("RegisterFailure error: %v", err)
	}
	if client.registerReq == nil || client.registerReq.GetPolicy().GetThreshold() != 5 {
		t.Fatalf("registerReq=%+v", client.registerReq)
	}
	if !triggered || !nextState.Active {
		t.Fatalf("state=%+v triggered=%v", nextState, triggered)
	}

	if err := repo.ClearState(context.Background(), requestcontext.RequestContext{}, " user@example.com ", " 127.0.0.1 "); err != nil {
		t.Fatalf("ClearState error: %v", err)
	}
	if client.clearReq == nil || client.clearReq.GetUsernameOrEmail() != "user@example.com" {
		t.Fatalf("clearReq=%+v", client.clearReq)
	}
}
