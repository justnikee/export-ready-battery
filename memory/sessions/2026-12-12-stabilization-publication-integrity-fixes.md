# Stabilization step 3 · Publication and export fixes

Completed in the existing `codex/stabilization-verification` worktree based on `041ca9a`. The user approved an additive migration and the two reported null-handling fixes. Existing stabilization work was carried forward. [Initial step 3 evidence](2026-12-12-stabilization-publication-integrity.md)

- Migration `000117` adds `DUE_DILIGENCE`, `COMPLIANCE_DECLARATION`, `AUDIT_CSV`, `AUDIT_PDF`, `EPCIS` and `PLI_PACKET`. The down file keeps the additive labels so newer jobs survive reverting the recorded migration version. The upgrade test verifies a pre-existing completed CSV row, then checks queued rows across down and up. [Migration](../../services/battery-api/internal/db/migrations/000117_extend_export_job_types.up.sql) · [ADR 046](../decisions/046-export-job-types-and-history.md)
- The public passport query handles null `battery_passport_id` as an omitted optional identifier. The legacy fixture resolves by UUID with HTTP 200, retains the historical snapshot and still has a SQL null identifier. A populated identifier remains visible. [Passport projection](../../services/battery-api/internal/repository/passport.go)
- The shared worker query defaults missing workspace address, logo, support email and website to empty strings. The QR ZIP fixture with all four fields null completes, survives export service and connection-pool recreation, and downloads via a refreshed link. [Worker query](../../services/battery-api/internal/services/export_job_service.go)
- Running the six workers revealed that audit CSV and PDF failed reading a normal genesis event with a null action. The shared audit reader now treats optional null text as empty. Audit CSV verification confirms the genesis event and pack serial appear in the downloaded artifact. [Audit query](../../services/battery-api/internal/services/audit_export_service.go)

## Verification

```sh
GOFLAGS=-p=1 PGOPTIONS='-c extension_control_path=/tmp/packledger-native.OfAdGH/share:$system' make test-migrations
GOFLAGS=-p=1 make verify
```

`make test-migrations` exited 0 using native PostgreSQL 18.6 and pgvector 1.0.0. The gate verified upgrade from `000103` through `000117`, replay and the expanded integration scenario. All six jobs queued under tenant authorization, survived rollback and reapplication, rendered through the worker and downloaded from the loopback storage stub. The existing tests also verify concurrent quota and issuance mutations, stable QR resolution, and frozen historical records. [Integration test](../../services/battery-api/cmd/migration_runner/publication_integrity_test.go)

`make verify` exited 0 on Node `22.24.0`. All 335 frontend tests passed, as did TypeScript, Go vet and 1,105 Go test pass events including subtests. There were zero Go skips.

Logs are in `/tmp/packledger-step3-finish.Ap1ApU`. No hosted provider, production database, desktop file or Docker operation was involved. Graphify was unavailable. The hosted release and full browser demo remain separate from these local checks.
