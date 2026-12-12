# Current focus

> **Agents: read this first every session.** Keep it short. Update when priorities shift.

**Step 2 complete locally · 2026-12-12.** Template isolation passed on the candidate. Regulatory source changes and manual ingestion require platform authorization. Tally live sync defaults off for scheduled and manual callers. Both patched Next.js builds, preflight and local smoke tests passed. [Security stabilization session](sessions/2026-12-12-stabilization-security-fixes.md).

**Step 3 complete locally · 2026-12-12.** Migration `000117` adds the six remaining async export types. Native integration tests cover queueing and rendering all six, stable QR resolution, historical snapshots and concurrent credits and issuance. [Publication and export integrity](sessions/2026-12-12-stabilization-publication-integrity-fixes.md).

**Step 4 verified in isolation · 2026-12-12.** Chrome completed model release, batch creation, component lot import and passport publication. A separate native PostgreSQL cluster and private object root recovered the same passport, trace links and evidence. [Browser and recovery rehearsal](sessions/2026-12-12-stabilization-demo-recovery.md).

**Step 5 complete locally · 2026-12-12.** Draft, creation and publication share server readiness. Private evidence stores stated expiry and revision-specific reviews. Batch UI, alerts and analytics now use one UTC review calendar, and newer releases of the linked model flag current evidence for revalidation. [Step 5 verification](sessions/2026-12-12-stabilization-step-5-complete.md).

**Latest candidate verification · 2026-12-12.** The full stabilization diff passed both web builds, `make verify` and native PostgreSQL/pgvector migrations through `000119`. [Commit review](sessions/2026-12-12-stabilization-commit-review.md).

**Last updated:** 2026-09-01  
**Last session:** [sessions/2026-09-01-login-oauth-session.md](sessions/2026-09-01-login-oauth-session.md)  
**Prior:** [sessions/2026-09-01-industry-product-briefing.md](sessions/2026-09-01-industry-product-briefing.md)  
**Industry briefing:** [`INDUSTRY_PRODUCT_BRIEFING.md`](INDUSTRY_PRODUCT_BRIEFING.md) (sources verified; do not use the 2023-07-28 ELI as current law)  
**Spine plan:** [`PRODUCT_SPINE_FIX_PLAN.md`](PRODUCT_SPINE_FIX_PLAN.md) (PR 1–4 done)  
**GTM plan:** [`PRODUCT_GTM_PLAN.md`](PRODUCT_GTM_PLAN.md) — G2 mock top-up **done** (ADR 029)  
**Scope:** battery-web + battery-api only. Textile is out of scope.

---

## Now

1. **Prod login (2026-09-01):** Google `/login?error=oauth_session` + `/battery/*` email 404s. Code fix in tree; **needs Google Console redirect URI + Vercel + Oracle deploy** — see [sessions/2026-09-01-login-oauth-session.md](sessions/2026-09-01-login-oauth-session.md).
2. **Primary audit track complete:** S-01…S-15 + P-01…P-08.
   - Audit: [`docs/BATTERY_SECURITY_PERFORMANCE_AUDIT.md`](../docs/BATTERY_SECURITY_PERFORMANCE_AUDIT.md)
   - Backlog: [`backlog.md`](backlog.md)

| ID | Status | Notes |
|----|--------|--------|
| **S-01…S-15** | **Done** | ADRs 004–019 |
| **P-01…P-08** | **Done** | ADRs 020–027 |
| **S-16+** | Open (info) | Lower-priority audit notes |

---

## Do not

- Do not re-open S-01 as “tenant OWNER verifies docs” — platform key only.
- Do not put `RequireWrite` on supplier portal routes (use `RequireRole("supplier")`).
- Do not expose `ADMIN_API_KEY` via `NEXT_PUBLIC_*` or tenant admin UI.
- Do not weaken webhook SSRF (`ValidateOutboundWebhookURL` / safe dialer) for convenience.
- Do not store supplier or manufacturer access tokens in `localStorage`.
- Do not accept session JWT from `?token=` in Protect (S-06 / ADR 010).
- Do not accept uploads on extension/MIME alone — use `RequirePDF` / `DetectAllowedDocMIME` (S-11 / ADR 015).
- Do not treat env `REGULATOR_API_KEY` as the long-term Art. 78 model — use DB-scoped keys (S-12 / ADR 016).
- Do not accept passwords under 12 chars / without letter+digit — use `ValidatePassword` (S-13 / ADR 017).
- Do not return `409 Email already registered` on register — generic 202 + account-exists email (S-14 / ADR 018).
- Do not reintroduce `script-src 'unsafe-inline'` — use proxy nonces + `strict-dynamic` (S-15 / ADR 019).
- Do not set `DB_MAX_CONNS` so high that `instances × max` exceeds Supabase pooler (P-01 / ADR 020).
- Do not accept unbounded list `limit` — use `ParseQueryLimit` / max 200 (P-02 / ADR 021).
- Do not sync-export >`maxDownloadLimit` (500) passports (QR/labels/CSV/audit) — use export-jobs (P-03/P-05 / ADR 022/024).
- Do not remove global/tenant API rate limits (P-04 / ADR 023).
- Do not advertise multipart limits above `limits.MaxRequestBodyBytes` (10 MiB) (P-06 / ADR 025).
- Do not client-filter market regions when `?market_region=` exists — filter server-side (P-07 / ADR 026).
- Do not re-split dashboard first paint into stats+chart+recent GETs — use `/dashboard/bootstrap` (P-08 / ADR 027).
- Do not run `schema-reset-*` or edit applied migrations without explicit user ask.
- Do not treat root `docs/*` master plans as current truth without checking code.
- Do not pick up textile work (`textile-web`, `textile-api`, L-24). Battery only.
- Do not reintroduce `POST /billing/top-up` on tenant JWT — quota only via Razorpay (ADR 029).

---

## Next concrete task

1. **Battery DPP spine complete** (L-01…L-23) in git. Do **not** add more product surfaces.
2. GTM P0 remaining: slim nav (G6), strip fake landing stats (G1). G2 mock top-up **done**. Factory-gate SoH **done** (generate 100% + Lifecycle update).
3. Apply `000107` + `000108` on the **Oracle** battery DB if that environment is behind local.
4. Commercial: 15-account ICP list + 90-day paid pilot SKU (partners + EU + API included).

---

## Env notes

- `ADMIN_API_KEY` on battery-api for platform verify-doc + regulator key admin.
- Never `NEXT_PUBLIC_*` for admin/regulator secrets.
- Migration `000106_regulator_api_keys` before admin regulator-key routes.
- Prefer DB regulator keys; env `REGULATOR_API_KEY` = global bootstrap only.
- `DB_MAX_CONNS` defaults to 20 — size against pooler across replicas.
