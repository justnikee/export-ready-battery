package repository

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestWorkspaceBatchDraftLifecyclePostgres(t *testing.T) {
	repo := issuanceTestRepository(t)
	ctx := t.Context()
	migration, err := os.ReadFile("../db/migrations/000116_shared_batch_drafts.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	tenant, other, actor := uuid.New(), uuid.New(), uuid.New()
	if _, err := repo.db.Pool.Exec(ctx, `INSERT INTO tenants(id) VALUES ($1),($2)`, tenant, other); err != nil {
		t.Fatal(err)
	}
	initial := BatchWizardDraft{
		BatchWizardDraftRef: BatchWizardDraftRef{ID: uuid.New()},
		Data:                json.RawMessage(`{"batchName":"Workspace fixture"}`),
		Step:                1,
	}
	draft, err := repo.SaveBatchWizardDraft(ctx, tenant, initial)
	if err != nil || draft.Version != 1 {
		t.Fatalf("save initial draft: %+v %v", draft, err)
	}
	list, err := repo.ListBatchWizardDrafts(ctx, tenant, 20, 0)
	if err != nil || len(list) != 1 || list[0].Name != "Workspace fixture" || list[0].Step != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, err := repo.GetBatchWizardDraft(ctx, other, draft.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("foreign draft must be unavailable: %v", err)
	}
	if _, err := repo.SaveBatchWizardDraft(ctx, other, draft); !errors.Is(err, ErrBatchWizardDraftChanged) {
		t.Fatalf("foreign update must fail: %v", err)
	}
	draft.Step = 2
	saved, err := repo.SaveBatchWizardDraft(ctx, tenant, draft)
	if err != nil || saved.Version != 2 {
		t.Fatalf("save updated draft: %+v %v", saved, err)
	}
	if _, err := repo.SaveBatchWizardDraft(ctx, tenant, draft); !errors.Is(err, ErrBatchWizardDraftChanged) {
		t.Fatalf("stale update must fail: %v", err)
	}
	request := CreateBatchRequest{TenantID: tenant, BatchName: "Workspace fixture", WizardDraft: &saved.BatchWizardDraftRef}
	bad := request
	bad.CarbonFootprintResult = json.RawMessage("malformed")
	if _, err := repo.CreateBatch(ctx, bad); err == nil {
		t.Fatal("expected invalid batch data to fail")
	}
	if _, err := repo.GetBatchWizardDraft(ctx, tenant, draft.ID); err != nil {
		t.Fatalf("failed batch insert consumed the form: %v", err)
	}
	type result struct {
		batch *models.Batch
		err   error
	}
	results := make(chan result, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			batch, err := repo.CreateBatch(ctx, request)
			results <- result{batch, err}
		})
	}
	workers.Wait()
	close(results)
	var created *models.Batch
	var conflicts int
	for response := range results {
		if errors.Is(response.err, ErrBatchWizardDraftChanged) {
			conflicts++
		} else if response.err != nil {
			t.Fatal(response.err)
		} else {
			created = response.batch
		}
	}
	if created == nil || conflicts != 1 {
		t.Fatalf("expected one created batch and one conflict: %+v, %d", created, conflicts)
	}
	if _, err := repo.GetBatchWizardDraft(ctx, tenant, draft.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("submitted form must disappear: %v", err)
	}
	if _, err := repo.SaveBatchWizardDraft(ctx, tenant, initial); !errors.Is(err, ErrBatchWizardDraftChanged) {
		t.Fatalf("submitted form must not reappear on retry: %v", err)
	}
	if err := repo.DeclareBatchCertification(ctx, tenant, created.ID, actor, "AIS-156"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeclareBatchCertification(ctx, tenant, created.ID, actor, "AIS-038"); err != nil {
		t.Fatal(err)
	}
	updated, err := repo.GetBatch(ctx, created.ID, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Specs.Certifications) != 2 || len(updated.Specs.CertificationDeclarations) != 2 ||
		updated.Specs.CertificationDeclarations["AIS-156"].By != actor || updated.Specs.CertificationDeclarations["AIS-038"].At.IsZero() {
		t.Fatalf("missing saved declarations: %+v", updated.Specs)
	}
}
