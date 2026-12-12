# Session · 12 December 2026 stabilization security review

Reviewed candidate `041ca9a` in `codex/stabilization-verification`. The worktree contains a new test and these notes. The connector review used source only. No hosted services or tenant data were exercised, and no application behavior or dependency manifests changed.

## Template workspace isolation

`TestTemplateWorkspaceIsolationPostgres` runs signed synthetic requests through the candidate's authentication, write and onboarding wrappers in-process and uses the real repository on disposable native PostgreSQL. It checks create and list workspace scope, a name shared across two workspaces, same-workspace duplicate rejection, owner read and delete, foreign `404` responses, an untouched foreign row after denied deletion, and guest/viewer restrictions. The candidate registrations still use `Protect` for these routes. This proves resource scoping for signed workspace identities. Live membership revocation is a separate control that is not exercised by these routes or this test. [Regression test](../../services/battery-api/internal/handlers/template_isolation_integration_test.go) · [Route registrations](../../services/battery-api/cmd/server/main.go) · [Template repository](../../services/battery-api/internal/repository/template.go)

```sh
cd services/battery-api
PACKLEDGER_REQUIRE_POSTGRES=1 GOFLAGS=-p=1 go test -mod=readonly -count=1 -v ./internal/handlers -run '^TestTemplateWorkspaceIsolationPostgres$'
```

The focused test exited 0. From the worktree root, `GOFLAGS=-p=1 make verify` also exited 0. It passed 335 frontend tests, TypeScript, Go vet and 1,073 Go pass events including subtests with no Go skips. Full verification log is under `/tmp/packledger-step2.A30o8z`.

## Regulatory-source ownership

**Finding.** Source definitions and ingested items are global. The Growth feature gate lets tenant OWNER and ADMIN roles create, update and force-fetch source definitions. The repository selects and updates by source ID without a tenant owner. Tenant alert state is stored separately. Scheduled and operator-triggered ingestion use RSS/scraper clients with timeouts and bounded reads, but without the approved-destination transport already used for webhooks. This creates a cross-workspace integrity issue and an outbound trust-boundary gap. The production network perimeter was not verified. [Routes](../../services/battery-api/cmd/server/main.go) · [Handlers](../../services/battery-api/internal/handlers/regulatory_handlers.go) · [Source repository](../../services/battery-api/internal/repository/regulatory_sources.go) · [Regulatory worker](../../services/battery-api/internal/jobs/regulatory_worker.go)

**Proposed boundary.** Keep the shared catalog platform-owned under the existing platform operator authorization model. Give tenants a read-only catalog and retain their own alert state. Apply approved destinations before enabling or fetching a source, and use the same bounded transport policy for scheduled and manual ingestion. Audit configuration and manual fetch events. Acceptance evidence should show tenant roles cannot mutate or trigger shared sources, operator operations are attributable, and both ingestion paths obey outbound policy. [Platform authorization ADR](../decisions/004-s01-platform-admin-doc-verify.md) · [OWASP outbound request guidance](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html)

## Tally outbound access

**Finding.** The config and staging rows are tenant-scoped. The API accepts a host and port in a workspace sync config, and the API process itself runs HTTP/XML sync against that destination. The transport has a timeout but lacks approved-destination and redirect enforcement, and response reads lack a size cap. The startup and periodic worker select enabled configs. The manual trigger does not check `Enabled`, so a disabled row alone is insufficient to stop live sync. These are confirmed code paths, with external reachability and deployed perimeter untested. [Route registrations](../../services/battery-api/cmd/server/main.go) · [Configuration and trigger](../../services/battery-api/internal/integrations/tally/sync_handlers.go) · [Sync worker](../../services/battery-api/internal/integrations/tally/sync_job.go) · [HTTP client](../../services/battery-api/internal/integrations/tally/client.go)

**Proposed boundary.** Keep XML file import and staging available. Hold direct live sync from the hosted API behind the same deny-by-default policy for manual and scheduled callers. Any future private-network sync should run through an isolated workspace connector with explicitly approved destinations. When approving a live transport, require response caps, cancellation, and consistent authorization across both entry points. Acceptance evidence should show both paths stop when disabled and file import still works. [XML file import](../../services/battery-api/internal/integrations/tally/handler.go)

## Next.js patch review

Official package tags checked 12 December 2026. The versions below are proposed targets within the existing major lines. The target versions were not installed or built.

| App | Installed | Review target | Evidence |
| --- | --- | --- | --- |
| Battery web | `16.1.1` | `16.5.1`, current stable | The installed version is in the upstream Server Components DoS advisory's affected range. Upstream marks `16.2.3` as the fix for that advisory. `16.5.1` also includes the later `16.4.5` security patch line. [April advisory](https://github.com/vercel/next.js/security/advisories/GHSA-q4gf-8mx6-v5v3) · [Stable release](https://github.com/vercel/next.js/releases/tag/v16.5.1) |
| Marketing web | `15.5.19` | `15.5.29`, current 15.x backport | The official backport lists fixes for November issues covering SVG optimization, certain self-hosted forwarding deployments, and Edge routes setting sensitive cookies. Affected package ranges alone do not establish runtime exposure. Next.js says 15.x security releases are planned through 31 January 2027, so this is an interim maintenance target. [Backport release](https://github.com/vercel/next.js/releases/tag/v15.5.29) · [Support policy](https://nextjs.org/support-policy) |

The same November Edge cookie advisory also includes battery's installed version range. The two reviewed battery auth route handlers declare the Node.js runtime, so those handlers do not meet that advisory's Edge predicate. A separate September SSG/ISR advisory still lists imprecise fix versions and requires a root-level catch-all page, which was not present in the two app route trees reviewed. [Edge cookie advisory](https://github.com/vercel/next.js/security/advisories/GHSA-f3mh-rxg3-f5g2) · [September advisory](https://github.com/vercel/next.js/security/advisories/GHSA-mcj8-r9mp-w47p) · [Official npm tags](https://registry.npmjs.org/-/package/next/dist-tags)

For the patch change, align the battery ESLint config, review resolved React and Next compatibility, and run both builds under the CI Node 22 line. Exercise manufacturer and supplier auth proxies, marketing CMS login/middleware, and the public passport, docs and blog. Approval is needed before changing dependencies, platform authorization or connector egress behavior.
