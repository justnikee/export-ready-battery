package repository

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/db"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestManufacturerWorkflowPostgres(t *testing.T) {
	r := modelTestRepository(t)
	ctx := context.Background()
	cfg := r.db.Pool.Config()
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.RuntimeParams["client_encoding"] = "UTF8"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	r = New(&db.DB{Pool: pool})
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	migrate := func(name string) {
		t.Helper()
		contents, err := os.ReadFile("../db/migrations/" + name + ".sql")
		require.NoError(t, err)
		exec(string(contents))
	}
	exec("ALTER TABLE batches DROP COLUMN model_revision_id")
	exec("ALTER TABLE passports ADD COLUMN product_type text DEFAULT 'BATTERY'")
	for _, name := range []string{"000002_create_batch_templates.up", "000022_add_template_market_region.up", "000053_add_batch_template_product_type.up", "000080_create_dgft_scheme_configs.up", "000081_create_dgft_claims.up", "000112_battery_model_revisions.up", "000115_batch_released_revision.up", "000115_batch_released_revision.down", "000115_batch_released_revision.up"} {
		migrate(name)
	}
	owner, other := uuid.New(), uuid.New()
	exec("INSERT INTO tenants (id) VALUES ($1),($2)", owner, other)
	template, err := r.CreateTemplate(ctx, owner, "Fixture", "", "", models.BatchSpec{Chemistry: "LFP"})
	require.NoError(t, err)
	templates, err := r.ListTemplates(ctx, other)
	require.NoError(t, err)
	require.Empty(t, templates)
	_, err = r.GetTemplate(ctx, template.ID, other)
	require.Error(t, err)
	require.Error(t, r.DeleteTemplate(ctx, template.ID, other))
	saved, err := r.GetTemplate(ctx, template.ID, owner)
	require.NoError(t, err)
	require.Equal(t, "LFP", saved.Specs.Chemistry)
	require.NoError(t, r.DeleteTemplate(ctx, template.ID, owner))
	claimID := uuid.New()
	claim := &models.DGFTClaim{ID: claimID.String(), TenantID: owner.String(), SchemeType: "RODTEP", Status: "DRAFT", ClaimPeriodStart: "2026-11-01", ClaimPeriodEnd: "2026-11-15", ExportValueINR: 1000, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(t, r.CreateDGFTClaim(ctx, claim))
	persisted, err := r.GetDGFTClaimByID(ctx, claimID, owner)
	require.NoError(t, err)
	require.NotNil(t, persisted.Documents)
	require.JSONEq(t, "[]", string(persisted.GeneratedFiles))
	require.NoError(t, r.UpdateDGFTClaim(ctx, persisted))
	model, rev, draft := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO battery_models(id,tenant_id,code,name) VALUES ($1,$2,'MX','Model')", model, owner)
	exec(`INSERT INTO battery_model_revisions(id,tenant_id,model_id,revision_number,released_at,released_by,specs)
        VALUES ($1,$2,$3,1,now(),$2,'{"chemistry":"LFP","capacity":"2","voltage":"12"}'),($4,$2,$3,2,NULL,NULL,'{}')`, rev, owner, model, draft)
	req := CreateBatchRequest{TenantID: other, ModelRevisionID: &rev, BatchName: "Fixture", ModelName: "Model"}
	_, err = r.CreateBatch(ctx, req)
	require.ErrorIs(t, err, ErrReleasedRevisionRequired)
	req.TenantID, req.ModelRevisionID = owner, &draft
	_, err = r.CreateBatch(ctx, req)
	require.ErrorIs(t, err, ErrReleasedRevisionRequired)
	req.ModelRevisionID = &rev
	batch, err := r.CreateBatch(ctx, req)
	require.NoError(t, err)
	got, err := r.GetBatch(ctx, batch.ID, owner)
	require.NoError(t, err)
	require.Equal(t, &rev, got.ModelRevisionID)
	revision, link, err := r.GetBatteryModelRevision(ctx, owner, rev)
	require.NoError(t, err)
	require.Equal(t, 1, revision.RevisionNumber)
	require.Equal(t, models.BatteryModelRevisionLink{ModelID: model, ModelName: "Model", RevisionID: rev, RevisionNumber: 1}, link)
	_, _, err = r.GetBatteryModelRevision(ctx, other, rev)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	exec("INSERT INTO batches (id,tenant_id,batch_name,model_revision_id,deleted_at) VALUES ($1,$2,'Deleted',$3,now())", uuid.New(), owner, rev)
	exec("INSERT INTO batches (id,tenant_id,batch_name) VALUES ($1,$2,'Legacy')", uuid.New(), owner)
	linked, err := r.ListBatteryModelRevisionBatches(ctx, owner, rev, 10, 0)
	require.NoError(t, err)
	require.Len(t, linked, 1)
	require.Equal(t, batch.ID, linked[0].ID)
	empty, err := r.ListBatteryModelRevisionBatches(ctx, owner, draft, 10, 0)
	require.NoError(t, err)
	require.Empty(t, empty)
	foreign, err := r.ListBatteryModelRevisionBatches(ctx, other, rev, 10, 0)
	require.NoError(t, err)
	require.Empty(t, foreign)

	pack := uuid.New()
	exec("INSERT INTO passports(uuid,batch_id,status,serial_number,manufacture_date,created_at) VALUES ($1,$2,'CREATED','TEST-1',now(),now())", pack, batch.ID)
	_, err = r.GetIssuedPassport(ctx, pack)
	require.Error(t, err)
	transition := models.TransitionPersistence{PassportID: pack, PreviousStatus: "CREATED", NewStatus: "ACTIVE", Event: &models.PassportEvent{ID: uuid.New(), PassportID: pack}}
	require.ErrorIs(t, r.ApplyLifecycleTransition(ctx, transition), models.ErrBatchActivationRequired)
	var events int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM passport_events WHERE passport_id=$1", pack).Scan(&events))
	require.Zero(t, events)
	_, err = r.ActivateBatchAtomic(ctx, batch.ID, owner, func(*models.Batch, *models.Tenant, []*ComponentTreeNode) (json.RawMessage, error) {
		return json.RawMessage(`{"version":2}`), nil
	})
	require.NoError(t, err)
	_, err = r.GetIssuedPassport(ctx, pack)
	require.NoError(t, err)
}
