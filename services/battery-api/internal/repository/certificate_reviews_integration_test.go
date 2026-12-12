package repository

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCertificateReviewPolicyPostgres(t *testing.T) {
	r := modelTestRepository(t)
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := r.db.Pool.Exec(ctx, query, args...)
		require.NoError(t, err)
	}
	for _, file := range []string{
		"000062_create_tenant_alerts", "000113_component_lot_imports", "000114_release_evidence",
		"000118_release_evidence_expiry", "000119_certificate_reviews_and_model_context",
	} {
		sql, err := os.ReadFile("../db/migrations/" + file + ".up.sql")
		require.NoError(t, err)
		exec(string(sql))
	}

	tenant, other := uuid.New(), uuid.New()
	batch, draft, deleted := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO tenants(id) VALUES ($1),($2)", tenant, other)
	specs := `{"bis_certificate_issue_date":"2024-02-29","un38_3_test_date":"2024-03-07",
		"iec_62133_test_date":"2023-03-28","msds_issue_date":"2024-02-30"}`
	exec(`INSERT INTO batches(id,tenant_id,batch_name,status,specs,deleted_at) VALUES
		($1,$4,'Synthetic batch','ACTIVE',$5::text::jsonb,NULL),
		($2,$4,'Synthetic draft','DRAFT',$5::text::jsonb,NULL),
		($3,$4,'Soft deleted','ACTIVE',$5::text::jsonb,now())`, batch, draft, deleted, tenant, specs)

	reviews, err := r.ListBatchCertificateReviews(ctx, tenant, batch)
	require.NoError(t, err)
	require.Len(t, reviews, 4)
	reviewByType := make(map[string]models.CertificateReview)
	for _, review := range reviews {
		reviewByType[review.CertType] = review
	}
	require.Equal(t, "2026-02-28", *reviewByType["BIS IS 16046"].ReviewDueOn)
	require.Equal(t, "invalid", reviewByType["MSDS"].DateStatus)
	require.Nil(t, reviewByType["MSDS"].ReviewDueOn)
	foreign, err := r.ListBatchCertificateReviews(ctx, other, batch)
	require.NoError(t, err)
	require.Empty(t, foreign)

	// 23:00 on Feb 27 west of UTC is Feb 28 under the review policy.
	asOf := time.Date(2026, 2, 27, 23, 0, 0, 0, time.FixedZone("West", -8*60*60))
	day := asOf.UTC().Format(time.DateOnly)
	summary, err := r.certificateReviewSummary(ctx, tenant, models.ProductTypeBattery, day)
	require.NoError(t, err)
	require.Equal(t, []models.CertExpirySummary{
		{CertType: "BIS IS 16046", Expired: 1}, {CertType: "UN38.3", Expiring7d: 1},
		{CertType: "IEC 62133", Expiring30d: 1}, {CertType: "MSDS"},
	}, summary)
	details, err := r.certificateReviewDetails(ctx, tenant, models.ProductTypeBattery, day)
	require.NoError(t, err)
	require.Len(t, details, 3)
	require.Equal(t, []int{0, 7, 28}, []int{details[0].DaysLeft, details[1].DaysLeft, details[2].DaysLeft})
	for _, item := range details {
		require.Equal(t, batch, item.BatchID)
		require.Equal(t, *reviewByType[item.CertType].ReviewDueOn, item.ReviewDueOn)
	}

	var group sync.WaitGroup
	results := make(chan []*models.TenantAlert, 2)
	failures := make(chan error, 2)
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			alerts, err := r.CreateCertificateReviewAlerts(ctx, asOf, models.CertificateReviewWindowDays)
			results <- alerts
			failures <- err
		}()
	}
	group.Wait()
	close(results)
	close(failures)
	for failure := range failures {
		require.NoError(t, failure)
	}
	var created []*models.TenantAlert
	for alerts := range results {
		created = append(created, alerts...)
	}
	require.Len(t, created, 3)
	for _, detail := range details {
		found := false
		for _, alert := range created {
			if alert.Title == detail.CertType+" document review due" || alert.Title == detail.CertType+" document review due soon" {
				require.Contains(t, alert.Message, detail.ReviewDueOn)
				require.Equal(t, batch.String(), *alert.ResourceID)
				found = true
			}
		}
		require.True(t, found, detail.CertType)
	}
	repeated, err := r.CreateCertificateReviewAlerts(ctx, asOf.AddDate(0, 0, 15), models.CertificateReviewWindowDays)
	require.NoError(t, err)
	require.Empty(t, repeated)
	exec(`UPDATE batches SET specs=jsonb_set(specs, '{bis_certificate_issue_date}', '"2024-03-02"') WHERE id=$1`, batch)
	updated, err := r.CreateCertificateReviewAlerts(ctx, asOf, models.CertificateReviewWindowDays)
	require.NoError(t, err)
	require.Len(t, updated, 1)
	require.Contains(t, updated[0].Message, "2026-03-02")
}
