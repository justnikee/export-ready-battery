//go:build migrationtest

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/db"
	"github.com/anvayalabs/battery-api/internal/handlers"
	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"
	"github.com/anvayalabs/battery-api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestPublicationIntegrityOnUpgradedSchema(t *testing.T) {
	t.Setenv("PACKLEDGER_REQUIRE_POSTGRES", "1")
	pool := testutil.OpenPostgres(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, query, args...)
		require.NoError(t, err)
	}

	files, err := discoverMigrationFiles(filepath.Join("..", "..", "internal", "db", "migrations"))
	require.NoError(t, err)
	held, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer held.Release()
	conn := held.Conn()
	require.NoError(t, ensureSchemaMigrationsTable(ctx, conn))
	const checkpoint = 103
	var earlier []migrationFile
	up := filterMigrations(files, "up")
	for _, migration := range up {
		if migration.Version <= checkpoint {
			earlier = append(earlier, migration)
		}
	}
	_, err = applyUpMigrations(ctx, conn, earlier, 0)
	require.NoError(t, err)

	tenant, otherTenant, batch, historicBatch, historicPassport := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO tenants(id, company_name, email, quota_balance, data_visibility)
		VALUES ($1, 'Original Manufacturer', 'factory@example.test', 1, '{"compliance_docs":"PUBLIC","battery_composition":"PUBLIC"}'),
		       ($2, 'Other Manufacturer', 'other@example.test', 7, '{}')`, tenant, otherTenant)
	const historicSnapshot = `{"snapshot_version":2,"batch_name":"Historical release","specs":{"capacity":"20 Ah"}}`
	exec(`INSERT INTO batches(id,tenant_id,batch_name,specs,status) VALUES ($1,$2,'Historical release','{"capacity":"21 Ah"}','ACTIVE')`, historicBatch, tenant)
	exec(`INSERT INTO passports(uuid,batch_id,serial_number,manufacture_date,batch_snapshot)
		VALUES ($1,$2,'HISTORICAL-01',CURRENT_DATE,$3::jsonb)`, historicPassport, historicBatch, historicSnapshot)
	var historicalBefore string
	require.NoError(t, pool.QueryRow(ctx, `SELECT batch_snapshot::text FROM passports WHERE uuid=$1`, historicPassport).Scan(&historicalBefore))
	const exportMigration = 117
	var beforeExportMigration, throughExportMigration []migrationFile
	for _, migration := range up {
		if migration.Version <= exportMigration {
			throughExportMigration = append(throughExportMigration, migration)
		}
		if migration.Version < exportMigration {
			beforeExportMigration = append(beforeExportMigration, migration)
		}
	}
	_, err = applyUpMigrations(ctx, conn, beforeExportMigration, checkpoint)
	require.NoError(t, err)

	existingJob := uuid.New()
	exec(`INSERT INTO export_jobs(id, tenant_id, batch_id, job_type, status, passport_count, requested_by, file_path, download_count)
		VALUES ($1,$2,$3,'CSV','COMPLETED',1,$2,'historical/export.csv',2)`, existingJob, tenant, historicBatch)
	_, err = applyUpMigrations(ctx, conn, throughExportMigration, exportMigration-1)
	require.NoError(t, err)
	current, dirty, err := currentVersion(ctx, conn)
	require.NoError(t, err)
	require.Equal(t, exportMigration, current)
	require.False(t, dirty)
	var existingType, existingStatus, existingPath string
	var existingDownloads int
	require.NoError(t, pool.QueryRow(ctx, `SELECT job_type::text, status::text, file_path, download_count FROM export_jobs WHERE id=$1`, existingJob).
		Scan(&existingType, &existingStatus, &existingPath, &existingDownloads))
	require.Equal(t, "CSV", existingType)
	require.Equal(t, "COMPLETED", existingStatus)
	require.Equal(t, "historical/export.csv", existingPath)
	require.Equal(t, 2, existingDownloads)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := repository.New(&db.DB{Pool: pool})
	const serial = "EU-DEMO-LFP-2026-00001"
	passport := &models.Passport{
		UUID: uuid.New(), BatchID: batch, SerialNumber: serial, ProductType: models.ProductTypeBattery,
		BatteryPassportID: "EU-PASSPORT-SYNTHETIC-01",
		ManufactureDate:   time.Now().UTC(), CreatedAt: time.Now().UTC(), Status: models.PassportStatusCreated,
	}
	passport.StateOfHealth, passport.LastSOHUpdateTimestamp = models.FactoryGateSoHFields(passport.CreatedAt)
	passports := []*models.Passport{passport}
	events, err := services.NewLifecycleService(repo).BuildLifecycleEvents(passports, models.PassportEventCreated, "synthetic-fixture", "SYSTEM", "INTERNAL")
	require.NoError(t, err)
	prepare := func(batch *models.Batch, tenant *models.Tenant, _ []*repository.ComponentTreeNode) (json.RawMessage, error) {
		return services.BuildBatchSnapshot(batch, tenant)
	}

	originalDocument := tenant.String() + "/batch-staging/doc/issued.pdf"
	exec(`INSERT INTO batches(id,tenant_id,batch_name,model_name,specs,status,market_region,declaration_of_conformity_path)
		VALUES ($1,$2,'Release Fixture','Released model','{"capacity":"28 Ah","chemistry":"LFP"}','DRAFT','EU',$3)`, batch, tenant, originalDocument)
	count, err := repo.InsertPassportsAtomic(ctx, batch, tenant, models.BatchStatusDraft, passports, events, prepare)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	exec(`UPDATE batches SET specs=jsonb_set(specs,'{capacity}','"30 Ah"') WHERE id=$1`, batch)
	_, err = repo.ActivateBatchAtomic(ctx, batch, otherTenant, prepare)
	require.ErrorIs(t, err, repository.ErrIssuanceChanged)

	storage := newPublicationTestStorage(t, log, originalDocument)
	passportHandler := handlers.New(&db.DB{Pool: pool}, "https://passports.example.test", "", "", "", nil, nil, "", handlers.WithStorageService(storage))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/passports/{uuid}", passportHandler.GetPassport)
	mux.HandleFunc("GET /api/v1/passports/{uuid}/document-url", passportHandler.GetPublicPassportDocumentURL)
	authService := services.NewAuthService("synthetic-workspace-secret", time.Hour, time.Hour)
	auth := middleware.NewAuth(authService)
	user, otherUser := uuid.New(), uuid.New()
	owner, err := authService.GenerateToken(tenant.String(), user.String(), "owner@example.test", "OWNER", models.ProductTypeBattery)
	require.NoError(t, err)
	otherOwner, err := authService.GenerateToken(otherTenant.String(), otherUser.String(), "other-owner@example.test", "OWNER", models.ProductTypeBattery)
	require.NoError(t, err)
	mux.Handle("GET /api/v1/passports/resolve", auth.Protect(http.HandlerFunc(passportHandler.ResolvePassport)))

	qr := services.NewQRService("https://passports.example.test")
	scan, err := url.Parse(qr.BuildQRPayload(passport.UUID, serial, &services.QRLabelContext{GTIN: "12345678901234"}))
	require.NoError(t, err)
	require.Equal(t, "/p/"+passport.UUID.String(), scan.Path)
	require.Equal(t, serial, scan.Query().Get("bpan"))
	publicPath := "/api/v1/passports/" + filepath.Base(scan.Path)
	documentPath := publicPath + "/document-url?type=doc"
	require.Equal(t, http.StatusNotFound, integrityRequest(mux, http.MethodGet, publicPath, "", "").Code)
	require.Equal(t, http.StatusNotFound, integrityRequest(mux, http.MethodGet, documentPath, "", "").Code)

	grant := repository.PaymentGrant{TenantID: tenant, PaymentID: "synthetic-publication-grant", PackageName: "Test credits", QuotaUnits: 5}
	type outcome struct {
		kind    string
		applied bool
		err     error
	}
	start := make(chan struct{})
	results := make(chan outcome, 4)
	for range 2 {
		go func() {
			<-start
			result, err := repo.ApplyPaymentGrant(ctx, grant)
			results <- outcome{"grant", result.Applied, err}
		}()
		go func() {
			<-start
			_, err := repo.ActivateBatchAtomic(ctx, batch, tenant, prepare)
			results <- outcome{"activation", err == nil, err}
		}()
	}
	close(start)
	applied := map[string]int{}
	conflicts := 0
	for range 4 {
		select {
		case result := <-results:
			if result.applied {
				applied[result.kind]++
			}
			if result.kind == "activation" && errors.Is(result.err, repository.ErrIssuanceChanged) {
				conflicts++
			} else {
				require.NoError(t, result.err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	require.Equal(t, map[string]int{"grant": 1, "activation": 1}, applied)
	require.Equal(t, 1, conflicts)
	var balance, grants, debits, packCount, otherBalance int
	var snapshot, genesisHash string
	require.NoError(t, pool.QueryRow(ctx, `SELECT quota_balance,
		(SELECT count(*) FROM transactions WHERE tenant_id=$1 AND payment_id=$3 AND quota_change=5),
		(SELECT count(*) FROM transactions WHERE tenant_id=$1 AND batch_id=$2 AND quota_change=-1),
		(SELECT count(*) FROM passports WHERE batch_id=$2),
		(SELECT quota_balance FROM tenants WHERE id=$4)
		FROM tenants WHERE id=$1`, tenant, batch, grant.PaymentID, otherTenant).Scan(&balance, &grants, &debits, &packCount, &otherBalance))
	require.Equal(t, []int{5, 1, 1, 1, 7}, []int{balance, grants, debits, packCount, otherBalance})
	require.NoError(t, pool.QueryRow(ctx, `SELECT p.batch_snapshot::text, e.hash FROM passports p
		JOIN passport_events e ON e.passport_id=p.uuid WHERE p.uuid=$1 AND e.event_type='CREATED'`, passport.UUID).Scan(&snapshot, &genesisHash))
	require.Equal(t, events[0].Hash, genesisHash)

	published := integrityRequest(mux, http.MethodGet, publicPath, "", "")
	require.Equal(t, http.StatusOK, published.Code, published.Body.String())
	var view models.PublicPassportView
	require.NoError(t, json.Unmarshal(published.Body.Bytes(), &view))
	require.Equal(t, passport.UUID, view.UUID)
	require.Equal(t, "EU-PASSPORT-SYNTHETIC-01", view.BatteryPassportID)
	require.Equal(t, models.AccessTierPublic, view.AccessTier)
	require.Equal(t, "30 Ah", view.Specs.Capacity)
	require.Equal(t, "Original Manufacturer", view.Tenant.CompanyName)
	document := integrityRequest(mux, http.MethodGet, documentPath, "", "")
	require.Equal(t, http.StatusOK, document.Code, document.Body.String())
	require.Equal(t, "private, no-store", document.Header().Get("Cache-Control"))
	require.Contains(t, document.Body.String(), originalDocument)

	// Synthetic live-row changes exercise read precedence. Normal production
	// callers must use the existing draft and publication write paths.
	exec(`UPDATE batches SET batch_name='Edited batch', model_name='Edited model',
		specs='{"capacity":"90 Ah"}', declaration_of_conformity_path='' WHERE id=$1`, batch)
	exec(`UPDATE tenants SET company_name='Edited manufacturer' WHERE id=$1`, tenant)
	afterEdit := integrityRequest(mux, http.MethodGet, publicPath, "", "")
	require.Equal(t, http.StatusOK, afterEdit.Code)
	require.JSONEq(t, published.Body.String(), afterEdit.Body.String())
	resigned := integrityRequest(mux, http.MethodGet, documentPath, "", "")
	require.Equal(t, http.StatusOK, resigned.Code)
	require.Contains(t, resigned.Body.String(), originalDocument)
	require.NotEqual(t, document.Body.String(), resigned.Body.String())

	exec(`UPDATE tenants SET data_visibility='{"compliance_docs":"REGULATOR","battery_composition":"PUBLIC"}' WHERE id=$1`, tenant)
	require.Equal(t, http.StatusNotFound, integrityRequest(mux, http.MethodGet, documentPath, "", "").Code)
	restricted := integrityRequest(mux, http.MethodGet, publicPath, "", "")
	require.Equal(t, http.StatusOK, restricted.Code)
	require.NotContains(t, restricted.Body.String(), originalDocument)
	resolvePath := "/api/v1/passports/resolve?q=" + passport.UUID.String()
	require.Equal(t, http.StatusOK, integrityRequest(mux, http.MethodGet, resolvePath, owner, "").Code)
	require.Equal(t, http.StatusNotFound, integrityRequest(mux, http.MethodGet, resolvePath, otherOwner, "").Code)
	rescan, err := url.Parse(qr.BuildQRPayload(passport.UUID, serial, &services.QRLabelContext{GTIN: "98765432101234", CarbonPerKWh: 65}))
	require.NoError(t, err)
	require.Equal(t, scan.Path, rescan.Path)

	var historicalAfter, finalSnapshot, finalHash string
	require.NoError(t, pool.QueryRow(ctx, `SELECT batch_snapshot::text FROM passports WHERE uuid=$1`, historicPassport).Scan(&historicalAfter))
	require.JSONEq(t, historicSnapshot, historicalAfter)
	require.Equal(t, historicalBefore, historicalAfter)
	historic := integrityRequest(mux, http.MethodGet, "/api/v1/passports/"+historicPassport.String(), "", "")
	require.Equal(t, http.StatusOK, historic.Code)
	var historicView models.PublicPassportView
	require.NoError(t, json.Unmarshal(historic.Body.Bytes(), &historicView))
	require.Equal(t, historicPassport, historicView.UUID)
	require.Equal(t, "20 Ah", historicView.Specs.Capacity)
	require.NotContains(t, historic.Body.String(), `"battery_passport_id"`)
	var historicalIDMissing bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT battery_passport_id IS NULL FROM passports WHERE uuid=$1`, historicPassport).Scan(&historicalIDMissing))
	require.True(t, historicalIDMissing)
	require.NoError(t, pool.QueryRow(ctx, `SELECT p.batch_snapshot::text, e.hash FROM passports p
		JOIN passport_events e ON e.passport_id=p.uuid WHERE p.uuid=$1 AND e.event_type='CREATED'`, passport.UUID).Scan(&finalSnapshot, &finalHash))
	require.Equal(t, snapshot, finalSnapshot)
	require.Equal(t, genesisHash, finalHash)

	exportFixture := publicationExportFixture{
		tenant: tenant, batch: batch, serial: serial, owner: owner, otherOwner: otherOwner, qr: qr,
	}
	t.Run("QR export survives service recreation with null tenant fields", func(t *testing.T) {
		verifyPersistentQRExport(t, ctx, pool, storage, auth, log, exportFixture)
	})
	t.Run("all six new types survive rollback and replay and render", func(t *testing.T) {
		exec(`UPDATE batches SET carbon_footprint_result='{"total_kg_co2e":180,"per_kwh_kg_co2e":65}' WHERE id=$1`, batch)
		verifyNewExportTypes(t, ctx, pool, conn, files, exportMigration, storage, auth, log, exportFixture)
	})
}

