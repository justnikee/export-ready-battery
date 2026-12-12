import { BatteryModelDetail } from "@/components/battery-models/battery-model-detail";

export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ revision?: string | string[] }>;
}) {
  const [{ id }, { revision }] = await Promise.all([params, searchParams]);
  const selectedRevision = typeof revision === "string" ? revision : undefined;
  return <BatteryModelDetail key={`${id}:${selectedRevision ?? ""}`} modelId={id} initialRevisionId={selectedRevision} />;
}
