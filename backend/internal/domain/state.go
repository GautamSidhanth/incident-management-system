package domain

import "errors"

var (
	ErrInvalidStateTransition = errors.New("invalid state transition")
	ErrRCAMissingForClosed    = errors.New("cannot close work item without a valid RCA")
)

const (
	StateOpen          = "OPEN"
	StateInvestigating = "INVESTIGATING"
	StateResolved      = "RESOLVED"
	StateClosed        = "CLOSED"
)

type StateHandler interface {
	Next(wi *WorkItem, nextState string, rca *RCA) error
}

type OpenState struct{}

func (s *OpenState) Next(wi *WorkItem, nextState string, rca *RCA) error {
	if nextState == StateInvestigating || nextState == StateResolved {
		wi.State = nextState
		return nil
	}
	return ErrInvalidStateTransition
}

type InvestigatingState struct{}

func (s *InvestigatingState) Next(wi *WorkItem, nextState string, rca *RCA) error {
	if nextState == StateResolved {
		wi.State = nextState
		return nil
	}
	if nextState == StateOpen {
		wi.State = nextState
		return nil
	}
	return ErrInvalidStateTransition
}

type ResolvedState struct{}

func (s *ResolvedState) Next(wi *WorkItem, nextState string, rca *RCA) error {
	if nextState == StateClosed {
		if rca == nil || rca.IncidentEnd.IsZero() || rca.IncidentStart.IsZero() {
			return ErrRCAMissingForClosed
		}
		// calculate MTTR
		rca.MTTRMinutes = rca.IncidentEnd.Sub(rca.IncidentStart).Minutes()
		wi.RCA = rca
		wi.State = nextState
		return nil
	}
	if nextState == StateInvestigating {
		wi.State = nextState
		return nil
	}
	return ErrInvalidStateTransition
}

type ClosedState struct{}

func (s *ClosedState) Next(wi *WorkItem, nextState string, rca *RCA) error {
	return ErrInvalidStateTransition // Terminal state
}

func GetStateHandler(state string) StateHandler {
	switch state {
	case StateOpen:
		return &OpenState{}
	case StateInvestigating:
		return &InvestigatingState{}
	case StateResolved:
		return &ResolvedState{}
	case StateClosed:
		return &ClosedState{}
	default:
		return &OpenState{}
	}
}

func TransitionWorkItem(wi *WorkItem, nextState string, rca *RCA) error {
	handler := GetStateHandler(wi.State)
	return handler.Next(wi, nextState, rca)
}
