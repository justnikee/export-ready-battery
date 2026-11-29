import api from '../api';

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

export async function previewBatchActivation(payload: Record<string, unknown>, signal: AbortSignal) {
  const { data } = await api.post<{valid: boolean; missing: string[]; errors: string[]; warnings?: string[]}>(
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
