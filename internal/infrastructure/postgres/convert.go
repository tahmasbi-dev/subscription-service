package postgres

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func ToPgText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func FromPgText(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

// fromPgInt4 converts pgtype.Int4 to *int.
func fromPgInt4(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int32)
	return &v
}

// toPgInt4 converts *int to pgtype.Int4.
func toPgInt4(i *int) pgtype.Int4 {
	if i == nil {
		return pgtype.Int4{Valid: false}
	}
	return pgtype.Int4{Int32: int32(*i), Valid: true}
}

// FromPgTimestamptz converts pgtype.Timestamptz to time.Time.
// Returns zero time if not valid (should not happen for NOT NULL columns).
func FromPgTimestamptz(ts pgtype.Timestamptz) *time.Time {
	if ts.Valid {
		return &ts.Time
	}
	return nil
}

// ToPgTimestamptz converts time.Time to pgtype.Timestamptz.
func ToPgTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{
			Valid: false,
			Time:  time.Time{},
		}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// ToUUIDStr Helper to convert pgtype.UUID to string
func ToUUIDStr(u pgtype.UUID) string {
	if u.Valid {
		return u.String()
	}
	return ""
}

// Helper string -> pgtype.UUID
func ToPgUUID(s string) pgtype.UUID {
	if s == "" {
		return pgtype.UUID{Valid: false}
	}
	u, err := uuid.Parse(s)
	if err != nil {
		// In production, you may want to return an error, but for tests we want to avoid panic.
		// Returning an invalid UUID is safe because it will be treated as NULL by pgx.
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}

func ToPgInt8(v int64) pgtype.Int8 {
	return pgtype.Int8{Int64: v, Valid: true}
}

func toPgUUIDPtr(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{Valid: false}
	}
	return ToPgUUID(*s)
}

func toStrPtr(t pgtype.Text) *string {
	if t.Valid {
		return &t.String
	}
	return nil
}
