import api from '../api';
import type { Batch, CertificateReview, ComplianceGap } from "@/lib/types";
import type { BatchFormData } from '@/components/batches/batch-form-schema';

export async function getBatchDetail(id: string) {
  const { data } = await api.get<{
    batch: Batch;
    passport_count: number;
    certificate_reviews?: CertificateReview[] | null;
  }>(`/batches/${id}`);
  return {
    batch: { ...data.batch, certificate_reviews: data.certificate_reviews },
    passport_count: data.passport_count,
  };
}

export const duplicateBatch = async (id: string) => {
    const response = await api.post(`/batches/${id}/duplicate`);
    return response.data;
};

export interface BulkImportResult {
  total: number;
  created: number;
  failed: number;
  errors: { row: number; field?: string; message: string }[];
}

type BulkImportResponse = Omit<BulkImportResult, "errors"> & {
  errors: BulkImportResult["errors"] | null;
};

export const bulkImportBatches = async (file: File): Promise<BulkImportResult> => {
  const formData = new FormData();
  formData.append("file", file);
  const { data } = await api.post<BulkImportResponse>("/batches/bulk-import", formData, {
    headers: { "Content-Type": "multipart/form-data" },
  });
  return { ...data, errors: data.errors ?? [] };
};

export interface BatchReadinessIssue {
  rule_id: string;
  field: string;
  market?: string;
  regulation?: string;
  edit_target: "batch" | "workspace_profile";
  severity: "ERROR" | "WARNING";
  status: "blocking" | "warning";
  message: string;
}

export interface BatchReadiness {
  stage: "draft" | "creation" | "publication";
  status: "ready" | "blocked";
  issues: BatchReadinessIssue[];
}

export interface BatchActivationAssessment {
  valid: boolean;
  missing: string[];
  errors: string[];
  warnings?: string[];
  readiness?: BatchReadiness;
  creation_readiness?: BatchReadiness;
}

export async function getBatchCompliance(id: string, signal: AbortSignal) {
  const { data } = await api.get<{
    compliance_score: number | null;
    compliance_gaps: ComplianceGap[];
    activation: BatchActivationAssessment | null;
    readiness?: BatchReadiness | null;
  }>(`/batches/${id}/compliance`, { signal });
  return data;
}

export async function previewBatchActivation(payload: Record<string, unknown>, signal: AbortSignal) {
  const { data } = await api.post<BatchActivationAssessment>(
    "/batches/validate?activation_preview=1", payload, {signal},
  );
  return data;
}

export interface BatchPublicationQuote {
  passport_count: number;
  quota_balance: number;
}

export async function getBatchPublicationQuote(id: string, signal: AbortSignal): Promise<BatchPublicationQuote> {
  const [batch, balance] = await Promise.all([
    api.get<{ batch: { status: string; total_passports: number } }>(`/batches/${id}`, { signal }),
    api.get<{ quota_balance: number }>("/billing/balance", { signal }),
  ]);
  if (batch.data.batch.status !== "DRAFT") {
    throw new Error("This batch is no longer a draft. Refresh to see its current status.");
  }
  return {
    passport_count: batch.data.batch.total_passports,
    quota_balance: balance.data.quota_balance,
  };
}

export async function publishBatch(id: string, quote: BatchPublicationQuote) {
  await api.post(`/batches/${id}/activate`, quote);
}

export async function declareBatchCertification(id: string, certification: string) {
  await api.post(`/batches/${id}/certification-declarations`, { certification });
}

export interface WorkspaceBatchDraft {
  id: string;
  name?: string;
  version: number;
  step: number;
  data?: Partial<BatchFormData>;
  updated_at: string;
  readiness?: BatchReadiness;
}

export async function listWorkspaceBatchDrafts(offset: number, signal: AbortSignal) {
  const { data } = await api.get<{ drafts: WorkspaceBatchDraft[] | null; has_more: boolean }>("/batch-wizard-drafts", {
    params: { offset },
    signal,
  });
  return data;
}

export async function getWorkspaceBatchDraft(id: string, signal: AbortSignal) {
  const { data } = await api.get<WorkspaceBatchDraft>(`/batch-wizard-drafts/${id}`, { signal });
  return data;
}

export async function saveWorkspaceBatchDraft(id: string, draft: Pick<WorkspaceBatchDraft, "data" | "step" | "version">) {
  const { data } = await api.put<WorkspaceBatchDraft>(`/batch-wizard-drafts/${id}`, draft);
  return data;
}

export async function createProductionBatch(payload: Record<string, unknown>) {
  const { data } = await api.post<{ batch: { id: string }; readiness?: BatchReadiness }>("/batches", payload);
  return data.batch;
}

export interface BatchValidationResult {
  valid: boolean;
  errors?: { field: string; message: string }[];
  readiness?: BatchReadiness;
}

export async function validateBatchCreation(payload: unknown) {
  const { data } = await api.post<BatchValidationResult>("/batches/validate", payload, {
    validateStatus: (status) => (status >= 200 && status < 300) || status === 422 ||
      status === 400,
  });
  return data;
}
