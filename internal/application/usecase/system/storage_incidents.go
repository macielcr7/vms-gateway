package system

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alerts "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

func (u Usecase) ListStorageIncidents(ctx context.Context, rc requestcontext.RequestContext, f alerts.IncidentFilter) (alerts.IncidentPage, error) {
	repo, ok := u.Alerts.(alerts.IncidentRepository)
	if !ok {
		return alerts.IncidentPage{}, interfaces.ErrUnavailable
	}
	if f.Limit == 0 {
		f.Limit = 10
	}
	if f.Limit > 20 || f.Offset > 1000000 {
		return alerts.IncidentPage{}, interfaces.ErrInvalidArgument
	}
	return repo.ListStorageIncidents(ctx, rc, f)
}

func (u Usecase) UpdateStorageIncident(ctx context.Context, rc requestcontext.RequestContext, cmd alerts.IncidentUpdate) (alerts.Incident, error) {
	repo, ok := u.Alerts.(alerts.IncidentRepository)
	if !ok {
		return alerts.Incident{}, interfaces.ErrUnavailable
	}
	if rc.UserID == 0 {
		return alerts.Incident{}, interfaces.ErrForbidden
	}
	cmd.Comment = strings.TrimSpace(cmd.Comment)
	if !validIncidentUpdate(cmd, time.Now().UTC()) {
		return alerts.Incident{}, interfaces.ErrInvalidArgument
	}
	return repo.UpdateStorageIncident(ctx, rc, cmd)
}

func validIncidentUpdate(cmd alerts.IncidentUpdate, now time.Time) bool {
	if cmd.ID == 0 || cmd.Revision == 0 || utf8.RuneCountInString(cmd.Comment) > 500 {
		return false
	}
	if (cmd.Action == "deadline") != (cmd.DueAt != nil) || (cmd.Action == "mute") != (cmd.MutedUntil != nil) {
		return false
	}
	switch cmd.Action {
	case "claim", "close", "reopen", "unmute":
		return true
	case "comment":
		return cmd.Comment != ""
	case "deadline":
		return cmd.DueAt.After(now)
	case "mute":
		return cmd.MutedUntil.After(now) && !cmd.MutedUntil.After(now.Add(7*24*time.Hour))
	default:
		return false
	}
}
