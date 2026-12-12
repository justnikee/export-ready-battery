import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { CertificateStatus } from "./CertificateStatus";
import { createMockBatch, createEmptyMockBatch } from "../__mocks__/batch.mock";

describe("CertificateStatus", () => {
  it("shows recorded dates as reminders without asserting a stated expiry", () => {
    const batch = createMockBatch();
    batch.certificate_reviews = [{
      field: "bis_certificate_issue_date", cert_type: "BIS IS 16046",
      date_label: "Issue date", review_months: 24, date_status: "recorded",
      recorded_on: "2024-02-29", review_due_on: "2026-02-28", days_until_review: 0,
    }];
    render(<CertificateStatus batch={batch} />);
    const bis = within(screen.getByText("BIS IS 16046").closest("li")!);
    expect(bis.getByText("Batch record")).toBeInTheDocument();
    expect(bis.getByText("Issue date 2024-02-29")).toBeInTheDocument();
    expect(bis.getByText("Review due 2026-02-28 · 24 months from recorded date")).toBeInTheDocument();
    expect(screen.getByText(/stated expiry is unavailable/i)).toBeInTheDocument();
  });

  it("does not assign a reminder to an invalid legacy date", () => {
    const batch = createEmptyMockBatch();
    batch.certificate_reviews = [{
      field: "un38_3_test_date", cert_type: "UN38.3",
      date_label: "Test date", review_months: 24, date_status: "invalid",
      recorded_on: null, review_due_on: null, days_until_review: null,
    }];
    render(<CertificateStatus batch={batch} />);
    expect(screen.getByText("Recorded date could not be read")).toBeInTheDocument();
    expect(screen.queryByText(/review due/i)).not.toBeInTheDocument();
  });

  it("distinguishes operator declarations, unattributed claims, and workspace review", () => {
    const batch = createEmptyMockBatch();
    batch.specs.certifications = ["AIS-156", "AIS-038"];
    batch.specs.certification_declarations = {
      "AIS-156": { by: "46000000-0000-4000-8000-000000000011", at: "2026-12-10T01:00:00Z" },
    };
    render(<CertificateStatus batch={batch} user={{ bis_r_number: "R-12345678", bis_status: "PENDING" }} />);
    const declared = within(screen.getByText("AIS-156").closest("li")!);
    expect(declared.getByText("Operator declaration")).toBeInTheDocument();
    expect(declared.getByText("Declared 2026-12-10 UTC")).toBeInTheDocument();
    const older = within(screen.getByText("AIS-038").closest("li")!);
    expect(older.getByText("Recorded claim")).toBeInTheDocument();
    expect(screen.getByText("Workspace document review pending")).toBeInTheDocument();
  });

  it("shows missing records without claiming an upload status", () => {
    render(<CertificateStatus batch={createEmptyMockBatch()} />);
    expect(screen.getByText("No certificate records available.")).toBeInTheDocument();
  });
});
