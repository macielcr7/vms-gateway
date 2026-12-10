package interfaces

type AuthObserver interface {
	ObserveAuthEvent(event, result string)
}
