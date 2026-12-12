package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/db"
	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/anvayalabs/battery-api/internal/testutil"
	"github.com/google/uuid"
)

func TestSupplierReviewPostgres(t *testing.T) {
	pool := testutil.OpenPostgres(t)
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE tenants (id uuid PRIMARY KEY);
		CREATE TABLE batches (id uuid PRIMARY KEY);
		CREATE TABLE components (id uuid PRIMARY KEY);
		CREATE TABLE team_members (tenant_id uuid, user_id uuid, role text, status text);`)
	for _, migration := range []string{"000082_create_suppliers.up.sql", "000083_create_supplier_documents.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "db", "migrations", migration))
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}

	tenant, otherTenant, reviewer, viewer := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	supplier, otherSupplier := uuid.New(), uuid.New()
	ownDoc, foreignDoc, mismatchedDoc := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO tenants(id) VALUES ($1), ($2)`, tenant, otherTenant)
	exec(`INSERT INTO team_members VALUES ($1,$2,'MEMBER','ACTIVE'), ($1,$3,'VIEWER','ACTIVE')`, tenant, reviewer, viewer)
	exec(`INSERT INTO suppliers(id,tenant_id,email,company_name,status) VALUES
		($1,$2,'own@example.test','Own supplier','active'), ($3,$4,'other@example.test','Other supplier','active')`, supplier, tenant, otherSupplier, otherTenant)
	exec(`INSERT INTO supplier_documents(id,tenant_id,supplier_id,doc_type,file_url) VALUES
		($1,$2,$3,'coc','fixture'), ($4,$5,$6,'coc','fixture'), ($7,$2,$6,'coc','fixture')`,
		ownDoc, tenant, supplier, foreignDoc, otherTenant, otherSupplier, mismatchedDoc)

	repo := repository.New(&db.DB{Pool: pool})
	h := &Handler{repo: repo}
	auth := services.NewAuthService("supplier-review-integration-test", time.Hour, time.Hour)
	guard := middleware.NewAuth(auth)
	mux := http.NewServeMux()
	mux.Handle("PUT /api/v1/supplier-documents/{id}/status", guard.ProtectWorkspace(middleware.RequireWrite(http.HandlerFunc(h.ReviewSupplierDocument)), repo.GetActiveMembershipRole))
	review := func(document, actor uuid.UUID, want int) {
		t.Helper()
		// An older admin claim must still respect the current workspace role.
		token, err := auth.GenerateToken(tenant.String(), actor.String(), "reviewer@example.test", "ADMIN", models.ProductTypeBattery)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, "/api/v1/supplier-documents/"+document.String()+"/status", strings.NewReader(`{"status":"approved","reviewer_notes":"Reviewed"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("review returned %d, want %d: %s", res.Code, want, res.Body.String())
		}
	}
	assertStatus := func(doc uuid.UUID, wantStatus string, wantReviewer uuid.UUID) {
		t.Helper()
		var status, notes string
		var actor uuid.UUID
		var reviewedAt *time.Time
		if err := pool.QueryRow(ctx, `SELECT status, COALESCE(reviewer_notes,''),
			COALESCE(reviewed_by,'00000000-0000-0000-0000-000000000000'), reviewed_at
			FROM supplier_documents WHERE id=$1`, doc).Scan(&status, &notes, &actor, &reviewedAt); err != nil {
			t.Fatal(err)
		}
		if status != wantStatus || actor != wantReviewer || (reviewedAt != nil) != (wantReviewer != uuid.Nil) {
			t.Fatalf("unexpected stored review: status=%s reviewer=%s timestamp=%v", status, actor, reviewedAt)
		}
		if (wantReviewer == uuid.Nil && notes != "") || (wantReviewer != uuid.Nil && notes != "Reviewed") {
			t.Fatalf("unexpected stored notes: %q", notes)
		}
	}

	review(ownDoc, viewer, http.StatusForbidden)
	assertStatus(ownDoc, "pending", uuid.Nil)
	review(foreignDoc, reviewer, http.StatusNotFound)
	assertStatus(foreignDoc, "pending", uuid.Nil)
	review(mismatchedDoc, reviewer, http.StatusNotFound)
	assertStatus(mismatchedDoc, "pending", uuid.Nil)
	review(uuid.New(), reviewer, http.StatusNotFound)
	review(ownDoc, reviewer, http.StatusOK)
	assertStatus(ownDoc, "approved", reviewer)
}
