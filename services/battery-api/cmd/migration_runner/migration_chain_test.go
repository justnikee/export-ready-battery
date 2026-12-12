//go:build migrationtest

package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/testutil"
)

// Run explicitly on a host with PostgreSQL and pgvector installed. The fixture
// owns its socket and database; an application's DATABASE_URL is never used.
func TestMigrationChain(t *testing.T) {
	t.Setenv("PACKLEDGER_REQUIRE_POSTGRES", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testutil.OpenPostgres(t)
	held, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	conn := held.Conn()

	var vectorAvailable bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'vector')").Scan(&vectorAvailable); err != nil {
		t.Fatal(err)
	}
	if !vectorAvailable {
		t.Fatal("pgvector is required for migration 000104 on this PostgreSQL installation")
	}

	files, err := discoverMigrationFiles(filepath.Join("..", "..", "internal", "db", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	up := filterMigrations(files, "up")
	if len(up) == 0 {
		t.Fatal("no up migrations found")
	}
	last := up[len(up)-1].Version
	// Build an older schema before applying later upgrades on the same database.
	const checkpoint = 103
	var older []migrationFile
	for _, file := range up {
		if file.Version <= checkpoint {
			older = append(older, file)
		}
	}
	if len(older) == 0 || older[len(older)-1].Version != checkpoint || last <= checkpoint {
		t.Fatalf("expected migration %d and at least one later version", checkpoint)
	}
	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		files   []migrationFile
		start   int
		want    int
		applied int
	}{
		{older, 0, checkpoint, len(older)},
		{files, checkpoint, last, len(up) - len(older)},
		{files, last, last, 0},
	} {
		applied, err := applyUpMigrations(ctx, conn, step.files, step.start)
		if err != nil {
			t.Fatal(err)
		}
		version, dirty, err := currentVersion(ctx, conn)
		if err != nil {
			t.Fatal(err)
		}
		if version != step.want || dirty || len(applied) != step.applied {
			t.Fatalf("starting at %d: version=%d dirty=%t applied=%d, want version=%d clean and applied=%d",
				step.start, version, dirty, len(applied), step.want, step.applied)
		}
	}

	var serverVersion, vectorVersion string
	if err := conn.QueryRow(ctx, "SELECT current_setting('server_version'), extversion FROM pg_extension WHERE extname = 'vector'").Scan(&serverVersion, &vectorVersion); err != nil {
		t.Fatalf("verify installed pgvector extension: %v", err)
	}
	t.Logf("PostgreSQL %s with pgvector %s: up to %06d, upgraded to %06d, and replayed", serverVersion, vectorVersion, checkpoint, last)
}
