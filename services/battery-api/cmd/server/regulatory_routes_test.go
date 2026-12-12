package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/handlers"
	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRegulatorySourceManagementRequiresPlatformKey(t *testing.T) {
	// Invalid source input lets the production handlers prove authorization
	// succeeded without writing to a repository or starting ingestion.
	const operatorKey = "synthetic-platform-operator"
	auth := services.NewAuthService("synthetic-workspace-signing-key", time.Hour, time.Hour)
	ownerToken, err := auth.GenerateToken(uuid.NewString(), uuid.NewString(), "owner@example.test", "OWNER", models.ProductTypeBattery)
	require.NoError(t, err)
	adminToken, err := auth.GenerateToken(uuid.NewString(), uuid.NewString(), "admin@example.test", "ADMIN", models.ProductTypeBattery)
	require.NoError(t, err)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/regulatory/sources"},
		{http.MethodPut, "/api/v1/regulatory/sources/not-a-source-id"},
		{http.MethodPost, "/api/v1/regulatory/sources/not-a-source-id/fetch"},
	}
	access := []struct {
		name          string
		configuredKey string
		header        string
		tenantToken   string
		want          int
	}{
		{name: "no key", configuredKey: operatorKey, want: http.StatusUnauthorized},
		{name: "tenant owner", configuredKey: operatorKey, tenantToken: ownerToken, want: http.StatusUnauthorized},
		{name: "tenant admin", configuredKey: operatorKey, tenantToken: adminToken, want: http.StatusUnauthorized},
		{name: "wrong key", configuredKey: operatorKey, header: "synthetic-invalid-key", want: http.StatusUnauthorized},
		{name: "platform key", configuredKey: operatorKey, header: operatorKey, want: http.StatusBadRequest},
		{name: "key unset in deployment", header: operatorKey, want: http.StatusServiceUnavailable},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			for _, tc := range access {
				t.Run(tc.name, func(t *testing.T) {
					mux := http.NewServeMux()
					registerRegulatorySourceManagement(mux, middleware.NewAdminAPIKey(tc.configuredKey), &handlers.Handler{})

					req := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
					if tc.tenantToken != "" {
						req.Header.Set("Authorization", "Bearer "+tc.tenantToken)
					}
					req.Header.Set(middleware.AdminAPIKeyHeader, tc.header)
					resp := httptest.NewRecorder()
					mux.ServeHTTP(resp, req)
					require.Equal(t, tc.want, resp.Code)
				})
			}
		})
	}
}
