# Stabilization step 3 · Publication and export integrity

Started on 12 December 2026 in `codex/stabilization-verification` at `041ca9a` with step 1 and 2 changes present. This pass owns the migration-tagged integration test and these notes. It uses native socket-only PostgreSQL, synthetic workspaces and a loopback storage stub that writes only to a test temp directory. No database migration, production handler, dependency, deployment configuration, Docker file or desktop checkout changed.

## Verified locally

- A historical record seeded at revision `000103` kept identical snapshot JSON across upgrade through `000116`. Its public projection continued to show the snapshot capacity. The fixture uses a historical record with a populated `battery_passport_id`. [Upgraded schema test](../../services/battery-api/cmd/migration_runner/publication_integrity_test.go)
- Two concurrent grant attempts for the same synthetic payment produced one credit. Two concurrent activation attempts on the same draft produced one debit, one successful activation and one conflict. The final balance was correct and the second workspace's balance stayed unchanged. The production repository methods ran against the migrated schema. [Payment ledger](../../services/battery-api/internal/repository/transaction.go) · [Issuance transaction](../../services/battery-api/internal/repository/issuance.go)
- The UUID in the QR payload resolved to the same passport after publication and later synthetic edits. Before activation, the public passport and document returned 404. The new passport retained its issuance snapshot and genesis hash, with draft corrections present in the published projection. A public evidence link was freshly signed and the same link path stopped serving that document when disclosure changed. The other synthetic workspace could not use the private warehouse resolver for this passport. [Public routes](../../services/battery-api/internal/handlers/passport_handlers.go) · [Evidence route](../../services/battery-api/internal/handlers/document_handlers.go)
- An authenticated owner queued `QR_ZIP`. The worker claimed it, recorded completion and stored the ZIP under a workspace/job/lease-scoped key. A fresh service and database pool recovered that state. The owner renewed an expired link and downloaded a ZIP with a valid PNG. Foreign creation, detail and download attempts were denied. The test checks the QR payload builder and archive contents separately. [Export handler](../../services/battery-api/internal/handlers/export_job_handlers.go) · [Export worker](../../services/battery-api/internal/services/export_job_service.go)

## Findings still open

| Finding | Evidence | Follow-up |
| --- | --- | --- |
| Six advertised job types have no database enum value | The real migrated enum contains only `QR_ZIP`, `LABELS_PDF` and `CSV`. The create handler also accepts `DUE_DILIGENCE`, `COMPLIANCE_DECLARATION`, `AUDIT_CSV`, `AUDIT_PDF`, `EPCIS` and `PLI_PACKET`. The insert binds the request type into the enum column. | Approve a forward migration or an explicit product decision on which types should be accepted. Gate enablement on persistence and job-specific tests. |
| A historical passport with a null `battery_passport_id` returned 500 | A synthetic row at `000103` with a null identifier survived the upgrade, then `GetPassportWithSpecs` failed at the direct scan into a string. The passing history check uses a non-null legacy identifier. | Confirm the intended legacy identifier and null-read policy before changing public resolution. |
| A nullable workspace address prevented QR export processing | The first fixture queued a QR export successfully, then `ExportJobService.getBatchData` failed scanning `tenants.address` into a string. The same query selects nullable logo, support email and website without defaults. The passing QR check uses populated profile values. | Verify the desired missing-profile behavior and add regression coverage to a scoped production fix. |

[Export enum DDL](../../services/battery-api/internal/db/migrations/000020_create_export_jobs.up.sql) · [Export create and download](../../services/battery-api/internal/handlers/export_job_handlers.go) · [Passport public projection query](../../services/battery-api/internal/repository/passport.go) · [Export batch data query](../../services/battery-api/internal/services/export_job_service.go)

## Verification

Use Go module caches already present and serialize Go package tests on this host. The temporary extension path points to the checksum-verified stage from [step 1](2026-12-12-stabilization-native-verification.md).

```sh
GOFLAGS=-p=1 PACKLEDGER_REQUIRE_POSTGRES=1 go test -mod=readonly -count=1 -v ./internal/repository ./internal/services ./internal/handlers -run '^Test(IssuancePostgres|ApplyPaymentGrantConcurrentAndRollback|ExportClaimsPostgres|BuildQRPayload|IssuedSnapshotPreservesEmptyValuesAndResolvedContact|IssuanceSnapshotIncludesCorrectedEUFields|ActivateBatch_RejectsChangedPublicationQuoteUnderLock|ExportCertificateUsesOwnedPrivateStorage)'
GOFLAGS=-p=1 PGOPTIONS='-c extension_control_path=/tmp/packledger-native.OfAdGH/share:$system' make test-migrations
GOFLAGS=-p=1 make verify
```

Run the first command from `services/battery-api` and the Make targets from the worktree root. The existing focused suite, full migration gate and `make verify` all exited 0. Verification ran on Node `22.24.0` with 335 frontend tests, TypeScript, Go vet and 1,105 Go test pass events including subtests with zero skips. The migration gate used PostgreSQL `18.6` and pgvector `1.0.0`, upgraded through `000116` and passed replay and the new integrity scenario. Local logs are in `/tmp/packledger-step3.2z4Tp2`. The storage checks use a local stub. Hosted provider behavior and the browser demo remain separate checks. Graphify was unavailable.
