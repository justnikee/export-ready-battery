package tally

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type tallyGateRepository struct {
	repository.RepositoryInterface
	configTenant uuid.UUID
	importLog    *repository.TallyImportLog
}

func (r *tallyGateRepository) GetTallySyncConfig(_ context.Context, tenantID uuid.UUID) (*repository.TallySyncConfig, error) {
	r.configTenant = tenantID
	return &repository.TallySyncConfig{TenantID: tenantID, Enabled: false}, nil
}

func (r *tallyGateRepository) CreateTallyImportLog(_ context.Context, log *repository.TallyImportLog) error {
	r.importLog = log
	return nil
}

func TestScheduledTallySyncDisabledBeforeStartingTicker(t *testing.T) {
	// An interval of zero would panic if a ticker were constructed.
	StartSyncTicker(nil, 0, false)
}

func TestManualTallySyncRequiresDeploymentAndWorkspaceOptIn(t *testing.T) {
	tenantID := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/tally/sync-trigger", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.TenantIDKey, tenantID.String()))

	t.Run("deployment disabled before workspace lookup", func(t *testing.T) {
		repo := &tallyGateRepository{}
		resp := httptest.NewRecorder()
		NewSyncHandler(repo, false).TriggerSync(resp, req)
		require.Equal(t, http.StatusServiceUnavailable, resp.Code)
		require.Equal(t, uuid.Nil, repo.configTenant)
	})

	t.Run("workspace disabled", func(t *testing.T) {
		repo := &tallyGateRepository{}
		resp := httptest.NewRecorder()
		NewSyncHandler(repo, true).TriggerSync(resp, req)
		require.Equal(t, http.StatusConflict, resp.Code)
		require.Equal(t, tenantID, repo.configTenant)
	})
}

func TestTallyXMLFileImportUsesLocalData(t *testing.T) {
	tenantID := uuid.New()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "stock.xml")
	require.NoError(t, err)
	_, err = file.Write([]byte(sampleTallyXML))
	require.NoError(t, err)
	require.NoError(t, form.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/tally/import", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req = req.WithContext(context.WithValue(req.Context(), middleware.TenantIDKey, tenantID.String()))

	repo := &tallyGateRepository{}
	resp := httptest.NewRecorder()
	NewHandler(repo).Import(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)
	require.NotNil(t, repo.importLog)
	require.Equal(t, tenantID, repo.importLog.TenantID)
	require.Equal(t, "success", repo.importLog.Status)
	require.Equal(t, 1, repo.importLog.VouchersCount)
	require.Equal(t, 2, repo.importLog.StockItemsCount)
}