type publicationExportFixture struct {
	tenant, batch             uuid.UUID
	serial, owner, otherOwner string
	qr                        *services.QRService
}

func verifyPersistentQRExport(t *testing.T, ctx context.Context, pool *pgxpool.Pool, storage *services.StorageService, auth *middleware.Auth, log *slog.Logger, fixture publicationExportFixture) {
	t.Helper()
	newService := func(dbPool *pgxpool.Pool) *services.ExportJobService {
		repo := repository.New(&db.DB{Pool: dbPool})
		return services.NewExportJobService(dbPool, repo, storage, fixture.qr, nil, nil, nil, nil, log)
	}
	service := newService(pool)
	routes := publicationExportRoutes(auth, service, log)
	body := fmt.Sprintf(`{"batch_id":%q,"job_type":"QR_ZIP"}`, fixture.batch.String())
	require.Equal(t, http.StatusNotFound, integrityRequest(routes, http.MethodPost, "/api/v1/export-jobs", fixture.otherOwner, body).Code)
	created := integrityRequest(routes, http.MethodPost, "/api/v1/export-jobs", fixture.owner, body)
	require.Equal(t, http.StatusAccepted, created.Code, created.Body.String())
	var queued struct {
		Job handlers.ExportJobResponse `json:"job"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &queued))
	require.Equal(t, string(models.ExportJobStatusPending), queued.Job.Status)
	jobID := uuid.MustParse(queued.Job.ID)
	claims, err := service.ClaimExportJobs(ctx, 1)
	require.NoError(t, err)
	require.Len(t, claims, 1)
	require.Equal(t, jobID, claims[0].ID)
	require.NoError(t, service.ProcessJob(ctx, &claims[0]))
	readerPool, err := pgxpool.NewWithConfig(ctx, pool.Config())
	require.NoError(t, err)
	t.Cleanup(readerPool.Close)
	service = newService(readerPool)
	routes = publicationExportRoutes(auth, service, log)
	jobPath := "/api/v1/export-jobs/" + jobID.String()
	job, err := service.GetJobByID(ctx, jobID)
	require.NoError(t, err)
	require.NotNil(t, job)
	require.Equal(t, models.ExportJobStatusCompleted, job.Status)
	require.Equal(t, fixture.tenant, job.TenantID)
	require.NotNil(t, job.FilePath)
	require.True(t, strings.HasPrefix(*job.FilePath, fmt.Sprintf("%s/%s/%s/%s/", fixture.tenant, fixture.batch, jobID, claims[0].LeaseID)))
	require.NotNil(t, job.DownloadURL)
	require.NotNil(t, job.FileSizeBytes)
	require.Equal(t, http.StatusForbidden, integrityRequest(routes, http.MethodGet, jobPath, fixture.otherOwner, "").Code)
	require.Equal(t, http.StatusForbidden, integrityRequest(routes, http.MethodGet, jobPath+"/download", fixture.otherOwner, "").Code)

	_, err = pool.Exec(ctx, `UPDATE export_jobs SET expires_at=NOW()-INTERVAL '1 hour' WHERE id=$1`, jobID)
	require.NoError(t, err)
	download := integrityRequest(routes, http.MethodGet, jobPath+"/download", fixture.owner, "")
	require.Equal(t, http.StatusTemporaryRedirect, download.Code, download.Body.String())
	link := download.Header().Get("Location")
	require.NotEqual(t, *job.DownloadURL, link)
	downloadReq, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	require.NoError(t, err)
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(downloadReq)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	data, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, *job.FileSizeBytes, int64(len(data)))
	qrZIP, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	require.Len(t, qrZIP.File, 1)
	require.Equal(t, fixture.serial+".png", qrZIP.File[0].Name)
	image, err := qrZIP.File[0].Open()
	require.NoError(t, err)
	defer image.Close()
	_, err = png.Decode(image)
	require.NoError(t, err)
	job, err = service.GetJobByID(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, 1, job.DownloadCount)
	require.Equal(t, link, *job.DownloadURL)
	claims, err = service.ClaimExportJobs(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, claims)
}

func publicationExportRoutes(auth *middleware.Auth, service *services.ExportJobService, log *slog.Logger) *http.ServeMux {
	routes := http.NewServeMux()
	h := handlers.NewExportJobHandler(service, log)
	routes.Handle("POST /api/v1/export-jobs", auth.Protect(middleware.RequireWrite(http.HandlerFunc(h.CreateExportJob))))
	routes.Handle("GET /api/v1/export-jobs/{id}", auth.Protect(http.HandlerFunc(h.GetExportJob)))
	routes.Handle("GET /api/v1/export-jobs/{id}/download", auth.Protect(http.HandlerFunc(h.DownloadExportJob)))
	return routes
}

func verifyNewExportTypes(t *testing.T, ctx context.Context, pool *pgxpool.Pool, conn *pgx.Conn, migrations []migrationFile, version int, storage *services.StorageService, auth *middleware.Auth, log *slog.Logger, fixture publicationExportFixture) {
	t.Helper()
	service := services.NewExportJobService(
		pool, repository.New(&db.DB{Pool: pool}), storage, nil, nil, nil, nil, services.NewAuditExportService(pool), log,
	)
	routes := publicationExportRoutes(auth, service, log)
	formats := []struct {
		jobType models.ExportJobType
		prefix  string
	}{
		{models.ExportJobTypeDueDiligence, "%PDF-"},
		{models.ExportJobTypeComplianceDeclaration, "%PDF-"},
		{models.ExportJobTypeAuditCSV, "timestamp,serial_number,passport_id"},
		{models.ExportJobTypeAuditPDF, "%PDF-"},
		{models.ExportJobTypeEPCIS, "{"},
		{models.ExportJobTypePLIPacket, "PK\x03\x04"},
	}
	queued := make(map[uuid.UUID]models.ExportJobType, len(formats))
	prefixes := make(map[models.ExportJobType]string, len(formats))
	for _, format := range formats {
		jobType := format.jobType
		prefixes[jobType] = format.prefix
		t.Run("queue "+string(jobType), func(t *testing.T) {
			body := fmt.Sprintf(`{"batch_id":%q,"job_type":%q}`, fixture.batch.String(), jobType)
			response := integrityRequest(routes, http.MethodPost, "/api/v1/export-jobs", fixture.owner, body)
			require.Equal(t, http.StatusAccepted, response.Code, response.Body.String())
			var result struct {
				Job handlers.ExportJobResponse `json:"job"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
			require.Equal(t, string(jobType), result.Job.JobType)
			require.Equal(t, string(models.ExportJobStatusPending), result.Job.Status)
			jobID, err := uuid.Parse(result.Job.ID)
			require.NoError(t, err)
			queued[jobID] = jobType
		})
	}
	require.Len(t, queued, len(formats))

	rolledBack, err := applyDownMigration(ctx, conn, migrations, version)
	require.NoError(t, err)
	require.Equal(t, version, rolledBack.Version)
	current, dirty, err := currentVersion(ctx, conn)
	require.NoError(t, err)
	require.Equal(t, version-1, current)
	require.False(t, dirty)
	for jobID, jobType := range queued {
		job, err := service.GetJobByID(ctx, jobID)
		require.NoError(t, err)
		require.NotNil(t, job)
		require.Equal(t, jobType, job.JobType)
		require.Equal(t, fixture.tenant, job.TenantID)
		require.Equal(t, models.ExportJobStatusPending, job.Status)
	}

	_, err = applyUpMigrations(ctx, conn, migrations, current)
	require.NoError(t, err)
	claims, err := service.ClaimExportJobs(ctx, len(formats))
	require.NoError(t, err)
	require.Len(t, claims, len(formats))
	for _, claim := range claims {
		require.Equal(t, queued[claim.ID], claim.JobType)
		require.Equal(t, fixture.tenant, claim.TenantID)
		require.NotEqual(t, uuid.Nil, claim.LeaseID)
		t.Run("render "+string(claim.JobType), func(t *testing.T) {
			require.NoError(t, service.ProcessJob(ctx, &claim))
			job, err := service.GetJobByID(ctx, claim.ID)
			require.NoError(t, err)
			require.NotNil(t, job)
			require.Equal(t, models.ExportJobStatusCompleted, job.Status)
			require.NotNil(t, job.DownloadURL)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, *job.DownloadURL, nil)
			require.NoError(t, err)
			response, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, http.StatusOK, response.StatusCode)
			data, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.NotNil(t, job.FileSizeBytes)
			require.Len(t, data, int(*job.FileSizeBytes))
			require.True(t, bytes.HasPrefix(data, []byte(prefixes[claim.JobType])))
			if claim.JobType == models.ExportJobTypeAuditCSV {
				require.Contains(t, string(data), fixture.serial)
				require.Contains(t, string(data), models.PassportEventCreated)
			}
		})
	}
}

