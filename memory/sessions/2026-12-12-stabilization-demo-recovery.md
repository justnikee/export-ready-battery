# Step 4 · Synthetic browser and recovery rehearsal

Ran on 12 December 2026 in worktree `codex/stabilization-verification` based on `041ca9a` with steps 1–3 present. The desktop checkout and Docker were outside the rehearsal. No application source, deployment configuration, dependencies or migrations changed. The API binary used a temporary build overlay to bind its HTTP listener to loopback. Chrome used a fresh profile and allowed requests only to the local web origin.

## Browser journey

1. Signed in as a synthetic owner through the login form against the real API. Only users, workspace prerequisites and an inactive regulatory source were pre-seeded. The rehearsal used the existing Step 2 production web build.
2. Created model `DEMO-LFP-48`, saved LFP, 48 V, 30 Ah, industrial category and an intended cell part, and released revision 1 through the model UI.
3. Created an EU batch from the released revision, entered the synthetic manufacturing and compliance fields, and generated one pack. The UUID's anonymous API read returned 404 while the batch was a draft.
4. Validated and applied a pack-scoped CSV linking lot `0007`. The exact lot appeared on the private pack traceability page.
5. Attached a private synthetic PDF through the release-evidence panel and downloaded it in Chrome. The downloaded bytes matched the input. Used the publication review dialog to publish one passport. The guest browser loaded the public certificate at the original UUID, displayed the issued serial and model, and received no supplier identifier.

The initial form inputs and automation selectors needed adjustment. During rapid browser retries, repeated hard navigations hit the local auth refresh rate limit. A subsequent sign-in used the normal batch redirect and completed publication. This rehearsal used synthetic compliance inputs to exercise the application's workflow.

## Recovery

- Quiesced the source API, created a PostgreSQL custom-format dump with `pg_dump -Fc --no-owner` and archived the private object directory with `tar -cf`. Recorded SHA-256 for both archives.
- Stopped the source cluster and storage service. Initialized a separate native PostgreSQL 18.6 cluster with a different private socket. Restored with `pg_restore --exit-on-error --no-owner` and pgvector 1.0.0. The restored fingerprint matched the source for clean migration `000117`, model and released revision, active batch, passport snapshot and identifier, lot assignment, evidence metadata, quota ledger and lifecycle event hashes. One credit had been debited and the other workspace's balance was unchanged.
- Started the API against the restored database with an empty, separate object directory. The public passport payload matched the original. The authorized private evidence download returned HTTP 503 while bytes were absent.
- Restored the object archive to that directory and confirmed the release evidence matched the original browser download and the SHA-256 in PostgreSQL. The owner downloaded it, the other workspace received 404 and an anonymous request received 401. Direct anonymous object access returned 404. The restored pack's private trace record still returned lot `0007`, and the API reported a valid audit chain. A fresh Chrome context rendered the restored public passport at the same UUID.
- The rehearsal exercised a filesystem-backed Supabase-compatible storage adapter and verified application-level object recovery. Hosted Supabase retention, bucket metadata backup, hosted restore procedures and operational recovery time remain unverified.

## Local evidence

Temporary rehearsal files are under `/tmp/packledger-step4.dkDNKn`. Browser milestones are in `browser-retry.log`, `browser-batch-2.log`, `browser-lot.log`, `browser-publish-2.log` and `browser-recovered.log`. Recovery results are in `stack.log`. `published-passport.png` shows the synthetic certificate against the restored database. The workload and both clusters were stopped at the end of the rehearsal.
