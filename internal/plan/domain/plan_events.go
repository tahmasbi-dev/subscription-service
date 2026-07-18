package domain

import (
	"fmt"
	"time"
)

// DomainEvent is the base interface for all domain events.
type DomainEvent interface {
	EventType() string
	AggregateID() string
	OccurredAt() time.Time
}

// BaseEvent provides common fields for all domain events.
type BaseEvent struct {
	occurredAt time.Time
}

func (e BaseEvent) OccurredAt() time.Time {
	return e.occurredAt
}

// PlanCreated event
type PlanCreated struct {
	BaseEvent
	planID   int64
	title    string
	planType PlanType
}

func NewPlanCreatedEvent(planID int64, title string, planType PlanType) *PlanCreated {
	return &PlanCreated{
		BaseEvent: BaseEvent{occurredAt: time.Now()},
		planID:    planID,
		title:     title,
		planType:  planType,
	}
}

func (e *PlanCreated) EventType() string {
	return "plan.created"
}

func (e *PlanCreated) AggregateID() string {
	return fmt.Sprintf("%d", e.planID)
}

func (e *PlanCreated) PlanID() int64 {
	return e.planID
}

func (e *PlanCreated) Title() string {
	return e.title
}

func (e *PlanCreated) PlanType() PlanType {
	return e.planType
}

// PlanUpdated event
type PlanUpdated struct {
	BaseEvent
	planID  int64
	adminID string
}

func NewPlanUpdatedEvent(planID int64, adminID string) *PlanUpdated {
	return &PlanUpdated{
		BaseEvent: BaseEvent{occurredAt: time.Now()},
		planID:    planID,
		adminID:   adminID,
	}
}

func (e *PlanUpdated) EventType() string {
	return "plan.updated"
}

func (e *PlanUpdated) AggregateID() string {
	return fmt.Sprintf("%d", e.planID)
}

func (e *PlanUpdated) PlanID() int64 {
	return e.planID
}

func (e *PlanUpdated) AdminID() string {
	return e.adminID
}

// PlanDeactivated event
type PlanDeactivated struct {
	BaseEvent
	planID  int64
	adminID string
	reason  string
}

func NewPlanDeactivatedEvent(planID int64, reason string, adminID string) *PlanDeactivated {
	return &PlanDeactivated{
		BaseEvent: BaseEvent{occurredAt: time.Now()},
		planID:    planID,
		reason:    reason,
		adminID:   adminID,
	}
}

func (e *PlanDeactivated) EventType() string {
	return "plan.deactivated"
}

func (e *PlanDeactivated) AggregateID() string {
	return fmt.Sprintf("%d", e.planID)
}

func (e *PlanDeactivated) PlanID() int64 {
	return e.planID
}

func (e *PlanDeactivated) AdminID() string {
	return e.adminID
}

func (e *PlanDeactivated) Reason() string {
	return e.reason
}

type PlanRestored struct {
	BaseEvent
	planID  int64
	adminID string
}

func NewPlanRestoredEvent(planID int64, adminID string) *PlanRestored {
	return &PlanRestored{
		BaseEvent: BaseEvent{occurredAt: time.Now()},
		planID:    planID,
		adminID:   adminID,
	}
}

func (e *PlanRestored) EventType() string   { return "plan.restored" }
func (e *PlanRestored) AggregateID() string { return fmt.Sprintf("%d", e.planID) }
func (e *PlanRestored) PlanID() int64       { return e.planID }
func (e *PlanRestored) AdminID() string     { return e.adminID }
