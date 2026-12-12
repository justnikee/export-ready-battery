package testutil

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This fixture starts a disposable PostgreSQL cluster in a private temporary
// directory. It never reads DATABASE_URL or connects to an existing database.
func OpenPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	var postgresBin string
	if output, err := exec.Command("pg_config", "--bindir").Output(); err == nil {
		dir := strings.TrimSpace(string(output))
		if filepath.IsAbs(dir) {
			postgresBin = dir
		}
	}
	postgresTool := func(name string) (string, error) {
		if postgresBin != "" {
			return exec.LookPath(filepath.Join(postgresBin, name))
		}
		return exec.LookPath(name)
	}
	// PostgreSQL on macOS requires a valid locale before it starts forking.
	// Keep the fixture's locale independent of the calling shell.
	postgresCommand := func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
		return cmd
	}
	initdb, err := postgresTool("initdb")
	if err != nil {
		if os.Getenv("PACKLEDGER_REQUIRE_POSTGRES") == "1" {
			t.Fatal("required PostgreSQL integration tests: initdb unavailable")
		}
		t.Skip("initdb unavailable: PostgreSQL integration tests require local PostgreSQL")
	}
	pgctl, err := postgresTool("pg_ctl")
	if err != nil {
		if os.Getenv("PACKLEDGER_REQUIRE_POSTGRES") == "1" {
			t.Fatal("required PostgreSQL integration tests: pg_ctl unavailable")
		}
		t.Skip("pg_ctl unavailable")
	}
	dir, err := os.MkdirTemp("", "anviora-pg-")
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "data")
	t.Cleanup(func() {
		if _, err := os.Stat(filepath.Join(data, "postmaster.pid")); err == nil {
			if out, stopErr := postgresCommand(pgctl, "-D", data, "-m", "fast", "-w", "stop").CombinedOutput(); stopErr != nil {
				t.Errorf("stop private postgres: %v %s; preserving %s", stopErr, out, dir)
				return
			}
		} else if !os.IsNotExist(err) {
			t.Errorf("check postgres process state: %v; preserving %s", err, dir)
			return
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove private postgres directory: %v", err)
		}
	})
	if out, err := postgresCommand(initdb, "-D", data, "-A", "trust", "-U", "postgres", "--no-locale").CombinedOutput(); err != nil {
		t.Fatalf("initdb: %v %s", err, out)
	}
	if out, err := postgresCommand(pgctl, "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", fmt.Sprintf("-F -k %s -h ''", dir), "-w", "start").CombinedOutput(); err != nil {
		log, _ := os.ReadFile(filepath.Join(dir, "postgres.log"))
		t.Fatalf("start private postgres: %v %s\n%s", err, out, log)
	}
	pool, err := pgxpool.New(context.Background(), fmt.Sprintf("host=%s user=postgres dbname=postgres sslmode=disable", dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