func integrityRequest(mux *http.ServeMux, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// The storage stub serves only the synthetic evidence and export objects. The API
// uses the real StorageService client and the stub stores uploads on local disk.
func newPublicationTestStorage(t *testing.T, log *slog.Logger, evidence string) *services.StorageService {
	t.Helper()
	root := t.TempDir()
	var issued atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const uploadPrefix = "/storage/v1/object/exports/"
		const signPrefix = "/storage/v1/object/sign/"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/exports":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, uploadPrefix):
			name, ok := localExportObject(root, strings.TrimPrefix(r.URL.Path, uploadPrefix))
			if !ok {
				http.NotFound(w, r)
				return
			}
			if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
				http.Error(w, "unable to create fixture directory", http.StatusInternalServerError)
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil || os.WriteFile(name, data, 0600) != nil {
				http.Error(w, "unable to write fixture", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, signPrefix):
			object := strings.TrimPrefix(r.URL.Path, signPrefix)
			if object != "compliance-docs/"+evidence {
				name, ok := localExportObject(root, strings.TrimPrefix(object, "exports/"))
				if !ok || !strings.HasPrefix(object, "exports/") {
					http.NotFound(w, r)
					return
				}
				if _, err := os.Stat(name); err != nil {
					http.NotFound(w, r)
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"signedURL": fmt.Sprintf("/object/sign/%s?version=%d", object, issued.Add(1))})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, signPrefix+"exports/") && r.URL.Query().Get("version") != "":
			name, ok := localExportObject(root, strings.TrimPrefix(r.URL.Path, signPrefix+"exports/"))
			if !ok {
				http.NotFound(w, r)
				return
			}
			data, err := os.ReadFile(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("SUPABASE_URL", server.URL)
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "synthetic-storage-key")
	t.Setenv("SUPABASE_EXPORTS_BUCKET", "exports")
	return services.NewStorageService(log)
}

func localExportObject(root, key string) (string, bool) {
	if !filepath.IsLocal(key) || key == "." {
		return "", false
	}
	return filepath.Join(root, key), true
}
