# Session 2026-12-12 — Evidence expiry and staged readiness

## Scope and baseline

Continued Step 5 in the attached stabilization worktree on branch `codex/stabilization-verification` at `041ca9a`, with earlier stabilization edits in place. Read CURRENT, rules, backlog and the Step 5 handoff. This slice owns private release evidence, the batch readiness contract, the affected wizard/detail screens, focused tests and this memory update.

## Implementation

- Added `000118_release_evidence_expiry`. Old evidence keeps unknown expiry. New evidence can record the date stated for its source version. The batch and pack views show the expiry date and separate review decision. The down migration preserves both for application rollback.
- Added `POST /api/v1/release-evidence/{id}/revalidate` under the existing private workspace write middleware. Reviews record the authenticated actor, time, exact revision, reason and either a match to the source PDF or a follow-up decision. Positive revalidation verifies the stored bytes against the revision digest. Uploads and reviews serialize through the existing scoped batch lock.
- Shared `services.BatchReadiness` across wizard draft save, creation preview and submission, publication preview, batch detail and activation. Stage-specific issues preserve field, edit target, severity, market and regulation when applicable. A partial workspace draft remains savable. Readiness for later stages appears separately in the wizard. Publication uses the persisted component tree for both the read assessment and the locked write.
- Preserved metering, snapshot behavior, bodyless legacy publication calls and existing response fields. Evidence expiry and reviews are advisory. No inferred expiry dates, new issuance blockers or changes to scheduled reminders. The contract covers the interactive batch lifecycle. Bulk import and duplicate keep their existing semantics.

## Verification

- `make verify` exited 0. The full preflight ran the battery web tests and typecheck and the battery API vet and tests with native PostgreSQL required. Regression checks cover stage parity, legacy unknown expiry, tenant-scoped revalidation, expiry boundaries and rollback/replay preservation.
- `make test-migrations` exited 0. The migration gate uses PostgreSQL 18.6 and pgvector 1.0.0. The full chain upgrades through `000118`. The original export rollback test remains pinned to its own `000117` boundary.
- Chrome on the production battery-web build used a disposable restored database and a loopback storage adapter. The synthetic checks cover partial draft save, creation preview/submit parity, publication parity, PDF expiry, attributed review, revision replacement, stale review rejection, and successful zero-pack activation with unchanged credits.
- The desktop checkout status matched its starting fingerprint. Docker and hosted services were outside the run. Graphify was unavailable locally.

## Open policy

No cross-dashboard consolidation of review reminder calculations or model-triggered document revalidation was implemented in this slice. Existing versioned private release evidence is the source for this workflow. Workspace-profile documents retain their existing separate workflow. Prior revalidation decisions stay in the database, with the latest decision visible per PDF revision.

[ADR 047](../decisions/047-staged-readiness-and-evidence-expiry.md)
