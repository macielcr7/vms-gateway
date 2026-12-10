package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
)

type fakeEventRepo struct {
	lastAckBy *uint64
	lastList  eventrepo.ListFilter
	lastAckID uint64
	listFn    func(context.Context, requestcontext.RequestContext, eventrepo.ListFilter) ([]evententity.Event, error)
}

func (f *fakeEventRepo) ListEvents(ctx context.Context, rctx requestcontext.RequestContext, filter eventrepo.ListFilter) ([]evententity.Event, error) {
	f.lastList = filter
	if f.listFn != nil {
		return f.listFn(ctx, rctx, filter)
	}
	return nil, nil
}

func (f *fakeEventRepo) ListEventAcknowledgements(_ context.Context, _ requestcontext.RequestContext, eventID uint64) ([]evententity.Acknowledgement, error) {
	f.lastAckID = eventID
	return []evententity.Acknowledgement{{ID: 1, EventID: eventID}}, nil
}

func (f *fakeEventRepo) AcknowledgeEvent(_ context.Context, _ requestcontext.RequestContext, _ uint64, acknowledgedBy *uint64) (evententity.Event, bool, error) {
	f.lastAckBy = acknowledgedBy
	return evententity.Event{ID: 1, State: evententity.StateAcknowledged}, true, nil
}

func (f *fakeEventRepo) ResolveEvent(context.Context, requestcontext.RequestContext, uint64) (evententity.Event, bool, error) {
	return evententity.Event{ID: 1, State: evententity.StateResolved}, true, nil
}

func TestEvents_ListEvents_NormalizesExtendedFilters(t *testing.T) {
	repo := &fakeEventRepo{}
	uc := Usecase{Events: repo}
	state := evententity.StateAcknowledged
	severity := alertentity.SeverityCritical
	source := " vms-engine "
	eventType := " RECORDING_INTERRUPTED "

	_, err := uc.ListEvents(context.Background(), requestcontext.RequestContext{}, eventrepo.ListFilter{
		State:     &state,
		Severity:  &severity,
		Source:    &source,
		EventType: &eventType,
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if repo.lastList.State == nil || *repo.lastList.State != evententity.StateAcknowledged {
		t.Fatalf("state=%v", repo.lastList.State)
	}
	if repo.lastList.Source == nil || *repo.lastList.Source != "vms-engine" {
		t.Fatalf("source=%v", repo.lastList.Source)
	}
	if repo.lastList.EventType == nil || *repo.lastList.EventType != "RECORDING_INTERRUPTED" {
		t.Fatalf("event_type=%v", repo.lastList.EventType)
	}
}

func TestEvents_AcknowledgeEvent_UsesAuthenticatedUser(t *testing.T) {
	repo := &fakeEventRepo{}
	uc := Usecase{Events: repo}

	_, updated, err := uc.AcknowledgeEvent(context.Background(), requestcontext.RequestContext{UserID: 42}, 10)
	if err != nil {
		t.Fatalf("AcknowledgeEvent returned error: %v", err)
	}
	if !updated {
		t.Fatalf("expected updated=true")
	}
	if repo.lastAckBy == nil || *repo.lastAckBy != 42 {
		t.Fatalf("expected acknowledged_by=42, got %v", repo.lastAckBy)
	}
}

func TestEvents_ListEvents_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.ListEvents(context.Background(), requestcontext.RequestContext{}, eventrepo.ListFilter{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestEvents_ListEventAcknowledgements_ValidatesEventID(t *testing.T) {
	repo := &fakeEventRepo{}
	uc := Usecase{Events: repo}

	items, err := uc.ListEventAcknowledgements(context.Background(), requestcontext.RequestContext{}, 10)
	if err != nil {
		t.Fatalf("ListEventAcknowledgements returned error: %v", err)
	}
	if len(items) != 1 || items[0].EventID != 10 {
		t.Fatalf("items=%+v", items)
	}
	if repo.lastAckID != 10 {
		t.Fatalf("eventID=%d", repo.lastAckID)
	}

	_, err = uc.ListEventAcknowledgements(context.Background(), requestcontext.RequestContext{}, 0)
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}
