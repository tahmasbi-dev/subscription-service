package infrastructure

import (
	"context"
	"fmt"

	"subscription-service/internal/plan/domain"
)

// PlanReaderAdapter implements application.PlanReader using the plan repository.
type PlanReaderAdapter struct {
	planRepo domain.Repository // This is the plan domain repository
}

func (a *PlanReaderAdapter) GetByID(ctx context.Context, id int64) (*PlanView, error) {
	plan, err := a.planRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &PlanView{
		ID:               plan.ID,
		Title:            plan.Title,
		Type:             plan.Type.String(),
		PriceAmount:      plan.Price.Amount(),
		Currency:         plan.Price.Currency(),
		AllowedRoles:     plan.AllowedRoles,
		RenewalDiscount:  plan.RenewalDiscount.Int(),
		AutoRenewDefault: plan.AutoRenewDefault,
		Description:      plan.Description,
		IsActive:         plan.IsActive,
	}, nil
}

func NewPlanReaderAdapter(planRepo domain.Repository) *PlanReaderAdapter {
	return &PlanReaderAdapter{planRepo: planRepo}
}

func (a *PlanReaderAdapter) ListByRoles(ctx context.Context, roles []string) ([]*PlanView, error) {
	plans, err := a.planRepo.ListByRoles(ctx, roles)
	if err != nil {
		return nil, fmt.Errorf("failed to list plans by roles: %w", err)
	}

	views := make([]*PlanView, len(plans))
	for i, p := range plans {
		views[i] = &PlanView{
			ID:               p.ID,
			Title:            p.Title,
			Type:             p.Type.String(),
			PriceAmount:      p.Price.Amount(),
			Currency:         p.Price.Currency(),
			AllowedRoles:     p.AllowedRoles,
			RenewalDiscount:  p.RenewalDiscount.Int(),
			AutoRenewDefault: p.AutoRenewDefault,
			Description:      p.Description,
			IsActive:         p.IsActive,
		}
	}
	return views, nil
}

// PlanView is the DTO that the subscription context uses.
// This is NOT the plan domain entity – it's a read-only view.
type PlanView struct {
	ID               int64
	Title            string
	Type             string // "monthly" or "yearly"
	PriceAmount      int64
	Currency         string
	AllowedRoles     []string
	RenewalDiscount  int
	AutoRenewDefault bool
	Description      string
	IsActive         bool
}
