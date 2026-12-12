-- Use one calendar policy for certificate review reminders and preserve the model context of evidence reviews.
CREATE OR REPLACE FUNCTION public.certificate_review_schedule(specs jsonb, as_of date)
RETURNS TABLE (
    field text, cert_type text, date_label text, review_months integer,
    date_status text, recorded_on date, review_due_on date, days_until_review integer
)
LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE
AS $$
DECLARE
    policy record;
    raw_date text;
BEGIN
    FOR policy IN SELECT * FROM (VALUES
        ('bis_certificate_issue_date', 'BIS IS 16046', 'Issue date', 24),
        ('un38_3_test_date', 'UN38.3', 'Test date', 24),
        ('iec_62133_test_date', 'IEC 62133', 'Test date', 36),
        ('msds_issue_date', 'MSDS', 'Issue date', 36)
    ) AS policies(field, cert_type, date_label, review_months)
    LOOP
        field := policy.field;
        cert_type := policy.cert_type;
        date_label := policy.date_label;
        review_months := policy.review_months;
        raw_date := btrim(specs ->> field);
        recorded_on := NULL;
        review_due_on := NULL;
        days_until_review := NULL;
        date_status := 'missing';
        IF coalesce(raw_date, '') <> '' THEN
            date_status := 'invalid';
            IF raw_date ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' THEN
                BEGIN
                    recorded_on := raw_date::date;
                    review_due_on := (recorded_on + make_interval(months => review_months))::date;
                    days_until_review := review_due_on - as_of;
                    date_status := 'recorded';
                EXCEPTION WHEN datetime_field_overflow OR invalid_datetime_format THEN
                    recorded_on := NULL;
                END;
            END IF;
        END IF;
        RETURN NEXT;
    END LOOP;
END
$$;

ALTER TABLE public.tenant_alerts
    ADD COLUMN IF NOT EXISTS certificate_review_key text;
CREATE UNIQUE INDEX IF NOT EXISTS tenant_alerts_certificate_review_key_idx
    ON public.tenant_alerts (tenant_id, certificate_review_key);

ALTER TABLE public.release_evidence_revisions
    ADD COLUMN IF NOT EXISTS model_context jsonb CHECK (jsonb_typeof(model_context) = 'object');
ALTER TABLE public.release_evidence_revalidations
    ADD COLUMN IF NOT EXISTS model_context jsonb CHECK (jsonb_typeof(model_context) = 'object');
