"use client";

import { useState } from "react";
import { useFormContext } from "react-hook-form";
import { useAuth } from "@/context/auth-context";
import { useBatteryModel, useBatteryModels } from "@/hooks/use-queries";
import type { BatchFormData } from "../batch-form-schema";

export function ModelRevisionPicker() {
  const { user } = useAuth();
  const { watch, setValue, formState: { errors } } = useFormContext<BatchFormData>();
  const modelId = watch("catalogueModelId") ?? "";
  const revisionId = watch("modelRevisionId") ?? "";
  const [modelPage, setModelPage] = useState(1);
  const [revisionPage, setRevisionPage] = useState(1);
  const models = useBatteryModels(user?.tenant_id ?? "", modelPage);
  const detail = useBatteryModel(user?.tenant_id ?? "", modelId, revisionPage);
  const revisions = detail.data?.revisions.filter(r => r.released_at) ?? [];
  const chooseModel = (id: string) => {
    setRevisionPage(1);
    setValue("catalogueModelId", id, { shouldDirty: true });
    setValue("modelRevisionId", "", { shouldDirty: true });
  };
  const chooseRevision = (id: string) => {
    setValue("modelRevisionId", id, { shouldDirty: true });
    const revision = revisions.find(r => r.id === id);
    if (revision && detail.data) {
      setValue("modelName", detail.data.model.name, { shouldDirty: true });
      setValue("batteryCategory", revision.specs.battery_category ?? "", { shouldDirty: true });
      for (const key of ["chemistry", "voltage", "capacity"] as const) {
        setValue(key, revision.specs[key], { shouldDirty: true });
      }
    }
  };
  return <fieldset className="space-y-2">
    <legend>Model catalogue (optional)</legend>
    <select aria-label="Catalogue model" className="w-full rounded border p-2" value={modelId} onChange={e => chooseModel(e.target.value)}>
      <option value="">Enter model manually</option>
      {modelId && !models.data?.models.some(m => m.id === modelId) && <option value={modelId}>{detail.data?.model.name ?? "Selected model"}</option>}
      {models.data?.models.map(m => <option key={m.id} value={m.id}>{m.code} · {m.name}</option>)}
    </select>
    {(modelPage > 1 || models.data?.has_more) && <div className="flex gap-3">
      <button type="button" disabled={modelPage === 1} onClick={() => setModelPage(modelPage - 1)}>Previous models</button>
      <button type="button" disabled={!models.data?.has_more} onClick={() => setModelPage(modelPage + 1)}>More models</button>
    </div>}
    {modelId && <select aria-label="Released revision" className="w-full rounded border p-2" value={revisionId} onChange={e => chooseRevision(e.target.value)}>
      <option value="">Select a released revision</option>
      {revisionId && !revisions.some(r => r.id === revisionId) && <option value={revisionId}>Selected revision</option>}
      {revisions.map(r => <option key={r.id} value={r.id}>Revision {r.revision_number}</option>)}
    </select>}
    {modelId && (revisionPage > 1 || detail.data?.has_more) && <div className="flex gap-3">
      <button type="button" disabled={revisionPage === 1} onClick={() => setRevisionPage(revisionPage - 1)}>Previous revisions</button>
      <button type="button" disabled={!detail.data?.has_more} onClick={() => setRevisionPage(revisionPage + 1)}>More revisions</button>
    </div>}
    {errors.modelRevisionId && <p role="alert">{errors.modelRevisionId.message}</p>}
    {(models.isError || detail.isError) && <p role="alert">The model catalogue could not be loaded.</p>}
    {modelId && !detail.isLoading && !detail.isError && !revisions.length && <p>No released revisions on this page.</p>}
  </fieldset>;
}
