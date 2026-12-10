package interfaces

import "testing"

type authObserverStub struct {
	event  string
	result string
}

func (s *authObserverStub) ObserveAuthEvent(event, result string) {
	s.event = event
	s.result = result
}

func TestAuthObserverInterfaceContract(t *testing.T) {
	t.Parallel()

	var observer AuthObserver = &authObserverStub{}
	observer.ObserveAuthEvent("login", "success")

	stub := observer.(*authObserverStub)
	if stub.event != "login" || stub.result != "success" {
		t.Fatalf("stub=%+v", stub)
	}
}
