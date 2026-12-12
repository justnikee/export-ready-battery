package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBatchReadinessStages(t *testing.T) {
	repo := new(repository.MockRepository)
	h := newTestHandler(repo)
	tenant := validBillingTenant(uuid.New())
	batch := validBillingBatch(tenant.ID)
	batch.MarketRegion = models.MarketRegionEU
	revision, draftID := uuid.New(), uuid.New()
	repo.On("GetTenant", mock.Anything, tenant.ID).Return(tenant, nil)
	repo.On("GetBatteryModelRevision", mock.Anything, tenant.ID, revision).
		Return(models.BatteryModelRevision{}, models.BatteryModelRevisionLink{}, nil)
	repo.On("SaveBatchWizardDraft", mock.Anything, tenant.ID, mock.Anything).
		Return(repository.BatchWizardDraft{BatchWizardDraftRef: repository.BatchWizardDraftRef{ID: draftID, Version: 1}}, nil)
	repo.On("GetBatch", mock.Anything, batch.ID, tenant.ID).Return(batch, nil)
	repo.On("GetComponentTreeByBatch", mock.Anything, batch.ID, tenant.ID).Return(nil, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/batch-wizard-drafts/{id}", h.BatchWizardDrafts)
	mux.HandleFunc("POST /api/v1/batches", h.CreateBatch)
	mux.HandleFunc("POST /api/v1/batches/validate", h.ValidateBatchCreation)
	mux.HandleFunc("GET /api/v1/batches/{id}/compliance", h.GetBatchCompliance)
	mux.HandleFunc("POST /api/v1/batches/{id}/activate", h.ActivateBatch)
	evaluate := func(method, path, body string, status int) services.BatchReadiness {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, setAuthContext(req, tenant.ID, "synthetic@example.test", models.ProductTypeBattery))
		require.Equal(t, status, w.Code, w.Body.String())
		var response struct{ Readiness services.BatchReadiness }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		require.NotNil(t, response.Readiness.Issues)
		return response.Readiness
	}

	draft := evaluate(http.MethodPut, "/batch-wizard-drafts/"+draftID.String(), `{"data":{},"step":0,"version":0}`, 200)
	require.Equal(t, services.BatchReadinessDraft, draft.Stage)
	require.Equal(t, "ready", draft.Status)
	require.Empty(t, draft.Issues)

	createBody := `{"tenant_id":"` + tenant.ID.String() + `","model_revision_id":"` + revision.String() + `", "market_region":"EU","specs":{}}`
	preview := evaluate(http.MethodPost, "/batches/validate", createBody, 422)
	create := evaluate(http.MethodPost, "/batches", createBody, 422)
	require.Equal(t, preview, create)
	require.Equal(t, "blocked", create.Status)
	require.Equal(t, "creation", create.Stage)
	require.Contains(t, create.Issues, services.BatchReadinessIssue{
		RuleID: "creation.model_revision_id", Field: "model_revision_id", EditTarget: "batch", Severity: "ERROR", Status: "blocking",
		Message: repository.ErrReleasedRevisionRequired.Error(),
	})

	detail := evaluate(http.MethodGet, "/batches/"+batch.ID.String()+"/compliance", "", 200)
	write := evaluate(http.MethodPost, "/batches/"+batch.ID.String()+"/activate", "", 403)
	require.Equal(t, detail, write)
	require.Equal(t, "publication", write.Stage)
	require.Equal(t, "blocked", write.Status)
	repo.AssertNotCalled(t, "ActivateBatchAtomic", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}
