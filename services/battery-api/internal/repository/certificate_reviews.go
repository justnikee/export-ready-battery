package repository

import (
	"context"
	"time"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) ListBatchCertificateReviews(ctx context.Context, tenantID, batchID uuid.UUID) ([]models.CertificateReview, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT review.field, review.cert_type, review.date_label, review.review_months, review.date_status,
			to_char(review.recorded_on, 'YYYY-MM-DD'), to_char(review.review_due_on, 'YYYY-MM-DD'),
			review.days_until_review
		FROM public.batches b
		CROSS JOIN LATERAL public.certificate_review_schedule(b.specs, $3::text::date) review
		WHERE b.tenant_id=$1 AND b.id=$2 AND b.deleted_at IS NULL AND review.date_status <> 'missing'
	`, tenantID, batchID, time.Now().UTC().Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.CertificateReview, error) {
		var review models.CertificateReview
		err := row.Scan(&review.Field, &review.CertType, &review.DateLabel, &review.ReviewMonths, &review.DateStatus,
			&review.RecordedOn, &review.ReviewDueOn, &review.DaysUntilReview)
		return review, err
	})
}

// CreateCertificateReviewAlerts returns only newly inserted alerts so concurrent
// runs and later scans cannot resend the same recorded-date reminder.
func (r *Repository) CreateCertificateReviewAlerts(ctx context.Context, asOf time.Time, windowDays int) ([]*models.TenantAlert, error) {
	rows, err := r.db.Pool.Query(ctx, `
		INSERT INTO public.tenant_alerts (
			tenant_id, alert_type, severity, title, message, resource_type, resource_id, created_at, certificate_review_key
		)
		SELECT b.tenant_id, 'CERTIFICATE_EXPIRY', 'WARNING',
			review.cert_type || CASE WHEN review.days_until_review <= 0 THEN ' document review due' ELSE ' document review due soon' END,
			format('Batch %s — review %s by %s based on its recorded date (%s). Check the source document for any stated expiry.',
				b.batch_name, review.cert_type, to_char(review.review_due_on, 'YYYY-MM-DD'), to_char(review.recorded_on, 'YYYY-MM-DD')),
			'BATCH', b.id, $3,
			b.id::text || '/' || review.field || '/' || to_char(review.recorded_on, 'YYYY-MM-DD')
		FROM public.batches b
		CROSS JOIN LATERAL public.certificate_review_schedule(b.specs, $1::text::date) review
		WHERE b.status='ACTIVE' AND b.deleted_at IS NULL AND review.days_until_review <= $2
		ORDER BY b.tenant_id, b.id, review.field
		ON CONFLICT (tenant_id, certificate_review_key) DO NOTHING
		RETURNING id::text, tenant_id::text, alert_type, severity, title, message,
			resource_type, resource_id::text, read_at, emailed_at, created_at
	`, asOf.UTC().Format(time.DateOnly), windowDays, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAlerts(rows)
}
