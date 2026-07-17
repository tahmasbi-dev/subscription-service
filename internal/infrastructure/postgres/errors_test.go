package postgres

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMap(t *testing.T) {
	tests := []struct {
		name     string
		input    error
		expected error
	}{
		{
			name: "unique violation",
			input: &pgconn.PgError{
				Code:           "23505",
				TableName:      "plan",
				ConstraintName: "plan_title_unique",
				Message:        "duplicate key",
			},
			expected: ErrDuplicate,
		},
		{
			name: "foreign key violation",
			input: &pgconn.PgError{
				Code:           "23503",
				TableName:      "subscription",
				ConstraintName: "subscription_plan_id_fkey",
			},
			expected: ErrForeignKey,
		},
		{
			name:     "nil error",
			input:    nil,
			expected: nil,
		},
		{
			name:     "non-PG error",
			input:    errors.New("some other error"),
			expected: ErrUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Map(tt.input)
			if tt.expected == nil {
				if got != nil {
					t.Errorf("expected nil, got %v", got)
				}
				return
			}
			if !errors.Is(got, tt.expected) {
				t.Errorf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}
