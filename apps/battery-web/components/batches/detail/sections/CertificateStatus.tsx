"use client";

import { FileCheck } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { Batch } from "@/lib/types";
import { DashboardPanel } from "../DashboardPanel";

export interface CertificateProfile {
  bis_r_number?: string;
  epr_registration_number?: string;
  iec_code?: string;
  bis_status?: string;
  epr_status?: string;
}

type CertificateRecord = {
  title: string;
  source: string;
  details: string[];
};

function profileReview(status?: string) {
  switch (status) {
    case "PENDING": return "Workspace document review pending";
    case "VERIFIED": return "Workspace document marked verified";
    case "REJECTED": return "Workspace document rejected";
    case "NOT_UPLOADED": return "Workspace document missing";
    default: return "Workspace document review unknown";
  }
}

export function CertificateStatus({ batch, user }: { batch: Batch; user?: CertificateProfile | null }) {
  const records: CertificateRecord[] = [];
  for (const review of batch.certificate_reviews ?? []) {
    records.push({
      title: review.cert_type,
      source: "Batch record",
      details: review.recorded_on && review.review_due_on
        ? [`${review.date_label} ${review.recorded_on}`, `Review due ${review.review_due_on} · ${review.review_months} months from recorded date`]
        : ["Recorded date could not be read"],
    });
  }
  if (user?.bis_r_number?.trim()) {
    records.push({ title: "BIS Registration", source: "Workspace profile", details: [user.bis_r_number, profileReview(user.bis_status)] });
  }
  if (user?.epr_registration_number?.trim()) {
    records.push({ title: "EPR Registration", source: "Workspace profile", details: [user.epr_registration_number, profileReview(user.epr_status)] });
  }
  if (user?.iec_code?.trim()) {
    records.push({ title: "IEC Code", source: "Workspace profile", details: [user.iec_code] });
  }
  for (const title of new Set(batch.specs.certifications ?? [])) {
    const declaration = batch.specs.certification_declarations?.[title];
    const date = declaration?.at ? new Date(declaration.at) : null;
    const attributed = declaration?.by && declaration.by !== "00000000-0000-0000-0000-000000000000"
      && date && Number.isFinite(date.getTime());
    records.push({
      title,
      source: attributed ? "Operator declaration" : "Recorded claim",
      details: [attributed ? `Declared ${date.toISOString().slice(0, 10)} UTC` : "Declaration attribution unavailable"],
    });
  }

  return (
    <DashboardPanel>
      <h3 className="mb-4 flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-foreground">
        <FileCheck aria-hidden="true" className="h-4 w-4 text-muted-foreground" />
        Certificate records
      </h3>
      {batch.certificate_reviews == null && (
        <p className="mb-3 text-xs text-muted-foreground">Batch review dates are unavailable.</p>
      )}
      {records.length === 0 ? (
        <p className="py-4 text-center text-sm text-muted-foreground">No certificate records available.</p>
      ) : (
        <>
          <p className="mb-3 text-xs text-muted-foreground">
            Stated expiry is unavailable here. Review reminders use the recorded dates. Registry lookup results appear in Registry.
          </p>
          <ul className="space-y-2">
            {records.map(({ title, source, details }) => (
              <li key={`${source}:${title}`} className="flex flex-wrap items-start justify-between gap-2 rounded-md bg-muted p-3">
                <div className="min-w-0">
                  <p className="text-sm font-medium text-foreground">{title}</p>
                  {details.map((detail) => <p key={detail} className="break-words text-xs text-muted-foreground">{detail}</p>)}
                </div>
                <Badge variant="outline" className="text-xs">{source}</Badge>
              </li>
            ))}
          </ul>
        </>
      )}
    </DashboardPanel>
  );
}
