# ADR 045 — Regulatory source ownership and Tally live sync

## Status

Accepted on 12 December 2026 for the stabilization candidate.

## Regulatory sources

The regulatory catalog and ingested items are shared platform data. The three existing create, update and manual-fetch routes use `middleware.AdminAPIKey`, consistent with ADR 004. Operator tools send `X-Admin-API-Key` using the server's `ADMIN_API_KEY`. Routes return 503 when the key is unconfigured and 401 for a missing or invalid key. The tenant dashboard offers a read-only catalog and keeps workspace-scoped alert actions.

## Tally live sync

The startup ticker and manual trigger use the same deployment setting. The battery API requires literal `TALLY_LIVE_SYNC_ENABLED=true` before either path can run. Both paths also require the workspace configuration to have sync enabled. An otherwise authorized manual caller receives 503 when the deployment gate is off or 409 when a stored workspace configuration is disabled. Tally XML import and staging continue to use their existing tenant access controls.

Keep the deployment setting off on shared API infrastructure. Approved destinations, restricted egress and an isolated deployment are prerequisites for enabling direct sync. The flag controls whether the existing transport can run. Destination validation, redirect enforcement and response caps are follow-up work for any enabled deployment. Regulatory ingestion also needs a separate destination policy and attributable operator audit events.

[Platform authorization ADR](004-s01-platform-admin-doc-verify.md) · [Stabilization review](../sessions/2026-12-12-stabilization-security-review.md)
