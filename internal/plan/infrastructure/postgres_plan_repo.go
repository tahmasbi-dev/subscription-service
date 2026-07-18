package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/plan/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type PlanRepository struct {
	queries *postgres.Queries
}

func NewPlanRepository(queries *postgres.Queries) *PlanRepository {
	return &PlanRepository{queries: queries}
}

func (p *PlanRepository) Save(ctx context.Context, tx pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
	var createdByID pgtype.UUID
	if err := createdByID.Scan(plan.CreatedBy); err != nil {
		return nil, domain.ErrInvalidUserID
	}
	createdBy := postgres.ToUUIDStr(createdByID)

	// preserve the domain events
	events := plan.PullEvents()

	qtx := p.queries.WithTx(tx)
	newPlan, err := qtx.CreatePlan(ctx, postgres.CreatePlanParams{
		Column1:          plan.ID,
		Title:            plan.Title,
		Type:             plan.Type.String(),
		PriceAmount:      plan.Price.Amount(),
		PriceCurrency:    plan.Price.Currency(),
		AllowedRoles:     plan.AllowedRoles,
		RenewalDiscount:  int32(plan.RenewalDiscount.Int()),
		AutoRenewDefault: plan.AutoRenewDefault,
		Description:      postgres.ToPgText(&plan.Description),
		IsActive:         plan.IsActive,
		CreatedAt:        postgres.ToPgTimestamptz(&plan.CreatedAt),
		CreatedBy:        postgres.ToPgText(&createdBy),
		UpdatedAt:        postgres.ToPgTimestamptz(&plan.UpdatedAt),
		UpdatedBy:        postgres.ToPgText(&plan.UpdatedBy),
		DeletedAt:        postgres.ToPgTimestamptz(plan.DeletedAt),
		DeletedBy:        postgres.ToPgText(&plan.DeletedBy),
	})
	if err != nil {
		return nil, p.mapError(err)
	}

	updatedPlan, err := p.ToDomain(newPlan)
	if err != nil {
		return nil, p.mapError(err)
	}

	// repopulate the events
	for _, event := range events {
		updatedPlan.AddEvent(event)
	}

	return updatedPlan, nil
}

func (p *PlanRepository) GetByID(ctx context.Context, id int64) (*domain.Plan, error) {
	plan, err := p.queries.GetPlanByID(ctx, id)
	if err != nil {
		return nil, p.mapError(err)
	}
	return p.ToDomain(plan)
}

func (p *PlanRepository) GetByTitle(ctx context.Context, title string) (*domain.Plan, error) {
	if title == "" {
		return nil, domain.ErrInvalidInput
	}
	plan, err := p.queries.GetPlanByTitle(ctx, title)
	if err != nil {
		return nil, p.mapError(err)
	}
	return p.ToDomain(plan)
}

func (p *PlanRepository) ListByRoles(ctx context.Context, roles []string) ([]*domain.Plan, error) {
	plans, err := p.queries.ListPlansByRoles(ctx, roles)
	if err != nil {
		return nil, p.mapError(err)
	}
	return p.ListToDomain(plans)
}

func (p *PlanRepository) ListAll(ctx context.Context) ([]*domain.Plan, error) {
	plans, err := p.queries.ListAllPlans(ctx)
	if err != nil {
		return nil, p.mapError(err)
	}
	return p.ListToDomain(plans)
}

func (p *PlanRepository) ExistsByTitle(ctx context.Context, title string) (bool, error) {
	ok, err := p.queries.ExistsPlanByTitle(ctx, title)
	if err != nil {
		return false, p.mapError(err)
	}
	return ok, nil
}

func (p *PlanRepository) Restore(ctx context.Context, id int64) error {
	rowsAffected, err := p.queries.RestorePlan(ctx, id)
	if err != nil {
		return p.mapError(err)
	}
	if rowsAffected == 0 {
		return domain.ErrPlanNotFound
	}
	return nil
}

func (p *PlanRepository) ToDomain(plan postgres.Plan) (*domain.Plan, error) {
	price, err := domain.NewMoney(plan.PriceAmount, plan.PriceCurrency)
	if err != nil {
		return nil, err
	}
	return &domain.Plan{
		ID:               plan.ID,
		Title:            plan.Title,
		Type:             domain.PlanType(plan.Type),
		Price:            price,
		AllowedRoles:     plan.AllowedRoles,
		RenewalDiscount:  domain.DiscountPercent(plan.RenewalDiscount),
		AutoRenewDefault: plan.AutoRenewDefault,
		Description:      postgres.FromPgText(plan.Description),
		IsActive:         plan.IsActive,
		CreatedAt:        *postgres.FromPgTimestamptz(plan.CreatedAt),
		CreatedBy:        postgres.FromPgText(plan.CreatedBy),
		UpdatedAt:        *postgres.FromPgTimestamptz(plan.UpdatedAt),
		UpdatedBy:        postgres.FromPgText(plan.UpdatedBy),
		DeletedAt:        postgres.FromPgTimestamptz(plan.DeletedAt),
		DeletedBy:        postgres.FromPgText(plan.DeletedBy),
	}, nil
}

func (p *PlanRepository) ListToDomain(plans []postgres.Plan) ([]*domain.Plan, error) {
	domainPlans := make([]*domain.Plan, 0, len(plans))
	for _, plan := range plans {
		domainPlan, err := p.ToDomain(plan)
		if err != nil {
			return nil, err
		}
		domainPlans = append(domainPlans, domainPlan)
	}
	return domainPlans, nil
}

func (p *PlanRepository) mapError(err error) error {
	mappedErr := postgres.Map(err)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.ErrPlanNotFound
	case errors.Is(mappedErr, postgres.ErrDuplicate):
		// The constraint name tells us which one
		// You can check the error message for "plan_title_unique"
		if matched, _ := regexp.MatchString("plan_title_unique", mappedErr.Error()); matched {
			return domain.ErrDuplicatePlanTitle
		}
		return fmt.Errorf("duplicate entry: %w", domain.ErrDuplicatePlanTitle)

	case errors.Is(mappedErr, postgres.ErrForeignKey):
		return fmt.Errorf("referenced entity not found: %w", domain.ErrPlanNotFound)

	case errors.Is(mappedErr, postgres.ErrNotNull):
		return fmt.Errorf("missing required field: %w", domain.ErrInvalidInput)

	case errors.Is(mappedErr, postgres.ErrCheck):
		return fmt.Errorf("invalid data: %w", domain.ErrInvalidPrice)

	case errors.Is(mappedErr, postgres.ErrDeadlock),
		errors.Is(mappedErr, postgres.ErrTimeout),
		errors.Is(mappedErr, postgres.ErrConnectionLost):
		return fmt.Errorf("database error, please retry: %w", mappedErr)

	default:
		return fmt.Errorf("database error: %w", mappedErr)
	}
}
