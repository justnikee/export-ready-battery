-- Store unfinished batch forms independently from production records.
CREATE TABLE public.batch_wizard_drafts (
    tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
    id uuid NOT NULL,
    form_data jsonb CHECK (jsonb_typeof(form_data) = 'object'),
    step smallint NOT NULL CHECK (step BETWEEN 0 AND 2),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id)
);
CREATE INDEX batch_wizard_drafts_updated_idx
    ON public.batch_wizard_drafts (tenant_id, updated_at DESC, id DESC) WHERE form_data IS NOT NULL;
ALTER TABLE public.batch_wizard_drafts ENABLE ROW LEVEL SECURITY;
