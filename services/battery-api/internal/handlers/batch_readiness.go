package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/jackc/pgx/v5"
)

func (h *Handler) assessBatchCreation(ctx context.Context, req models.CreateBatchRequest, tenant *models.Tenant) (services.BatchCreationValidationResult, error) {
	validator := h.batchCreationValidator
	if validator == nil {
		validator = services.NewBatchCreationValidator(h.batchService, h.validationService, h.repo)
	}
	result := validator.Validate(ctx, req, tenant)
	if req.ModelRevisionID != nil {
		revision, _, err := h.repo.GetBatteryModelRevision(ctx, req.TenantID, *req.ModelRevisionID)
		switch {
		case errors.Is(err, pgx.ErrNoRows), err == nil && revision.ReleasedAt == nil:
			result.AddError("model_revision_id", repository.ErrReleasedRevisionRequired.Error())
		case err != nil:
			return result, err
		}
	}
	return result, nil
}

func (h *Handler) assessBatchPublication(batch *models.Batch, tenant *models.Tenant) services.ActivationComplianceResult {
	result := h.batchService.ValidateActivation(batch, tenant)
	if _, err := batchDocumentKey(tenant.ID, "doc", batch.DeclarationOfConformityPath); err != nil {
		result.AddError("batch.declaration_of_conformity_path", err.Error())
	}
	if _, err := batchDocumentKey(tenant.ID, "pli", batch.Specs.PLICertificateURL); err != nil {
		result.AddError("batch.specs.pli_certificate_url", err.Error())
	}
	return result
}

func creationDocumentKeys(req models.CreateBatchRequest) (doc, pli, field string, err error) {
	doc, err = batchDocumentKey(req.TenantID, "doc", req.DeclarationOfConformityPath)
	if err != nil {
		return "", "", "declaration_of_conformity_path", err
	}
	pli, err = batchDocumentKey(req.TenantID, "pli", req.PLICertificateURL)
	return doc, pli, "pli_certificate_url", err
}

func respondReadinessError(w http.ResponseWriter, code int, stage, field, message string) {
	readiness := services.NewBatchReadiness(stage)
	readiness.AddIssue(services.BatchReadinessIssue{Field: field, Severity: "ERROR", Message: message})
	respondJSON(w, code, map[string]any{"error": message, "readiness": readiness})
}
