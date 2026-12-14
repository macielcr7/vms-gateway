package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alert "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type suspensionStore struct {
	alertrepo.Repository
	alert alert.Alert
	err   error
}

func (s suspensionStore) ListAlerts(_ context.Context, _ requestcontext.RequestContext, f alertrepo.ListFilter) ([]alert.Alert, error) {
	if f.Resolved == nil || *f.Resolved || *f.Source != "vms-engine" || *f.AlertType != "DVR_OFFLINE" || f.ResourceType != nil || f.ResourceID != nil {
		return nil, errors.New("wrong alert scope")
	}
	if f.Offset == 0 {
		return make([]alert.Alert, f.Limit), nil
	}
	return []alert.Alert{s.alert}, s.err
}

func TestPreloadSuspensions(t *testing.T) {
	id := uint64(23)
	at := time.Now().UTC()
	typ := "dvr"
	for _, tc := range []struct {
		message  string
		revision time.Time
		skip     bool
	}{
		{"DVR login failed (dvr_login_user_locked)", at, true},
		{"dvr_login_locked", at, true},
		{"dvr_login_password_invalid: supplied password", at.Add(-time.Second), true},
		{"dvr_login_password_invalid", at.Add(time.Second), false},
		{"dvr_login_network_unreachable", at, false},
		{"other_dvr_login_locked", at, false},
	} {
		t.Run(tc.message, func(t *testing.T) {
			device := dvr.Dvr{ID: id, UpdatedAt: tc.revision, Status: dvr.DvrStatusActive}
			u := Usecase{Dvrs: desiredPreloadDvrsRepoStub{listPageByNumber: map[uint32][]dvr.Dvr{1: {device}}, runtimeByDvrID: map[uint64]dvr.Dvr{id: device}},
				Alerts: suspensionStore{alert: alert.Alert{ResourceType: &typ, ResourceID: &id, Message: tc.message, UpdatedAt: at, AlertType: "DVR_OFFLINE", Source: "vms-engine"}}}
			out, err := u.ListDesiredPreloadDvrs(t.Context(), requestcontext.RequestContext{})
			if err != nil || (len(out) == 0) != tc.skip {
				t.Fatalf("devices=%d, err=%v", len(out), err)
			}
		})
	}
	u := Usecase{Dvrs: desiredPreloadDvrsRepoStub{}, Alerts: suspensionStore{err: errors.New("unavailable")}}
	if _, err := u.ListDesiredPreloadDvrs(t.Context(), requestcontext.RequestContext{}); err == nil {
		t.Fatal("must propagate alert lookup error")
	}
}
