# ADR 048 — Certificate review calendar and model changes

**Date** 2026-12-12

**Status** Accepted in the stabilization worktree

## Decision

- Use `public.certificate_review_schedule` for batch detail, scheduled/manual alerts, analytics summary, drill-down and action feed. The server uses UTC calendar dates. PostgreSQL clamps month-end additions. The review intervals are 24 months for BIS and UN38.3 and 36 months for IEC 62133 and MSDS. Missing dates have no schedule and invalid legacy dates can appear in batch detail without failing dashboards or alerts.
- Use the existing 30-day alert horizon for active, non-deleted batches. Analytics shows due and overdue together, days 1–7, and days 8–30. Store at most one alert per tenant, batch, certificate field and recorded date. A corrected date may create another reminder. Retain existing alert categories and analytics keys for client compatibility.
- A document review reminder is advisory. A stated expiry belongs to a private PDF revision and remains separate from reminder dates and registry verification. Preserve original batch model links, evidence revisions and issued passports.
- A release of a newer revision of the linked model flags current evidence for review. A changed batch link also invalidates a recorded upload or review context. Unreleased drafts and unrelated models have no effect. Use exact revision IDs, with tenant scoping and no inferred model link for historical data.
- Record both the original batch link and latest release on new uploads and model-aware revalidations. Confirmations cover that exact pair. An older confirmation or a follow-up does not clear a newer model flag. A review with a stale supplied pair returns 409. Legacy clients can still record PDF review decisions. They cannot clear a model-change flag without the reviewed model context.
- The down migration removes the calendar function when rolling back the app. It keeps review context and alert identities so a later upgrade preserves provenance and idempotency.

[Migration 000119](../../services/battery-api/internal/db/migrations/000119_certificate_reviews_and_model_context.up.sql) · [Evidence repository](../../services/battery-api/internal/repository/release_evidence.go)
