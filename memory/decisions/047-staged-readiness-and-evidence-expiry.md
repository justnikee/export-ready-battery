# ADR 047 — Staged readiness and release evidence expiry

**Date** 2026-12-12

**Status** Accepted in the stabilization worktree

## Decision

- Draft saves report whether the workspace can store the partial form. Creation preview and submission use the same creation checks. Publication preview, the saved-batch checklist and activation use the same publication assessment. The database transaction repeats the publication checks against the locked batch, tenant and component tree before it can charge or publish.
- The response includes a stage, status and array of issues with field-based rule IDs, severity, message, edit target, and market and regulation where applicable. Existing response fields remain available for clients during rollout. A field rule can emit several messages. The prospective wizard checks use the form payload, and published batches have persisted data and attributable declarations.
- An optional stated expiry belongs to one immutable private release evidence PDF revision. Its date is inclusive through the named day in UTC. Existing evidence and new uploads without a source date report unknown. Replacement revisions collect their own expiry.
- A workspace writer records a revalidation decision, authenticated actor, time and reason as a separate row. The latest decision displays in the revision list and prior decisions remain in the database. A positive review requires the bytes and digest for that revision. A superseded version cannot receive a new decision. The composite foreign key and scoped repository operations bind the history to the same tenant and revision.
- Stated expiry and recorded review outcomes are advisory. Batch timestamp reminders and verification cache lifetimes keep their existing meanings. Any policy to enforce document expiry at issuance requires a separate rollout decision.
- Migration 000118 adds nullable source expiry and review history. Its down migration retains both so an application rollback preserves provenance.

## References

- [Readiness contract](../../services/battery-api/internal/services/batch_readiness.go)
- [Creation and publication adapters](../../services/battery-api/internal/handlers/batch_readiness.go)
- [Evidence expiry migration](../../services/battery-api/internal/db/migrations/000118_release_evidence_expiry.up.sql)
- [Evidence repository](../../services/battery-api/internal/repository/release_evidence.go)
