DROP TRIGGER batches_released_revision ON public.batches;
DROP FUNCTION public.validate_batch_model_revision();
ALTER TABLE public.batches DROP COLUMN model_revision_id;
ALTER TABLE public.battery_model_revisions DROP CONSTRAINT battery_revision_workspace_key;
