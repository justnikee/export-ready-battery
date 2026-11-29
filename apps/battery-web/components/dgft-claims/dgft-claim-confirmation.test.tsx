import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import DGFTClaimFormDialog from "./dgft-claim-form-dialog";

const { post } = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock("@/lib/api", () => ({
  default: {
    get: async (path: string) => ({ data: path === "/batches" ? { batches: [] } : {
      schemes: [{ scheme_type: "RODTEP", name: "RoDTEP", required_documents: [],
        calculation_method: "percentage_of_fob", default_rate: 1.5 }],
    } }),
    post,
  },
}));

it("opens review without saving and creates a single draft on confirmation", async () => {
  const onSaved = vi.fn();
  render(<DGFTClaimFormDialog open onOpenChange={() => {}} onSaved={onSaved} />);
  fireEvent.click(await screen.findByRole("button", { name: /RoDTEP/i }));
  const next = () => fireEvent.click(screen.getByRole("button", { name: "Next" }));
  next();
  fireEvent.change(screen.getByLabelText(/Period Start/), { target: { value: "2026-11-01" } });
  fireEvent.change(screen.getByLabelText(/Period End/), { target: { value: "2026-11-15" } });
  next();
  fireEvent.change(screen.getByLabelText(/Export Value/), { target: { value: "1000" } });
  next();
  expect(screen.getByText("Not calculated")).toBeTruthy();
  expect(post).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Create Draft" }));
  await waitFor(() => expect(onSaved).toHaveBeenCalledOnce());
  expect(post).toHaveBeenCalledOnce();
  expect(post).toHaveBeenCalledWith("/dgft-claims", expect.objectContaining({ export_value_inr: 1000 }));
});
