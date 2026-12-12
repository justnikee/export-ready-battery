# Stabilization step 2 · 12 December 2026

Completed on `codex/stabilization-verification` in the existing worktree based on `041ca9a`. Scope covered regulatory-source management, the Tally deployment gate and two Next.js pins. Deployment, schema migrations, the desktop checkout and Docker were outside the implementation scope.

## Changes

- Regulatory source create, update and manual fetch use the platform admin middleware on their existing HTTP methods and paths. Tenant workspace JWTs cannot authorize these operations. The tenant catalog retains its existing feature gate, and its dashboard no longer exposes a manual fetch action. [API registration](../../services/battery-api/cmd/server/main.go) · [Dashboard](../../apps/battery-web/app/dashboard/regulatory/page.tsx)
- `TALLY_LIVE_SYNC_ENABLED` defaults off and opts in only with the literal value `true`. The setting stops ticker startup and rejects manual triggers before any config lookup. With the deployment gate enabled, a workspace must also have an enabled sync configuration. XML uploads still parse into drafts and record the import under the caller's workspace. [Config](../../services/battery-api/internal/config/config.go) · [Scheduler](../../services/battery-api/internal/integrations/tally/sync_job.go) · [Manual trigger](../../services/battery-api/internal/integrations/tally/sync_handlers.go)
- Battery web moved to Next.js `16.5.1` with matching `eslint-config-next`. Marketing web moved to Next.js `15.5.29`. pnpm `10.15.0` refreshed the workspace lockfile with React `19.2.3` still resolved for both. The 15.x pin uses the reviewed interim security backport. [Battery release](https://github.com/vercel/next.js/releases/tag/v16.5.1) · [Marketing backport](https://github.com/vercel/next.js/releases/tag/v15.5.29) · [Next.js support policy](https://nextjs.org/support-policy)
- The platform and Tally authorization rules are recorded in [ADR 045](../decisions/045-regulatory-source-ownership-and-tally-live-sync.md).

## Verification

| Check | Result |
| --- | --- |
| Focused Go tests | Exit 0. Tenant OWNER and ADMIN JWTs were denied on all three regulatory-source routes. The valid platform key reached handler validation. Missing configuration failed closed. The tests exercised the scheduled gate, deployment and workspace gates on the manual trigger, and a synthetic XML upload. |
| `make verify` | Exit 0 on Node `22.24.0` with private native PostgreSQL fixtures. 335 frontend tests, TypeScript, Go vet and 1,105 Go test pass events including subtests. Zero Go skips. Includes the two-workspace template isolation test from the prior review. |
| `pnpm --filter @anvaya/battery-web build` | Exit 0. Next.js `16.5.1` produced a fresh build ID. |
| `pnpm --filter @anvayalabs/marketing-web build` | Exit 0. Next.js `15.5.29` produced a fresh build ID. Webpack emitted cache serialization performance warnings. |
| Production-build smoke | Exit 0 against loopback stubs. Checked manufacturer and supplier cookie forwarding, protected dashboard and CMS redirects, CMS login page, public docs and blog, and passport hydration with nonce CSP and a synthetic missing-passport response. |
| `git diff --check` | Exit 0. |

The Node.js 22 distribution checksum was checked before use. Build and verification logs are in `/tmp/packledger-step2-finish.OoRu48`. Package install reported peer warnings in React Simple Maps, the marketing Tailwind typography plugin and the marketing Supabase packages. The local smoke used synthetic data and credentials. Live Tally transport, hosted auth and hosted CMS data were outside the verification scope. The prior [native migration verification](2026-12-12-stabilization-native-verification.md) records the PostgreSQL and pgvector check. No migration changed in step 2.

## Follow-up

Regulatory destination enforcement and attributable operator audit events remain open. Direct Tally transport remains disabled by default. It needs a separate outbound review before enabling it in an isolated deployment. Graphify was unavailable in the worktree environment.
