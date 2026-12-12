package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrReleaseEvidenceRevision = errors.New("a newer evidence revision exists")
	ErrEvidenceModelChanged    = errors.New("the model revision changed; refresh the evidence before reviewing it")
	ErrReleaseEvidenceSample   = errors.New("each sampled serial must match exactly one pack in the batch")
)

// The batch alias b is always tenant-scoped by the surrounding query.
const releaseEvidenceModelContext = `
	SELECT jsonb_build_object(
		'linked_revision_id', linked.id, 'linked_revision_number', linked.revision_number,
		'latest_revision_id', latest.id, 'latest_revision_number', latest.revision_number
	)
	FROM (SELECT 1) context
	LEFT JOIN public.battery_model_revisions linked
		ON linked.tenant_id=b.tenant_id AND linked.id=b.model_revision_id
	LEFT JOIN LATERAL (
		SELECT r.id, r.revision_number
		FROM public.battery_model_revisions r
		WHERE r.tenant_id=b.tenant_id AND r.model_id=linked.model_id AND r.released_at IS NOT NULL
		ORDER BY r.revision_number DESC LIMIT 1
	) latest ON TRUE
`

// AppendReleaseEvidence writes metadata and exact pack links in one transaction.
func (r *Repository) AppendReleaseEvidence(ctx context.Context, tenantID uuid.UUID, evidence models.ReleaseEvidenceRevision, expected int) error {
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockBatchForWrite(ctx, tx, evidence.BatchID, tenantID); err != nil {
		return err
	}

	var latest int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(revision), 0) FROM public.release_evidence_revisions
		WHERE tenant_id=$1 AND batch_id=$2 AND source_system=$3 AND record_ref=$4
	`, tenantID, evidence.BatchID, evidence.SourceSystem, evidence.RecordRef).Scan(&latest); err != nil {
		return err
	}
	if latest != expected {
		return ErrReleaseEvidenceRevision
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.release_evidence_revisions (
			id, tenant_id, batch_id, source_system, record_ref, revision, source_revision,
			disposition, reviewer, recorded_on, scope, file_name, file_size, file_sha256, actor_id, stated_expiry_on, model_context
		)
		SELECT $1,b.tenant_id,b.id,$4,$5,$6,$7,$8,$9,$10::text::date,$11,$12,$13,$14,$15,$16::text::date,
			(`+releaseEvidenceModelContext+`)
		FROM public.batches b WHERE b.tenant_id=$2 AND b.id=$3
	`, evidence.ID, tenantID, evidence.BatchID, evidence.SourceSystem, evidence.RecordRef, latest+1,
		evidence.SourceRevision, evidence.Disposition, evidence.Reviewer, evidence.RecordedOn, evidence.Scope,
		evidence.FileName, evidence.FileSize, evidence.FileSHA256, evidence.ActorID, evidence.StatedExpiryOn); err != nil {
		return err
	}
	if evidence.Scope == "sampled_packs" {
		rows, err := tx.Exec(ctx, `
			INSERT INTO public.release_evidence_sampled_packs (revision_id, batch_id, passport_id, serial_number)
			SELECT $1, $2, (array_agg(p.uuid))[1], p.serial_number
			FROM public.passports AS p
			WHERE p.batch_id=$2 AND p.deleted_at IS NULL AND p.serial_number=ANY($3)
			GROUP BY p.serial_number HAVING COUNT(*)=1
		`, evidence.ID, evidence.BatchID, evidence.SampleSerials)
		if err != nil {
			return err
		}
		if len(evidence.SampleSerials) == 0 || rows.RowsAffected() != int64(len(evidence.SampleSerials)) {
			return ErrReleaseEvidenceSample
		}
	}
	return tx.Commit(ctx)
}

