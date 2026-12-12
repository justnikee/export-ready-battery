package models

import (
	"time"

	"github.com/google/uuid"
)

type ReleaseEvidenceRevision struct {
	ID                        uuid.UUID                    `json:"id"`
	BatchID                   uuid.UUID                    `json:"batch_id"`
	SourceSystem              string                       `json:"source_system"`
	RecordRef                 string                       `json:"record_ref"`
	Revision                  int                          `json:"revision"`
	Current                   bool                         `json:"current"`
	SourceRevision            string                       `json:"source_revision"`
	Disposition               string                       `json:"disposition"`
	Reviewer                  string                       `json:"reviewer"`
	StatedExpiryOn            *string                      `json:"stated_expiry_on"`
	ExpiryStatus              string                       `json:"expiry_status"`
	CurrentModelContext       *ReleaseEvidenceModelContext `json:"current_model_context"`
	UploadedModelContext      *ReleaseEvidenceModelContext `json:"uploaded_model_context"`
	ModelRevalidationRequired bool                         `json:"model_revalidation_required"`
	LatestRevalidation        *ReleaseEvidenceRevalidation `json:"latest_revalidation"`
	RecordedOn                string                       `json:"recorded_on"`
	Scope                     string                       `json:"scope"`
	SampleSerials             []string                     `json:"sample_serials"`
	FileName                  string                       `json:"file_name"`
	FileSize                  int                          `json:"file_size"`
	FileSHA256                string                       `json:"-"`
	ActorID                   uuid.UUID                    `json:"actor_id"`
	CreatedAt                 time.Time                    `json:"created_at"`
}

type ReleaseEvidenceRevalidation struct {
	ID           uuid.UUID                    `json:"id"`
	ReviewerID   uuid.UUID                    `json:"reviewer_id"`
	Outcome      string                       `json:"outcome"`
	Reason       string                       `json:"reason"`
	ModelContext *ReleaseEvidenceModelContext `json:"model_context"`
	ReviewedAt   time.Time                    `json:"reviewed_at"`
}

// ReleaseEvidenceModelContext preserves the exact batch link and the latest
// released revision of the same model at the time of the operation.
type ReleaseEvidenceModelContext struct {
	LinkedRevisionID     *uuid.UUID `json:"linked_revision_id"`
	LinkedRevisionNumber *int       `json:"linked_revision_number"`
	LatestRevisionID     *uuid.UUID `json:"latest_revision_id"`
	LatestRevisionNumber *int       `json:"latest_revision_number"`
}
