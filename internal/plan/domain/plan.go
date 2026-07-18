package domain

import (
	"strings"
	"time"
)

// Plan is the aggregate root for membership plans.
// It holds business rules for creation, update, and deactivation.
type Plan struct {
	ID               int64
	Title            string
	Type             PlanType
	Price            Money
	AllowedRoles     []string
	RenewalDiscount  DiscountPercent
	AutoRenewDefault bool
	Description      string
	IsActive         bool
	CreatedAt        time.Time
	CreatedBy        string
	UpdatedAt        time.Time
	UpdatedBy        string
	DeletedAt        *time.Time
	DeletedBy        string
	events           []DomainEvent
}

// NewPlan creates a new Plan aggregate with validation.
func NewPlan(
	title string,
	planType PlanType,
	price Money,
	allowedRoles []string,
	renewalDiscount DiscountPercent,
	autoRenewDefault bool,
	description string,
	createdBy string,
) (*Plan, error) {
	// Validate title
	if createdBy == "" {
		return nil, ErrCreatedByEmpty
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, ErrPlanTitleEmpty
	}
	if len(title) < 3 {
		return nil, ErrPlanTitleTooShort
	}
	if len(title) > 100 {
		return nil, ErrPlanTitleTooLong
	}

	// Validate plan type
	if !planType.IsValid() {
		return nil, ErrPlanTypeNotSelected
	}

	// Validate price
	if price.IsZero() {
		return nil, ErrInvalidPrice
	}

	// Validate roles
	if err := ValidateRoles(allowedRoles); err != nil {
		return nil, err
	}
	// (Optional) validate each role against a known set – we'll keep it simple
	// but the application layer can validate against actual roles from Identity service.
	// Here we only ensure it's not empty.

	// Validate discount
	if err := renewalDiscount.Validate(); err != nil {
		return nil, ErrInvalidDiscountPercent
	}

	now := time.Now()
	p := &Plan{
		Title:            title,
		Type:             planType,
		Price:            price,
		AllowedRoles:     allowedRoles,
		RenewalDiscount:  renewalDiscount,
		AutoRenewDefault: autoRenewDefault,
		Description:      strings.TrimSpace(description),
		IsActive:         true,
		CreatedAt:        now,
		CreatedBy:        createdBy,
		UpdatedAt:        now,
		events:           []DomainEvent{},
	}

	// Generate ID? The repository will assign it before saving.
	// We just keep a placeholder; the domain doesn't generate IDs.
	// Repository will set ID during save. after the save we add the event

	return p, nil
}

// SetID sets the aggregate ID (called by repository after insert).
func (p *Plan) SetID(id int64) {
	p.ID = id
}

// Update updates the plan fields with validation.
func (p *Plan) Update(
	title string,
	planType PlanType,
	price Money,
	allowedRoles []string,
	renewalDiscount DiscountPercent,
	autoRenewDefault bool,
	description string,
	updatedBy string,
) error {
	if !p.IsActive {
		return ErrPlanNotActivated
	}

	// Validate title
	title = strings.TrimSpace(title)
	if title == "" {
		return ErrPlanTitleEmpty
	}
	if updatedBy == "" {
		return ErrUpdatedByEmpty
	}
	if len(title) < 3 {
		return ErrPlanTitleTooShort
	}
	if len(title) > 100 {
		return ErrPlanTitleTooLong
	}

	if !planType.IsValid() {
		return ErrPlanTypeNotSelected
	}

	if price.IsZero() {
		return ErrInvalidPrice
	}

	if err := ValidateRoles(allowedRoles); err != nil {
		return err
	}

	if err := renewalDiscount.Validate(); err != nil {
		return ErrInvalidDiscountPercent
	}

	// Apply changes
	p.Title = title
	p.Type = planType
	p.Price = price
	p.AllowedRoles = allowedRoles
	p.RenewalDiscount = renewalDiscount
	p.AutoRenewDefault = autoRenewDefault
	p.Description = strings.TrimSpace(description)
	p.UpdatedAt = time.Now()
	p.UpdatedBy = updatedBy // <-- ADD THIS

	p.AddEvent(NewPlanUpdatedEvent(p.ID, updatedBy))

	return nil
}

// Deactivate marks the plan as inactive.
func (p *Plan) Deactivate(reason string, updatedBy string) error {
	if !p.IsActive {
		return ErrPlanAlreadyDeactivated
	}
	now := time.Now()
	p.IsActive = false
	p.DeletedAt = &now
	p.DeletedBy = updatedBy
	p.UpdatedAt = now
	p.UpdatedBy = updatedBy
	p.AddEvent(NewPlanDeactivatedEvent(p.ID, reason, updatedBy))
	return nil
}

func (p *Plan) Restore(updatedBy string) error {
	if p.IsActive {
		return ErrPlanIsActive
	}
	now := time.Now()
	p.IsActive = true
	p.DeletedAt = nil
	p.DeletedBy = ""
	p.UpdatedAt = now
	p.UpdatedBy = updatedBy

	p.AddEvent(NewPlanRestoredEvent(p.ID, updatedBy))
	return nil
}

// AddEvent Domains' Event handling
func (p *Plan) AddEvent(event DomainEvent) {
	p.events = append(p.events, event)
}

// PullEvents returns all pending events and clears the internal list.
func (p *Plan) PullEvents() []DomainEvent {
	events := p.events
	p.events = []DomainEvent{}
	return events
}
