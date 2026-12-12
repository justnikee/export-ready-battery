package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrBatchWizardDraftChanged = errors.New("workspace draft changed or was submitted; reopen it from Batches")

type BatchWizardDraftRef struct {
	ID      uuid.UUID `json:"id"`
	Version int       `json:"version"`
}

type BatchWizardDraft struct {
	BatchWizardDraftRef
	Data      json.RawMessage `json:"data,omitempty"`
	Name      string          `json:"name,omitempty"`
	Step      int             `json:"step"`
	UpdatedAt time.Time       `json:"updated_at"`
}

func (r *Repository) ListBatchWizardDrafts(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]BatchWizardDraft, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT id, version, COALESCE(form_data->>'batchName',''), step, updated_at
		FROM public.batch_wizard_drafts WHERE tenant_id=$1 AND form_data IS NOT NULL
		ORDER BY updated_at DESC, id DESC LIMIT $2 OFFSET $3`, tenantID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BatchWizardDraft, error) {
		var d BatchWizardDraft
		err := row.Scan(&d.ID, &d.Version, &d.Name, &d.Step, &d.UpdatedAt)
		return d, err
	})
}

func (r *Repository) GetBatchWizardDraft(ctx context.Context, tenantID, id uuid.UUID) (BatchWizardDraft, error) {
	d := BatchWizardDraft{BatchWizardDraftRef: BatchWizardDraftRef{ID: id}}
	err := r.db.Pool.QueryRow(ctx, `SELECT form_data, step, version, updated_at FROM public.batch_wizard_drafts
		WHERE tenant_id=$1 AND id=$2 AND form_data IS NOT NULL`, tenantID, id).Scan(&d.Data, &d.Step, &d.Version, &d.UpdatedAt)
	return d, err
}

func (r *Repository) SaveBatchWizardDraft(ctx context.Context, tenantID uuid.UUID, d BatchWizardDraft) (BatchWizardDraft, error) {
	row := r.db.Pool.QueryRow(ctx, `WITH updated AS (
		UPDATE public.batch_wizard_drafts SET form_data=$3, step=$4, version=version+1, updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND version=$5 AND form_data IS NOT NULL
		RETURNING version, updated_at
	), inserted AS (
		INSERT INTO public.batch_wizard_drafts (tenant_id,id,form_data,step)
		SELECT $1,$2,$3,$4 WHERE $5=0
		ON CONFLICT (tenant_id,id) DO NOTHING RETURNING version, updated_at
	)
	SELECT version, updated_at FROM updated UNION ALL SELECT version, updated_at FROM inserted`,
		tenantID, d.ID, d.Data, d.Step, d.Version)
	if err := row.Scan(&d.Version, &d.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BatchWizardDraft{}, ErrBatchWizardDraftChanged
		}
		return BatchWizardDraft{}, err
	}
	return d, nil
}
