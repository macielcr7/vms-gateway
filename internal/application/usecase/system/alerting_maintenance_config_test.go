package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alerting_config"
)

type fakeConfigRepo struct {
	values      map[string]string
	setErrByKey map[string]error
	setCalls    []struct {
		key   string
		value string
	}
}

func (f *fakeConfigRepo) GetValue(_ context.Context, _ requestcontext.RequestContext, key string) (string, error) {
	if f.values == nil {
		f.values = map[string]string{}
	}
	return f.values[key], nil
}

func (f *fakeConfigRepo) SetValue(_ context.Context, _ requestcontext.RequestContext, key string, value string) (string, error) {
	if err := f.setErrByKey[key]; err != nil {
		return "", err
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = value
	f.setCalls = append(f.setCalls, struct {
		key   string
		value string
	}{key: key, value: value})
	return value, nil
}

func TestAlertingMaintenanceConfig_Get_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetAlertingMaintenanceConfig(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestAlertingMaintenanceConfig_Update_RejectsInvalidCalendar(t *testing.T) {
	uc := Usecase{Configs: &fakeConfigRepo{}}
	_, err := uc.UpdateAlertingMaintenanceConfig(context.Background(), requestcontext.RequestContext{}, alertingconfig.Config{
		SlackMaintenanceCalendarUTC: "wat",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestAlertingMaintenanceConfig_Update_RollsBackSlackOnSecondFailure(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			alertSlackMaintenanceCalendarKey: "2026-12-25",
			alertEmailMaintenanceCalendarKey: "2026-12-31",
		},
		setErrByKey: map[string]error{
			alertEmailMaintenanceCalendarKey: interfaces.ErrUnavailable,
		},
	}
	uc := Usecase{Configs: repo}

	_, err := uc.UpdateAlertingMaintenanceConfig(context.Background(), requestcontext.RequestContext{}, alertingconfig.Config{
		SlackMaintenanceCalendarUTC: "2027-01-01",
		EmailMaintenanceCalendarUTC: "2027-01-02",
	})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	if repo.values[alertSlackMaintenanceCalendarKey] != "2026-12-25" {
		t.Fatalf("expected rollback, got %q", repo.values[alertSlackMaintenanceCalendarKey])
	}
	if len(repo.setCalls) != 2 {
		t.Fatalf("setCalls=%d", len(repo.setCalls))
	}
}

func TestAlertingMaintenanceConfig_Update_NormalizesAndStores(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			alertSlackMaintenanceCalendarKey: "",
			alertEmailMaintenanceCalendarKey: "",
		},
	}
	uc := Usecase{Configs: repo}

	got, err := uc.UpdateAlertingMaintenanceConfig(context.Background(), requestcontext.RequestContext{}, alertingconfig.Config{
		SlackMaintenanceCalendarUTC: " 2026-12-24..2026-12-26 ",
		EmailMaintenanceCalendarUTC: " 2026-12-31 ",
	})
	if err != nil {
		t.Fatalf("UpdateAlertingMaintenanceConfig error: %v", err)
	}
	if got.SlackMaintenanceCalendarUTC != "2026-12-24..2026-12-26" {
		t.Fatalf("slack=%q", got.SlackMaintenanceCalendarUTC)
	}
	if got.EmailMaintenanceCalendarUTC != "2026-12-31" {
		t.Fatalf("email=%q", got.EmailMaintenanceCalendarUTC)
	}
}
