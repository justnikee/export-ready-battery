import { useQuery } from "@tanstack/react-query";
import { useAuth } from "@/context/auth-context";
import { queryKeys } from "@/hooks/use-queries";
import { getLedgerSummary } from "@/lib/api/epr";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export function EPRComplianceTracker() {
  const { user } = useAuth();
  const ledger = useQuery({
    queryKey: queryKeys.analytics.eprLedger(user?.tenant_id ?? ""),
    queryFn: () => getLedgerSummary(""),
    enabled: Boolean(user?.tenant_id),
  });
  return (
    <Card>
      <CardHeader><CardTitle>India EPR certificate ledger</CardTitle></CardHeader>
      <CardContent>
        {ledger.data ? <>
          <p>Financial year {ledger.data.financial_year}</p>
          {ledger.data.certificate_count > 0
            ? <p>{ledger.data.certified_kg.toLocaleString()} kg recorded across {ledger.data.certificate_count} certificates.</p>
            : <p>No certificates recorded for this year.</p>}
        </> : <p>{ledger.isError ? "Certificate totals unavailable." : "Loading certificate ledger…"}</p>}
      </CardContent>
    </Card>
  );
}
