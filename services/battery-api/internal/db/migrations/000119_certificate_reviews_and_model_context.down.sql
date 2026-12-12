-- Keep issued reminder identities and model review provenance across application rollback.
DROP FUNCTION IF EXISTS public.certificate_review_schedule(jsonb, date);
