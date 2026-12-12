import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { BatchStatusCard } from "./BatchStatusCard";
import { createMockBatch } from "./__mocks__/batch.mock";

describe("BatchStatusCard", () => {
  it("renders the lifecycle stepper and a single batch-data section", () => {
    render(
      <BatchStatusCard
        batch={createMockBatch({ status: "DRAFT" })}
        activationBlockerCount={2}
        passportCount={0}
        publicationAssessment="blocked"
        region="INDIA"
      />,
    );
    // Stepper stages
    expect(screen.getByText("Created")).toBeInTheDocument();
    expect(screen.getByText("Activated")).toBeInTheDocument();
    expect(screen.getByText("Batch data")).toBeInTheDocument();
    expect(screen.getByText("Specs recorded")).toBeInTheDocument();
    expect(screen.getByText(/clear 2 activation requirements/i)).toBeInTheDocument();
  });

  it("does not duplicate stage signals as readiness chips", () => {
    render(
      <BatchStatusCard
        batch={createMockBatch({ status: "ACTIVE" })}
        activationBlockerCount={0}
        passportCount={10}
        publicationAssessment="ready"
        region="INDIA"
      />,
    );
    // "Passports" appears only as a stepper stage label ("Passports issued"),
    // never as a duplicate readiness chip labelled exactly "Passports".
    expect(screen.queryByText("Passports")).not.toBeInTheDocument();
    expect(screen.getByText("Passports issued")).toBeInTheDocument();
  });

  it("shows the Carbon chip for EU but not India", () => {
    const { rerender } = render(
      <BatchStatusCard
        batch={createMockBatch({ status: "ACTIVE", market_region: "EU" })}
        activationBlockerCount={0}
        passportCount={5}
        publicationAssessment="ready"
        region="EU"
      />,
    );
    expect(screen.getByText("Carbon estimate recorded")).toBeInTheDocument();

    rerender(
      <BatchStatusCard
        batch={createMockBatch({ status: "ACTIVE", market_region: "INDIA" })}
        activationBlockerCount={0}
        passportCount={5}
        publicationAssessment="ready"
        region="INDIA"
      />,
    );
    expect(screen.queryByText("Carbon estimate recorded")).not.toBeInTheDocument();
  });
});
