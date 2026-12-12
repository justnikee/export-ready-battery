# Session · 12 December 2026 native stabilization verification

## Scope

- Created and attached branch `codex/stabilization-verification` in a separate worktree at `041ca9a`. Desktop `main` remained at `91d359d` with the same working-tree status digest.
- Brought over only the verification Make targets, preflight and native migration test. The shared PostgreSQL fixture now sets the child's C locale and UTC. Two repository test helpers use the shared fixture. Their SQL and assertions are unchanged.
- Installed the lockfile-pinned workspace packages offline with cached pnpm 10.15.0. Verification used Go 1.27.4, Node 26.14.0, Homebrew PostgreSQL 18.6 and pgvector 1.0.0 built in a temporary staging directory. The pgvector archive matched Homebrew's published SHA-256. No Homebrew packages, system limits, production data, deployment configuration or Docker setup were changed.
- All 32 macOS shared-memory slots were originally occupied. With explicit approval, cleared four user-owned 56-byte segments whose attachment metadata and dead creator PIDs passed a fresh check. Used serialized Go test packages to stay within available slots.

## Results and repeat commands

Both commands exited 0 in the candidate worktree. The actual verification runs inherited only an allowlisted environment without provider or database credentials.

```sh
TMPDIR=/tmp GOFLAGS=-p=1 make verify
TMPDIR=/tmp GOFLAGS=-p=1 PGOPTIONS='-c extension_control_path=/tmp/packledger-native.OfAdGH/share:$system' make test-migrations
```

- `make verify` passed 335 Vitest tests in 66 files, TypeScript, Go vet and 1,072 Go pass events including subtests in 17 packages. There were zero failed or skipped Go tests.
- `make test-migrations` proved native PostgreSQL 18.6 could install pgvector 1.0.0, apply a fresh chain through `000103`, upgrade through `000116` and replay without pending migrations. The test checks the reported migration version and clean marker at every stage.
- The extension lookup path is temporary. If it is removed, use pgvector from the native PostgreSQL installation or rebuild the verified upstream source and configure a new extension search path before rerunning. [PostgreSQL 18 extension placement](https://www.postgresql.org/docs/18/extend-pgxs.html) · [Homebrew pgvector source checksum](https://formulae.brew.sh/api/formula/pgvector.json)
- These are local release-candidate checks. The change is scoped to the worktree and remains uncommitted.

## Production app builds

Both app builds exited 0 from the same worktree with cached pnpm 10.15.0, Node 26.14.0, and an allowlisted environment without production credentials:

```sh
pnpm --filter @anvaya/battery-web build
pnpm --filter @anvayalabs/marketing-web build
```

- Battery web used Next.js 16.1.1 with Turbopack. Marketing web used Next.js 15.5.19. Both produced a nonempty `.next/BUILD_ID`.
- The builds reported nonblocking cache and Node deprecation warnings. Marketing also reported Webpack cache serialization warnings. Build logs are under `/tmp/packledger-stabilization-builds.t1UgsX`.
- These are local build checks. The working tree at desktop `main` still matched its original HEAD and Git status digest.
