import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import api from "@/lib/api";
import { useBatchDetail } from "./useBatchDetail";

vi.mock("@/lib/api", () => ({ default: { get: vi.fn() } }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/context/auth-context", () => ({
  useAuth: () => ({ user: { id: "user-1", tenant_id: "tenant-1" }, refreshUser: vi.fn() }),
}));

describe("batch detail initial load", () => {
  it("requests compliance once and keeps readiness unavailable without a server assessment", async () => {
    vi.mocked(api.get).mockImplementation(async (url) => {
      if (String(url).endsWith("/compliance")) return { data: { compliance_score: 90, compliance_gaps: [] } };
      if (String(url).endsWith("/anchors")) return { data: { anchors: [] } };
      if (String(url).includes("/passports?")) return { data: { passports: [], page: 1, limit: 50, total: 0 } };
      return { data: { batch: { id: "batch-1", status: "DRAFT", market_region: "INDIA", specs: {} }, passport_count: 0 } };
    });
    const queryClient = new QueryClient();
    const { result, unmount } = renderHook(() => useBatchDetail("batch-1", "/dashboard/batches/batch-1"), {
      wrapper: ({ children }) => (
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
      ),
    });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(vi.mocked(api.get).mock.calls.filter(([url]) => String(url).endsWith("/compliance"))).toHaveLength(1);
    expect(result.current.publicationAssessment).toBe("unavailable");
    await waitFor(() => expect(result.current.complianceScore).toBe(90));
    unmount();
  });

  it("uses the server blocker set, independent of the compliance score", async () => {
    vi.mocked(api.get).mockImplementation(async (url) => {
      if (String(url).endsWith("/compliance")) return {
        data: { compliance_score: 100, compliance_gaps: [], activation: { valid: false, missing: ["tenant.eu_contact_email"], errors: [], warnings: [] } },
      };
      return { data: { batch: { id: "batch-1", status: "DRAFT", market_region: "EU", specs: {} } } };
    });
    const queryClient = new QueryClient();
    const { result } = renderHook(() => useBatchDetail("batch-1", "/dashboard/batches/batch-1"), {
      wrapper: ({ children }) => <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>,
    });
    await waitFor(() => expect(result.current.publicationAssessment).toBe("blocked"));
    expect(result.current.activationResult.blocking).toEqual(["tenant.eu_contact_email"]);
    await act(async () => result.current.reviewPublication());
    expect(result.current.publicationQuote).toBeNull();
  });
});
