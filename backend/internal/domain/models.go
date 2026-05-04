package domain

import (
	"time"
)

type Signal struct {
	ID          string    `json:"id" bson:"_id,omitempty"`
	ComponentID string    `json:"component_id" bson:"component_id"`
	Message     string    `json:"message" bson:"message"`
	Severity    string    `json:"severity" bson:"severity"`
	Timestamp   time.Time `json:"timestamp" bson:"timestamp"`
	Payload     any       `json:"payload" bson:"payload"` // raw payload
}

type WorkItem struct {
	ID          int       `json:"id"`
	ComponentID string    `json:"component_id"`
	State       string    `json:"state"` // OPEN, INVESTIGATING, RESOLVED, CLOSED
	Severity    string    `json:"severity"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	RCA         *RCA      `json:"rca,omitempty"`
}

type RCA struct {
	ID               int       `json:"id"`
	WorkItemID       int       `json:"work_item_id"`
	Category         string    `json:"category"`
	FixApplied       string    `json:"fix_applied"`
	PreventionSteps  string    `json:"prevention_steps"`
	IncidentStart    time.Time `json:"incident_start"`
	IncidentEnd      time.Time `json:"incident_end"`
	MTTRMinutes      float64   `json:"mttr_minutes"`
}
