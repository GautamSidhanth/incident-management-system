package domain

import (
	"testing"
	"time"
)

func TestStateTransitions(t *testing.T) {
	wi := &WorkItem{
		ID:          1,
		ComponentID: "COMP_1",
		State:       StateOpen,
	}

	// OPEN -> INVESTIGATING should succeed
	err := TransitionWorkItem(wi, StateInvestigating, nil)
	if err != nil {
		t.Fatalf("Expected nil error, got %v", err)
	}
	if wi.State != StateInvestigating {
		t.Fatalf("Expected state to be INVESTIGATING, got %s", wi.State)
	}

	// INVESTIGATING -> RESOLVED should succeed
	err = TransitionWorkItem(wi, StateResolved, nil)
	if err != nil {
		t.Fatalf("Expected nil error, got %v", err)
	}

	// RESOLVED -> CLOSED without RCA should FAIL
	err = TransitionWorkItem(wi, StateClosed, nil)
	if err != ErrRCAMissingForClosed {
		t.Fatalf("Expected ErrRCAMissingForClosed, got %v", err)
	}

	// RESOLVED -> CLOSED with invalid RCA (missing times) should FAIL
	invalidRca := &RCA{
		Category: "Code Bug",
	}
	err = TransitionWorkItem(wi, StateClosed, invalidRca)
	if err != ErrRCAMissingForClosed {
		t.Fatalf("Expected ErrRCAMissingForClosed, got %v", err)
	}

	// RESOLVED -> CLOSED with valid RCA should succeed
	start := time.Now().Add(-1 * time.Hour)
	end := time.Now()
	validRca := &RCA{
		Category:      "Code Bug",
		IncidentStart: start,
		IncidentEnd:   end,
	}
	err = TransitionWorkItem(wi, StateClosed, validRca)
	if err != nil {
		t.Fatalf("Expected nil error, got %v", err)
	}
	if wi.State != StateClosed {
		t.Fatalf("Expected state to be CLOSED, got %s", wi.State)
	}
	if wi.RCA.MTTRMinutes != 60.0 {
		t.Fatalf("Expected MTTR to be 60.0, got %f", wi.RCA.MTTRMinutes)
	}

	// CLOSED -> OPEN should FAIL (terminal state)
	err = TransitionWorkItem(wi, StateOpen, nil)
	if err != ErrInvalidStateTransition {
		t.Fatalf("Expected ErrInvalidStateTransition, got %v", err)
	}
}
