package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/db"
	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/anvayalabs/battery-api/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTemplateWorkspaceIsolationPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenPostgres(t)
	for _, name := range []string{
		"000001_initial_schema.up.sql",
		"000002_create_batch_templates.up.sql",
		"000022_add_template_market_region.up.sql",
		"000032_add_bpan_v2.up.sql",
		"000035_add_morth_settings.up.sql",
		"000036_add_data_visibility_settings.up.sql",
		"000052_add_tenant_product_type.up.sql",
		"000053_add_batch_template_product_type.up.sql",
		"000054_create_tenant_product_profiles.up.sql",
		"000100_add_subscription_expiries.up.sql",
		"000101_add_bonus_seats.up.sql",
	} {
		migration, err := os.ReadFile(filepath.Join("..", "db", "migrations", name))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(migration))
		require.NoError(t, err, "%s", name)
	}
	workspaceA, workspaceB := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO tenants(id, company_name, email, password_hash, onboarding_completed)
		VALUES ($1,'Fixture A','workspace-a@example.test','unused fixture',true),
		       ($2,'Fixture B','workspace-b@example.test','unused fixture',true)`, workspaceA, workspaceB)
	require.NoError(t, err)

	h := &Handler{repo: repository.New(&db.DB{Pool: pool})}
	auth := services.NewAuthService("template-isolation-fixture", time.Hour, time.Hour)
	guard := middleware.NewAuth(auth)

	// Use the same auth, write, and onboarding wrappers as cmd/server.
	write := func(next http.HandlerFunc) http.Handler {
		return guard.Protect(middleware.RequireWrite(h.RequireOnboardingComplete(next)))
	}
	const templates = "/api/v1/templates"
	mux := http.NewServeMux()
	mux.Handle("POST "+templates, write(h.CreateTemplate))
	mux.Handle("GET "+templates, guard.Protect(http.HandlerFunc(h.ListTemplates)))
	mux.Handle("GET "+templates+"/{id}", guard.Protect(http.HandlerFunc(h.GetTemplate)))
	mux.Handle("DELETE "+templates+"/{id}", write(h.DeleteTemplate))

	token := func(workspace uuid.UUID, role string) string {
		t.Helper()
		access, err := auth.GenerateToken(workspace.String(), uuid.NewString(), "member@example.test", role, models.ProductTypeBattery)
		require.NoError(t, err)
		return access
	}
	ownerA, ownerB := token(workspaceA, middleware.RoleOwner), token(workspaceB, middleware.RoleOwner)
	viewerA := token(workspaceA, middleware.RoleViewer)
	request := func(method, path, access string, payload any, want int) *httptest.ResponseRecorder {
		t.Helper()
		var body []byte
		if payload != nil {
			var err error
			body, err = json.Marshal(payload)
			require.NoError(t, err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		require.Equal(t, want, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		return recorder
	}

	type response struct {
		Template  models.Template   `json:"template"`
		Templates []models.Template `json:"templates"`
	}
	decode := func(recorder *httptest.ResponseRecorder) response {
		t.Helper()
		var got response
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &got))
		return got
	}

	request(http.MethodGet, templates, "", nil, http.StatusUnauthorized)
	fixture := models.CreateTemplateRequest{TenantID: workspaceB, Name: "Shared label"}
	own := decode(request(http.MethodPost, templates, ownerA, fixture, http.StatusCreated)).Template
	require.Equal(t, workspaceA, own.TenantID)
	foreign := decode(request(http.MethodPost, templates, ownerB, fixture, http.StatusCreated)).Template
	require.Equal(t, workspaceB, foreign.TenantID)
	require.NotEqual(t, own.ID, foreign.ID)
	request(http.MethodPost, templates, ownerA, fixture, http.StatusConflict)

	listA := decode(request(http.MethodGet, templates+"?tenant_id="+workspaceB.String(), ownerA, nil, http.StatusOK)).Templates
	require.Len(t, listA, 1)
	require.Equal(t, own.ID, listA[0].ID)
	listB := decode(request(http.MethodGet, templates, ownerB, nil, http.StatusOK)).Templates
	require.Len(t, listB, 1)
	require.Equal(t, foreign.ID, listB[0].ID)

	ownPath, foreignPath := templates+"/"+own.ID.String(), templates+"/"+foreign.ID.String()
	request(http.MethodGet, ownPath, viewerA, nil, http.StatusOK)
	request(http.MethodPost, templates, viewerA, models.CreateTemplateRequest{Name: "Viewer write"}, http.StatusForbidden)
	request(http.MethodDelete, ownPath, viewerA, nil, http.StatusForbidden)
	request(http.MethodGet, foreignPath, ownerA, nil, http.StatusNotFound)
	request(http.MethodGet, ownPath, ownerB, nil, http.StatusNotFound)
	request(http.MethodDelete, foreignPath, ownerA, nil, http.StatusNotFound)
	request(http.MethodDelete, ownPath, ownerA, nil, http.StatusOK)
	request(http.MethodGet, ownPath, ownerA, nil, http.StatusNotFound)
	request(http.MethodGet, foreignPath, ownerB, nil, http.StatusOK)
}
