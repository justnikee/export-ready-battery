# Step 5 · Staged readiness and certificate provenance

Started on 12 December 2026 on `codex/stabilization-verification` at `041ca9a` with steps 1–4 present. This slice owns batch-detail web components, the batch-compliance client and query key, focused tests, and these notes. It presents current server decisions and provenance through existing authenticated routes. Approval is needed for a schema change or a change to the criteria that govern publication.

## Implemented

- Batch detail uses the existing `GET /api/v1/batches/{id}/compliance` activation result with a workspace-and-user scoped query. The lifecycle and publication action distinguish checking, unavailable, blocked and ready. The score and registry chips no longer imply publication eligibility. The review still uses the existing quote and the server still revalidates publication under lock. [Batch detail hook](../../apps/battery-web/components/batches/detail/hooks/useBatchDetail.tsx) · [Server compliance response](../../services/battery-api/internal/handlers/compliance_handler.go) · [Publication handler](../../services/battery-api/internal/handlers/billing_handlers.go)
- The certificate panel identifies batch-recorded issue/test dates, profile registrations and document-review status, attributed operator declarations, and recorded claims with missing attribution. Date-based reminders show their calendar basis and label stated expiry as unavailable. Registry check results remain in their existing tab. The UI calendar uses UTC and the final day of a shorter target month, including leap-day records. [Certificate panel](../../apps/battery-web/components/batches/detail/sections/CertificateStatus.tsx) · [Declaration writer](../../services/battery-api/internal/handlers/batch_handlers.go)
- The saved-draft and create validation paths still use their existing stage rules. Incomplete drafts can be saved. The current batch-creation form and production gates continue to use their existing validators. No API payload, backend policy, storage, migration, or release artifact changed.

## Verification

- `GOFLAGS=-p=1 make verify` exited 0 on Node 22.24.0 and disposable native PostgreSQL. The 335 frontend tests, TypeScript and Go vet passed. Go reported 1,105 pass events including subtests, with zero skips.
- `pnpm --filter @anvaya/battery-web build` exited 0 under the same Node version and produced a build ID.
- Chrome ran the new production build against a separate PostgreSQL copy of the step 4 synthetic backup. A locally injected 503 showed an unavailable assessment. Retry loaded the real API's missing warranty blocker. The UI showed an operator declaration, unattributed recorded claim, pending profile document and a recorded-date reminder. Saving warranty moved the draft to ready. The existing publication review opened and Cancel left the batch in draft.
- Logs are in `/tmp/packledger-step5.MTCtzj`. The desktop checkout and Docker were untouched. The disposable API, browser and database stopped at completion. Graphify was unavailable.

## Remaining work

- Bind a stated expiry to an exact document version and record revalidation separately. Existing batch and workspace fields lack that contract. The registry lookup timestamp and cache TTL describe the lookup and cannot provide stated expiry.
- Feed batch UI, alerts and analytics from one server review-date calculation. This slice updates presentation only. Existing analytics field names and alert scheduling remain subject to consolidation. Do not backfill expiry from the reminder dates.
- Unify staged rule metadata across incomplete draft, creation and publication previews. Verify EU, India domestic/imported, GLOBAL and multiple ingress paths before adding new blockers. Agree on the treatment of unconfirmed legacy claims, zero-pack activation and planned versus actual quantities before enforcement.
