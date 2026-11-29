ALTER TABLE public.battery_model_revisions ADD CONSTRAINT battery_revision_workspace_key UNIQUE (tenant_id, id);
ALTER TABLE public.batches ADD COLUMN model_revision_id uuid,
  ADD CONSTRAINT batches_model_revision_fk FOREIGN KEY (tenant_id, model_revision_id)
    REFERENCES public.battery_model_revisions (tenant_id, id);
CREATE FUNCTION public.validate_batch_model_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.model_revision_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM public.battery_model_revisions
    WHERE tenant_id = NEW.tenant_id AND id = NEW.model_revision_id AND released_at IS NOT NULL
  ) THEN
    RAISE EXCEPTION 'Select a released revision in this workspace'
      USING ERRCODE = '23514', CONSTRAINT = 'batch_released_revision';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER batches_released_revision BEFORE INSERT OR UPDATE OF model_revision_id, tenant_id
  ON public.batches FOR EACH ROW EXECUTE FUNCTION public.validate_batch_model_revision();
