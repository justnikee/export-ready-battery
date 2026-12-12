package repository

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/db"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestReleaseEvidencePostgres(t *testing.T) {
	r := modelTestRepository(t)
	ctx := t.Context()
	cfg := r.db.Pool.Config()
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.RuntimeParams["client_encoding"] = "UTF8"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	r = New(&db.DB{Pool: pool})
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := r.db.Pool.Exec(ctx, query, args...)
		require.NoError(t, err)
	}
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile("../db/migrations/" + name + ".sql")
		require.NoError(t, err)
		exec(string(sql))
	}
	apply("000112_battery_model_revisions.up")
	apply("000113_component_lot_imports.up")
	apply("000114_release_evidence.up")
	apply("000114_release_evidence.down")
	apply("000114_release_evidence.up")

	tenant, outsider, actor := uuid.New(), uuid.New(), uuid.New()
	a, b, draft := uuid.New(), uuid.New(), uuid.New()
	a01, a02, a03, b01, b02 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO tenants(id) VALUES($1),($2)`, tenant, outsider)
	exec(`INSERT INTO batches(id,tenant_id,status) VALUES
		($1,$4,'ACTIVE'),($2,$4,'ACTIVE'),($3,$4,'DRAFT')`, a, b, draft, tenant)
	exec(`INSERT INTO passports(uuid,batch_id,serial_number) VALUES
		($1,$6,'A01'),($2,$6,'A02'),($3,$6,'A03'),($4,$7,'B01'),($5,$7,'B02')`, a01, a02, a03, b01, b02, a, b)
	first := models.ReleaseEvidenceRevision{
		ID: uuid.New(), BatchID: a, SourceSystem: "QA log", RecordRef: "QA-1",
		SourceRevision: "original", Reviewer: "Quality operator", Disposition: "Accepted",
		RecordedOn: "2026-11-25", Scope: "sampled_packs", SampleSerials: []string{"A01", "A02"},
		FileName: "first.pdf", FileSize: 42, FileSHA256: strings.Repeat("a", 64), ActorID: actor,
	}
	exec(`INSERT INTO release_evidence_revisions (id, tenant_id, batch_id, source_system, record_ref, revision,
		source_revision, disposition, reviewer, recorded_on, scope, file_name, file_size, file_sha256, actor_id)
		VALUES ($1,$2,$3,$4,$5,1,$6,$7,$8,$9::text::date,'sampled_packs',$10,$11,$12,$13)`,
		first.ID, tenant, a, first.SourceSystem, first.RecordRef, first.SourceRevision, first.Disposition,
		first.Reviewer, first.RecordedOn, first.FileName, first.FileSize, first.FileSHA256, actor)
	exec(`INSERT INTO release_evidence_sampled_packs(revision_id,batch_id,passport_id,serial_number)
		VALUES($1,$2,$3,'A01'),($1,$2,$4,'A02')`, first.ID, a, a01, a02)

	apply("000118_release_evidence_expiry.up")
	apply("000062_create_tenant_alerts.up")
	apply("000119_certificate_reviews_and_model_context.up")
	upgraded, err := r.ListReleaseEvidence(ctx, tenant, a, false, 26, 0)
	require.NoError(t, err)
	require.Len(t, upgraded, 1)
	require.Nil(t, upgraded[0].StatedExpiryOn)
	require.Equal(t, "unknown", upgraded[0].ExpiryStatus)
	require.Nil(t, upgraded[0].LatestRevalidation)

	review := models.ReleaseEvidenceRevalidation{
		ID: uuid.New(), ReviewerID: actor, Outcome: "matches_source", Reason: "Checked the original QA record",
	}
	_, err = r.AppendReleaseEvidenceRevalidation(ctx, outsider, a, first.ID, review)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	_, err = r.AppendReleaseEvidenceRevalidation(ctx, tenant, b, first.ID, review)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	saved, err := r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, first.ID, review)
	require.NoError(t, err)
	require.False(t, saved.ReviewedAt.IsZero())
	followUp := models.ReleaseEvidenceRevalidation{
		ID: uuid.New(), ReviewerID: uuid.New(), Outcome: "needs_follow_up", Reason: "Request the signed revision",
	}
	savedFollowUp, err := r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, first.ID, followUp)
	require.NoError(t, err)
	apply("000118_release_evidence_expiry.down")
	apply("000118_release_evidence_expiry.up")
	var count int
	require.NoError(t, r.db.Pool.QueryRow(ctx, "SELECT count(*) FROM release_evidence_revalidations WHERE revision_id = $1", first.ID).Scan(&count))
	require.Equal(t, 2, count)

	invalid := first
	invalid.ID = uuid.New()
	invalid.SampleSerials = []string{"A01", "B01"}
	require.ErrorIs(t, r.AppendReleaseEvidence(ctx, tenant, invalid, 1), ErrReleaseEvidenceSample)
	_, err = r.GetReleaseEvidenceDownload(ctx, tenant, invalid.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	require.ErrorIs(t, r.AppendReleaseEvidence(ctx, outsider, invalid, 1), pgx.ErrNoRows)

	next := first
	next.ID = uuid.New()
	next.SourceRevision = "corrected"
	next.FileName = "second.pdf"
	today := time.Now().UTC().Format(time.DateOnly)
	next.StatedExpiryOn = &today
	next.SampleSerials = []string{"A02"}
	require.NoError(t, r.AppendReleaseEvidence(ctx, tenant, next, 1))
	require.ErrorIs(t, r.AppendReleaseEvidence(ctx, tenant, next, 1), ErrReleaseEvidenceRevision)

	whole := first
	whole.ID = uuid.New()
	whole.BatchID = b
	whole.Scope = "batch"
	whole.SampleSerials = nil
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	whole.StatedExpiryOn = &yesterday
	require.NoError(t, r.AppendReleaseEvidence(ctx, tenant, whole, 0))

	list := func(id uuid.UUID, byPack bool) []models.ReleaseEvidenceRevision {
		t.Helper()
		items, err := r.ListReleaseEvidence(ctx, tenant, id, byPack, 26, 0)
		require.NoError(t, err)
		return items
	}
	history := list(a, false)
	require.Len(t, history, 2)
	require.Equal(t, next.ID, history[0].ID)
	require.True(t, history[0].Current)
	require.Equal(t, &today, history[0].StatedExpiryOn)
	require.Equal(t, "within_stated_expiry", history[0].ExpiryStatus)
	require.Nil(t, history[0].LatestRevalidation)
	require.Equal(t, savedFollowUp.ID, history[1].LatestRevalidation.ID)
	require.Equal(t, followUp.ReviewerID, history[1].LatestRevalidation.ReviewerID)
	require.Equal(t, followUp.Reason, history[1].LatestRevalidation.Reason)
	_, err = r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, first.ID, review)
	require.ErrorIs(t, err, ErrReleaseEvidenceRevision)
	require.Equal(t, []string{"A02"}, history[0].SampleSerials)
	require.Equal(t, []string{"A01", "A02"}, history[1].SampleSerials)
	historical := list(a01, true)
	require.Len(t, historical, 1)
	require.Equal(t, first.ID, historical[0].ID)
	require.False(t, historical[0].Current)
	require.Len(t, list(a02, true), 2)
	require.Empty(t, list(a03, true))
	for _, id := range []uuid.UUID{b01, b02} {
		result := list(id, true)
		require.Len(t, result, 1)
		require.Equal(t, whole.ID, result[0].ID)
		require.Equal(t, "expired", result[0].ExpiryStatus)
	}
	for _, byPack := range []bool{false, true} {
		subject := a
		if byPack {
			subject = a01
		}
		_, err = r.ListReleaseEvidence(ctx, outsider, subject, byPack, 26, 0)
		require.ErrorIs(t, err, pgx.ErrNoRows)
	}
	_, err = r.GetReleaseEvidenceDownload(ctx, outsider, first.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	download, err := r.GetReleaseEvidenceDownload(ctx, tenant, first.ID)
	require.NoError(t, err)
	require.Equal(t, first.FileName, download.FileName)
	require.Equal(t, first.FileSHA256, download.FileSHA256)

	whole.ID = uuid.New()
	whole.BatchID = draft
	require.NoError(t, r.AppendReleaseEvidence(ctx, tenant, whole, 0))
	_, err = r.DeleteEmptyDraftBatch(ctx, draft, tenant)
	require.ErrorIs(t, err, ErrBatchHasReleaseEvidence)

	t.Run("model release and revalidation", func(t *testing.T) {
		model, err := r.CreateBatteryModel(ctx, tenant, "QA-MODEL", "QA Model")
		require.NoError(t, err)
		_, revisions, _, err := r.GetBatteryModel(ctx, tenant, model.ID, 5, 0)
		require.NoError(t, err)
		require.Len(t, revisions, 1)
		initial := revisions[0]
		release := func(revision models.BatteryModelRevision) {
			t.Helper()
			exec(`UPDATE battery_model_revisions
				SET specs='{"chemistry":"LFP","voltage":"48 V","capacity":"50 Ah"}',
					released_at=now(), released_by=$2 WHERE id=$1`, revision.ID, actor)
		}
		release(initial)
		exec("UPDATE batches SET model_revision_id=$1 WHERE id=$2", initial.ID, a)
		current := func() models.ReleaseEvidenceRevision { return list(a02, true)[0] }
		require.True(t, current().ModelRevalidationRequired, "the existing evidence had no model at upload")

		newEvidence := next
		newEvidence.ID = uuid.New()
		require.NoError(t, r.AppendReleaseEvidence(ctx, tenant, newEvidence, 2))
		originalContext := current().CurrentModelContext
		require.Equal(t, initial.ID, *originalContext.LinkedRevisionID)
		require.False(t, current().ModelRevalidationRequired)
		future, err := r.CreateBatteryModelDraft(ctx, tenant, model.ID)
		require.NoError(t, err)
		require.False(t, current().ModelRevalidationRequired, "a draft is not a model release")

		unrelated, err := r.CreateBatteryModel(ctx, outsider, "QA-MODEL", "Separate Workspace")
		require.NoError(t, err)
		_, unrelatedRevisions, _, err := r.GetBatteryModel(ctx, outsider, unrelated.ID, 5, 0)
		require.NoError(t, err)
		release(unrelatedRevisions[0])
		require.False(t, current().ModelRevalidationRequired)
		release(future)
		require.True(t, current().ModelRevalidationRequired)
		require.Equal(t, initial.ID, *current().CurrentModelContext.LinkedRevisionID)
		require.Equal(t, future.ID, *current().CurrentModelContext.LatestRevisionID)

		review.ID, review.ModelContext = uuid.New(), originalContext
		_, err = r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, newEvidence.ID, review)
		require.ErrorIs(t, err, ErrEvidenceModelChanged)

		followUp.ID, followUp.ModelContext = uuid.New(), current().CurrentModelContext
		_, err = r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, newEvidence.ID, followUp)
		require.NoError(t, err)
		require.True(t, current().ModelRevalidationRequired, "a follow-up does not clear an unreviewed model change")
		review.ID, review.ModelContext = uuid.New(), current().CurrentModelContext
		_, err = r.AppendReleaseEvidenceRevalidation(ctx, tenant, a, newEvidence.ID, review)
		require.NoError(t, err)
		require.False(t, current().ModelRevalidationRequired)

		apply("000119_certificate_reviews_and_model_context.down")
		apply("000119_certificate_reviews_and_model_context.up")
		require.Equal(t, future.ID, *current().LatestRevalidation.ModelContext.LatestRevisionID)
		third, err := r.CreateBatteryModelDraft(ctx, tenant, model.ID)
		require.NoError(t, err)
		release(third)
		require.True(t, current().ModelRevalidationRequired)
		require.False(t, list(a01, true)[0].ModelRevalidationRequired, "historical evidence keeps its original review")
	})
}
