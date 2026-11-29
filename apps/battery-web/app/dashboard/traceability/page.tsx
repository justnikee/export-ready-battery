import TraceabilityPage from "@/components/traceability/traceability-page";

export default async function Page({ searchParams }: { searchParams: Promise<{ pack?: string }> }) {
  const { pack } = await searchParams;
  return <TraceabilityPage initialPack={typeof pack === "string" ? pack : undefined} />;
}