// ListReleaseEvidence verifies that the batch or pack belongs to the workspace,
// then lists the revisions applicable to that subject.
func (r *Repository) ListReleaseEvidence(ctx context.Context, tenantID, subjectID uuid.UUID, byPack bool, limit, offset int) ([]models.ReleaseEvidenceRevision, error) {
	batchID := subjectID
	var packID *uuid.UUID
	if byPack {
		packID = &subjectID
		if err := r.db.Pool.QueryRow(ctx, `
			SELECT b.id FROM public.passports p JOIN public.batches b ON b.id=p.batch_id
			WHERE p.uuid=$1 AND p.deleted_at IS NULL AND b.tenant_id=$2 AND b.deleted_at IS NULL
		`, subjectID, tenantID).Scan(&batchID); err != nil {
			return nil, err
		}
	} else if err := r.CheckReleaseEvidenceBatch(ctx, tenantID, batchID); err != nil {
		return nil, err
	}

	rows, err := r.db.Pool.Query(ctx, `
		SELECT e.id, e.batch_id, e.source_system, e.record_ref, e.revision,
			NOT EXISTS (
				SELECT 1 FROM public.release_evidence_revisions n WHERE n.tenant_id=e.tenant_id
					AND n.batch_id=e.batch_id AND n.source_system=e.source_system
					AND n.record_ref=e.record_ref AND n.revision>e.revision
			),
			e.source_revision, e.disposition, e.reviewer, to_char(e.recorded_on, 'YYYY-MM-DD'), e.scope,
			ARRAY(SELECT s.serial_number FROM public.release_evidence_sampled_packs s
				WHERE s.revision_id=e.id ORDER BY s.serial_number),
			e.file_name, e.file_size, e.actor_id, e.created_at,
			to_char(e.stated_expiry_on, 'YYYY-MM-DD'),
			CASE
				WHEN e.stated_expiry_on IS NULL THEN 'unknown'
				WHEN e.stated_expiry_on < (statement_timestamp() AT TIME ZONE 'UTC')::date THEN 'expired'
				ELSE 'within_stated_expiry'
			END,
			(SELECT jsonb_build_object('id', r.id, 'reviewer_id', r.reviewer_id, 'outcome', r.outcome,
				'reason', r.reason, 'reviewed_at', r.reviewed_at, 'model_context', r.model_context)
			 FROM public.release_evidence_revalidations r
			 WHERE r.tenant_id=e.tenant_id AND r.revision_id=e.id
			 ORDER BY r.reviewed_at DESC, r.id DESC LIMIT 1),
			e.model_context, (`+releaseEvidenceModelContext+`),
			(SELECT r.model_context FROM public.release_evidence_revalidations r
			 WHERE r.tenant_id=e.tenant_id AND r.revision_id=e.id
			    AND r.outcome='matches_source' AND r.model_context IS NOT NULL
			 ORDER BY r.reviewed_at DESC, r.id DESC LIMIT 1)
		FROM public.release_evidence_revisions e
		JOIN public.batches b ON b.id=e.batch_id AND b.tenant_id=e.tenant_id AND b.deleted_at IS NULL
		WHERE e.tenant_id=$1 AND e.batch_id=$2 AND ($3::uuid IS NULL OR e.scope='batch' OR EXISTS (
			SELECT 1 FROM public.release_evidence_sampled_packs s
			WHERE s.revision_id=e.id AND s.passport_id=$3
		))
		ORDER BY e.created_at DESC, e.id DESC
		LIMIT $4 OFFSET $5
	`, tenantID, batchID, packID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []models.ReleaseEvidenceRevision
	for rows.Next() {
		var item models.ReleaseEvidenceRevision
		var confirmedContext *models.ReleaseEvidenceModelContext
		if err := rows.Scan(&item.ID, &item.BatchID, &item.SourceSystem, &item.RecordRef, &item.Revision,
			&item.Current, &item.SourceRevision, &item.Disposition, &item.Reviewer, &item.RecordedOn, &item.Scope,
			&item.SampleSerials, &item.FileName, &item.FileSize, &item.ActorID, &item.CreatedAt,
			&item.StatedExpiryOn, &item.ExpiryStatus, &item.LatestRevalidation,
			&item.UploadedModelContext, &item.CurrentModelContext, &confirmedContext); err != nil {
			return nil, err
		}
		if item.LatestRevalidation != nil {
			item.LatestRevalidation.ReviewedAt = item.LatestRevalidation.ReviewedAt.UTC()
		}
		item.ModelRevalidationRequired = item.Current && requiresModelRevalidation(item, confirmedContext)
		items = append(items, item)
	}
	return items, rows.Err()
}

func sameEvidenceModelContext(a, b *models.ReleaseEvidenceModelContext) bool {
	if a == nil || b == nil {
		return a == b
	}
	return evidenceRevisionID(a.LinkedRevisionID) == evidenceRevisionID(b.LinkedRevisionID) &&
		evidenceRevisionID(a.LatestRevisionID) == evidenceRevisionID(b.LatestRevisionID)
}

func evidenceRevisionID(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func requiresModelRevalidation(item models.ReleaseEvidenceRevision, confirmedContext *models.ReleaseEvidenceModelContext) bool {
	current := item.CurrentModelContext
	if current == nil {
		return false
	}
	if confirmedContext != nil {
		return !sameEvidenceModelContext(confirmedContext, current)
	}
	if item.UploadedModelContext != nil && !sameEvidenceModelContext(item.UploadedModelContext, current) {
		return true
	}
	return evidenceRevisionID(current.LinkedRevisionID) != evidenceRevisionID(current.LatestRevisionID)
}

func (r *Repository) GetReleaseEvidenceDownload(ctx context.Context, tenantID, revisionID uuid.UUID) (models.ReleaseEvidenceRevision, error) {
	var item models.ReleaseEvidenceRevision
	err := r.db.Pool.QueryRow(ctx, `
		SELECT e.batch_id, e.file_name, e.file_size, e.file_sha256 FROM public.release_evidence_revisions e
		JOIN public.batches b ON b.id=e.batch_id AND b.tenant_id=e.tenant_id AND b.deleted_at IS NULL
		WHERE e.tenant_id=$1 AND e.id=$2
	`, tenantID, revisionID).Scan(&item.BatchID, &item.FileName, &item.FileSize, &item.FileSHA256)
	return item, err
}

func (r *Repository) CheckReleaseEvidenceBatch(ctx context.Context, tenantID, batchID uuid.UUID) error {
	var ownedID uuid.UUID
	return r.db.Pool.QueryRow(ctx, `
		SELECT id FROM public.batches WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL
	`, batchID, tenantID).Scan(&ownedID)
}

// AppendReleaseEvidenceRevalidation records a decision for a still-current revision.
// It uses the same batch lock as revision upload so a superseded PDF cannot be
// revalidated as the current version due to a concurrent upload.
func (r *Repository) AppendReleaseEvidenceRevalidation(ctx context.Context, tenantID, batchID, revisionID uuid.UUID, review models.ReleaseEvidenceRevalidation) (models.ReleaseEvidenceRevalidation, error) {
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return review, err
	}
	defer tx.Rollback(ctx)
	if err := lockBatchForWrite(ctx, tx, batchID, tenantID); err != nil {
		return review, err
	}

	var current bool
	var modelContext models.ReleaseEvidenceModelContext
	err = tx.QueryRow(ctx, `
		SELECT NOT EXISTS (
			SELECT 1 FROM public.release_evidence_revisions n WHERE n.tenant_id=e.tenant_id
				AND n.batch_id=e.batch_id AND n.source_system=e.source_system
				AND n.record_ref=e.record_ref AND n.revision>e.revision
		),
			(`+releaseEvidenceModelContext+`)
		FROM public.release_evidence_revisions e
		JOIN public.batches b ON b.tenant_id=e.tenant_id AND b.id=e.batch_id
		WHERE e.tenant_id=$1 AND e.batch_id=$2 AND e.id=$3
	`, tenantID, batchID, revisionID).Scan(&current, &modelContext)
	if err != nil {
		return review, err
	}
	if !current {
		return review, ErrReleaseEvidenceRevision
	}
	var modelContextJSON *string
	if review.ModelContext != nil {
		if !sameEvidenceModelContext(review.ModelContext, &modelContext) {
			return review, ErrEvidenceModelChanged
		}
		review.ModelContext = &modelContext
		data, err := json.Marshal(modelContext)
		if err != nil {
			return review, err
		}
		encoded := string(data)
		modelContextJSON = &encoded
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO public.release_evidence_revalidations (id, tenant_id, revision_id, reviewer_id, outcome, reason, model_context)
		VALUES ($1,$2,$3,$4,$5,$6,$7::text::jsonb) RETURNING reviewed_at
	`, review.ID, tenantID, revisionID, review.ReviewerID, review.Outcome, review.Reason, modelContextJSON).Scan(&review.ReviewedAt)
	if err != nil {
		return review, err
	}
	review.ReviewedAt = review.ReviewedAt.UTC()
	return review, tx.Commit(ctx)
}
