package testutil

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/file"
)

func SetupPostgres(t *testing.T) (*pgxpool.Pool, func()) {
	ctx := context.Background()

	// start container
	postgresContainer, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("quanta_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithEnv(map[string]string{
			"TZ": "UTC", // <-- Add this
		}),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second)),
	)
	require.NoError(t, err)

	// get connection string
	connStr, err := postgresContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	// run migrations using file source directly
	migrationsPath := findMigrationsPath()
	src, err := (&file.File{}).Open(migrationsPath)
	require.NoError(t, err)

	m, err := migrate.NewWithSourceInstance("file", src, connStr)
	require.NoError(t, err)

	testcontainers.WithLogger(log.New(io.Discard, "", 0))
	err = m.Up()
	require.NoError(t, err)

	// create connection pool
	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)

	cleanup := func() {
		pool.Close()
		if err = postgresContainer.Terminate(ctx); err != nil {
			t.Logf("failed to terminate container: %v", err)
		}
	}
	t.Cleanup(cleanup)

	return pool, cleanup
}

// findMigrationsPath walks up the directory tree to find the migrations' folder.
func findMigrationsPath() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		migrationsPath := filepath.Join(dir, "migrations")
		if _, err := os.Stat(migrationsPath); err == nil {
			return migrationsPath
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "migrations"
}
