-- Record stated expiry and review decisions against an exact private evidence revision.
ALTER TABLE public.release_evidence_revisions ADD COLUMN IF NOT EXISTS stated_expiry_on date;
CREATE UNIQUE INDEX IF NOT EXISTS release_evidence_tenant_revision_idx
    ON public.release_evidence_revisions (tenant_id, id);

CREATE TABLE IF NOT EXISTS public.release_evidence_revalidations (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    reviewer_id uuid NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('matches_source', 'needs_follow_up')),
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    reviewed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, revision_id) REFERENCES public.release_evidence_revisions (tenant_id, id)
);

CREATE INDEX IF NOT EXISTS release_evidence_revalidation_history_idx
    ON public.release_evidence_revalidations (tenant_id, revision_id, reviewed_at DESC, id DESC);
ALTER TABLE public.release_evidence_revalidations ENABLE ROW LEVEL SECURITY;
