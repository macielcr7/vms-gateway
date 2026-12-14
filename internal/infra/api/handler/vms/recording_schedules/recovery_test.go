package recordingschedules

import (
	"net/url"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestValidateRecoveryUpdateRequest(t *testing.T) {
	tests := []struct {
		name    string
		request openapi.RecordingRecoveryUpdateRequest
		wantErr bool
	}{
		{
			name: "dvr disabled",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, CondominiumId: 12, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeDisabled, Revision: 2,
			},
		},
		{
			name: "camera enabled at lower limit",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeCamera, TargetId: 35, CondominiumId: 12, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeEnabled, MaxSeconds: 1,
			},
		},
		{
			name: "camera enabled at upper limit",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeCamera, TargetId: 35, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeEnabled, MaxSeconds: 3600,
			},
		},
		{
			name: "inherit with a maximum is invalid",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeInherit, MaxSeconds: 1,
			},
			wantErr: true,
		},
		{
			name: "enabled without a maximum is invalid",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeEnabled,
			},
			wantErr: true,
		},
		{
			name: "maximum above limit is invalid",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeEnabled, MaxSeconds: 3601,
			},
			wantErr: true,
		},
		{
			name: "global is read only",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScope("global"), TargetId: 0,
				Mode: openapi.RecordingRecoveryModeInherit,
			},
			wantErr: true,
		},
		{
			name: "condominium cannot carry a dvr id",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeCondominium, TargetId: 12, CondominiumId: 12, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeInherit,
			},
			wantErr: true,
		},
		{
			name: "dvr id must match target id",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, DvrId: 8,
				Mode: openapi.RecordingRecoveryModeInherit,
			},
			wantErr: true,
		},
		{
			name: "camera requires its dvr id",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeCamera, TargetId: 35,
				Mode: openapi.RecordingRecoveryModeInherit,
			},
			wantErr: true,
		},
		{
			name: "revision cannot be negative",
			request: openapi.RecordingRecoveryUpdateRequest{
				Scope: openapi.RecordingRecoveryUpdateRequestScopeDvr, TargetId: 7, DvrId: 7,
				Mode: openapi.RecordingRecoveryModeInherit, Revision: -1,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			params, httpErr := validateRecoveryUpdateRequest(tc.request)
			if (httpErr != nil) != tc.wantErr {
				t.Fatalf("httpErr=%v wantErr=%v", httpErr, tc.wantErr)
			}
			if !tc.wantErr && params.TargetID == 0 {
				t.Fatalf("validated request lost target ID: %+v", params)
			}
		})
	}
}

func TestValidateRecoveryQueryRejectsDuplicateAndUnknownParameters(t *testing.T) {
	for _, query := range []url.Values{
		{},
		{"scope": {"global", "dvr"}},
		{"scope": {"global"}, "target_id": {"0", "1"}},
		{"scope": {"global"}, "unexpected": {"true"}},
	} {
		if err := validateRecoveryQuery(query); err == nil {
			t.Fatalf("accepted query %v", query)
		}
	}
	if err := validateRecoveryQuery(url.Values{"scope": {"global"}, "target_id": {"0"}}); err != nil {
		t.Fatalf("valid global query: %v", err)
	}
}
