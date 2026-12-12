// Local types for batch detail page components
import type { Passport } from "@/lib/types";

export type MarketRegion = "INDIA" | "EU" | "GLOBAL";

export type DetailTab = "overview" | "passports" | "compliance" | "downloads" | "registry";

export interface PaginationInfo {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
  hasMore: boolean;
}

export interface PassportsResponse {
  passports: Passport[];
  page?: number;
  limit?: number;
  total?: number;
  total_pages?: number;
  has_more?: boolean;
}

// Single source of truth lives in lib/activation-blockers; re-exported here for
// the detail-page modules that import it from ./types.
export type { ActivationBlockers } from "@/lib/activation-blockers";

export type PublicationAssessment = "checking" | "unavailable" | "blocked" | "ready";

export interface BlockerAction {
  label: string;
  icon: React.ReactNode;
  onClick: () => void;
  loading: boolean;
}

export interface InlineFixFieldDef {
  type: "select" | "number" | "text";
  options?: { value: string; label: string }[];
}
