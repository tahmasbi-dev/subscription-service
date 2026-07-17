package domain

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Repository defines the persistence contract for Plan aggregates.
type Repository interface {
	Save(ctx context.Context, tx pgx.Tx, plan *Plan) (*Plan, error)
	GetByID(ctx context.Context, id int64) (*Plan, error)
	GetByTitle(ctx context.Context, title string) (*Plan, error)
	ListByRoles(ctx context.Context, roles []string) ([]*Plan, error)
	ListAll(ctx context.Context) ([]*Plan, error)
	ExistsByTitle(ctx context.Context, title string) (bool, error)
	Restore(ctx context.Context, id int64) error
}
