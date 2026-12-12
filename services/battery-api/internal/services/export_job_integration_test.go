package services

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/testutil"
	"github.com/google/uuid"
)

func TestExportClaimsPostgres(t *testing.T) {
	pool := testutil.OpenPostgres(t)
	ctx := context.Background()
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`CREATE TABLE tenants (id uuid PRIMARY KEY); CREATE TABLE batches (id uuid PRIMARY KEY)`)
	for _, migration := range []string{"000020_create_export_jobs.up.sql", "000110_export_job_leases.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "db", "migrations", migration))
		if err != nil {
			t.Fatal(err)
		}
		mustExec(string(sql))
	}
	id, tenantID, batchID := uuid.New(), uuid.New(), uuid.New()
	mustExec(`INSERT INTO tenants(id) VALUES ($1)`, tenantID)
	mustExec(`INSERT INTO batches(id) VALUES ($1)`, batchID)
	mustExec(`INSERT INTO export_jobs(id,tenant_id,batch_id,job_type,passport_count,requested_by)
		VALUES ($1,$2,$3,'CSV',1,$4)`, id, tenantID, batchID, uuid.New())
	service := &ExportJobService{db: pool}
	type claimResult struct {
		jobs []models.ExportJob
		err  error
	}
	var workers sync.WaitGroup
	results := make(chan claimResult, 2)
	for range 2 {
		workers.Go(func() {
			jobs, err := service.ClaimExportJobs(ctx, 1)
			results <- claimResult{jobs, err}
		})
	}
	workers.Wait()
	close(results)
	var claimed []models.ExportJob
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		claimed = append(claimed, result.jobs...)
	}
	if len(claimed) != 1 || claimed[0].LeaseID == uuid.Nil {
		t.Fatalf("expected one owned lease, got %+v", claimed)
	}
	first := claimed[0]
	mustExec(`UPDATE export_jobs SET lease_until = NOW() - INTERVAL '1 minute' WHERE id = $1`, id)
	second, err := service.ClaimExportJobs(ctx, 1)
	if err != nil || len(second) != 1 || second[0].LeaseID == first.LeaseID {
		t.Fatalf("expected a new lease after expiry, got %+v, %v", second, err)
	}
	if err := service.completeExportClaim(ctx, &first, "old.csv", 10, "old", time.Now()); err == nil {
		t.Fatal("previous worker was allowed to publish a stale result")
	}
	if err := service.completeExportClaim(ctx, &second[0], "new.csv", 10, "new", time.Now()); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := service.ClaimExportJobs(ctx, 1)
	if err != nil || len(reclaimed) != 0 {
		t.Fatalf("completed job was claimed again: %+v, %v", reclaimed, err)
	}
}
