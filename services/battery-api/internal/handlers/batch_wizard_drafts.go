package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (h *Handler) BatchWizardDrafts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	tenantID, err := parseTenantID(r)
	if err != nil {
		respondError(w, http.StatusUnauthorized, "Workspace authentication required")
		return
	}
	if r.PathValue("id") == "" {
		const pageSize = 20
		drafts, err := h.repo.ListBatchWizardDrafts(r.Context(), tenantID, pageSize+1, ParseQueryOffset(r))
		if err != nil {
			respondWizardDraftError(w, err)
			return
		}
		hasMore := len(drafts) > pageSize
		if hasMore {
			drafts = drafts[:pageSize]
		}
		respondJSON(w, http.StatusOK, map[string]any{"drafts": drafts, "has_more": hasMore})
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		respondError(w, http.StatusBadRequest, "Invalid workspace draft ID")
		return
	}
	if r.Method == http.MethodGet {
		draft, err := h.repo.GetBatchWizardDraft(r.Context(), tenantID, id)
		if err != nil {
			respondWizardDraftError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, draft)
		return
	}
	var body struct {
		Data    map[string]json.RawMessage `json:"data"`
		Step    *int                       `json:"step"`
		Version *int                       `json:"version"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := decoder.Decode(&body); err != nil || body.Data == nil || body.Step == nil || *body.Step < 0 || *body.Step > 2 || body.Version == nil || *body.Version < 0 {
		respondReadinessError(w, http.StatusBadRequest, services.BatchReadinessDraft, "draft", "Invalid workspace draft")
		return
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		respondReadinessError(w, http.StatusBadRequest, services.BatchReadinessDraft, "draft", "Invalid workspace draft")
		return
	}
	if raw, exists := body.Data["batchName"]; exists {
		var name string
		if json.Unmarshal(raw, &name) != nil || len([]rune(name)) > 200 {
			respondReadinessError(w, http.StatusBadRequest, services.BatchReadinessDraft, "batchName", "Invalid workspace draft name")
			return
		}
	}
	for field, kind := range map[string]string{"docUploadUrl": "doc", "uploadedFileUrl": "pli"} {
		raw, exists := body.Data[field]
		if !exists || string(raw) == "null" {
			continue
		}
		var ref string
		if json.Unmarshal(raw, &ref) != nil {
			respondReadinessError(w, http.StatusBadRequest, services.BatchReadinessDraft, field, "Invalid draft document")
			return
		}
		key, err := batchDocumentKey(tenantID, kind, ref)
		if err != nil {
			respondReadinessError(w, http.StatusBadRequest, services.BatchReadinessDraft, field, err.Error())
			return
		}
		body.Data[field], _ = json.Marshal(key)
	}
	data, err := json.Marshal(body.Data)
	if err != nil {
		respondWizardDraftError(w, err)
		return
	}
	draft, err := h.repo.SaveBatchWizardDraft(r.Context(), tenantID, repository.BatchWizardDraft{
		BatchWizardDraftRef: repository.BatchWizardDraftRef{ID: id, Version: *body.Version}, Data: data, Step: *body.Step,
	})
	if errors.Is(err, repository.ErrBatchWizardDraftChanged) {
		respondReadinessError(w, http.StatusConflict, services.BatchReadinessDraft, "version", err.Error())
		return
	}
	if err != nil {
		respondWizardDraftError(w, err)
		return
	}
	respondJSON(w, http.StatusOK, struct {
		repository.BatchWizardDraft
		Readiness services.BatchReadiness `json:"readiness"`
	}{draft, services.NewBatchReadiness(services.BatchReadinessDraft)})
}

func respondWizardDraftError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Workspace draft unavailable")
	case errors.Is(err, repository.ErrBatchWizardDraftChanged):
		respondError(w, http.StatusConflict, err.Error())
	default:
		slog.Error("Workspace draft operation failed", "error", err)
		respondError(w, http.StatusInternalServerError, "Could not access workspace draft")
	}
}
