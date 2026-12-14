package system

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	rc "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alerts "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type incidentStub struct {
	alerts.Repository
	scope   rc.RequestContext
	command alerts.IncidentUpdate
	filter  alerts.IncidentFilter
}

func (s *incidentStub) ListStorageIncidents(_ context.Context, c rc.RequestContext, f alerts.IncidentFilter) (alerts.IncidentPage, error) {
	s.scope, s.filter = c, f
	return alerts.IncidentPage{}, nil
}
func (s *incidentStub) UpdateStorageIncident(_ context.Context, c rc.RequestContext, cmd alerts.IncidentUpdate) (alerts.Incident, error) {
	s.scope, s.command = c, cmd
	return alerts.Incident{}, nil
}

func TestIncidentScopeAndCommandValidation(t *testing.T) {
	s := &incidentStub{}
	u := Usecase{Alerts: s}
	c := rc.RequestContext{UserID: 7, CondominiumID: 12}
	ctx := context.Background()
	if _, err := u.ListStorageIncidents(ctx, c, alerts.IncidentFilter{}); err != nil || s.filter.Limit != 10 || s.scope != c {
		t.Fatal("invalid default or scope", err)
	}
	if _, err := u.ListStorageIncidents(ctx, c, alerts.IncidentFilter{Limit: 21}); !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatal("excessive page", err)
	}
	cmd := alerts.IncidentUpdate{ID: 3, Revision: 2, Action: "comment", Comment: "  diagnóstico  "}
	if _, err := u.UpdateStorageIncident(ctx, c, cmd); err != nil || s.command.Comment != "diagnóstico" || s.scope != c {
		t.Fatal("wrong command", err)
	}
	if _, err := u.UpdateStorageIncident(ctx, rc.RequestContext{}, cmd); !errors.Is(err, interfaces.ErrForbidden) {
		t.Fatal("missing actor", err)
	}
	now := time.Now()
	future, late := now.Add(time.Hour), now.Add(8*24*time.Hour)
	for _, bad := range []alerts.IncidentUpdate{
		{ID: 3, Action: "claim"}, {ID: 3, Revision: 2, Action: "comment"}, {ID: 3, Revision: 2, Action: "comment", Comment: strings.Repeat("á", 501)},
		{ID: 3, Revision: 2, Action: "deadline"}, {ID: 3, Revision: 2, Action: "mute", MutedUntil: &late},
		{ID: 3, Revision: 2, Action: "unmute", MutedUntil: &future}, {ID: 3, Revision: 2, Action: "resolve"},
	} {
		if validIncidentUpdate(bad, now) {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
