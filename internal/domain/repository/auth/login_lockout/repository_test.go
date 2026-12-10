package loginlockout

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	loginlockoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/login_lockout"
)

type repositoryStub struct{}

func (repositoryStub) GetState(context.Context, requestcontext.RequestContext, string, string, time.Time) (loginlockoutentity.State, error) {
	return loginlockoutentity.State{Active: true}, nil
}

func (repositoryStub) RegisterFailure(context.Context, requestcontext.RequestContext, string, string, time.Time, Policy) (loginlockoutentity.State, bool, error) {
	return loginlockoutentity.State{Active: true}, true, nil
}

func (repositoryStub) ClearState(context.Context, requestcontext.RequestContext, string, string) error {
	return nil
}

func TestRepositoryInterfaceContract(t *testing.T) {
	t.Parallel()

	var repo Repository = repositoryStub{}
	state, triggered, err := repo.RegisterFailure(context.Background(), requestcontext.RequestContext{}, "user@example.com", "127.0.0.1", time.Now().UTC(), Policy{})
	if err != nil {
		t.Fatalf("RegisterFailure error: %v", err)
	}
	if !triggered || !state.Active {
		t.Fatalf("state=%+v triggered=%v", state, triggered)
	}
}
