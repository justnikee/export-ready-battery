-- Make every async export type accepted by the API persistable.
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'DUE_DILIGENCE';
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'COMPLIANCE_DECLARATION';
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'AUDIT_CSV';
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'AUDIT_PDF';
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'EPCIS';
ALTER TYPE public.export_job_type ADD VALUE IF NOT EXISTS 'PLI_PACKET';
