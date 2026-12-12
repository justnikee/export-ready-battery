# ADR 046 — Export job types and persisted history

## Status

Accepted for the stabilization candidate on 12 December 2026.

## Decision

Migration `000117` appends six labels to the existing `public.export_job_type` enum. The API and worker already recognized those labels. The expansion preserves existing jobs and uses `IF NOT EXISTS` so reapplication works after a rollback.

The down migration advances the runner back to the prior version without removing enum labels. Previous stabilization code understands the added labels, and retaining them preserves queued and completed jobs. PostgreSQL enum labels cannot be removed directly. A future requirement to contract the enum would need a separate migration with a decision about existing jobs. [PostgreSQL enum documentation](https://www.postgresql.org/docs/18/datatype-enum.html) · [Up migration](../../services/battery-api/internal/db/migrations/000117_extend_export_job_types.up.sql) · [Down migration](../../services/battery-api/internal/db/migrations/000117_extend_export_job_types.down.sql)

Historical passport reads omit an absent regulatory identifier and continue resolving by the existing UUID. Export reads interpret missing optional workspace and event strings as empty display values. Stored identifiers, snapshots and events stay intact.
