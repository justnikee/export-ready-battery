package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/anvayalabs/battery-api/internal/events"
	"github.com/anvayalabs/battery-api/internal/middleware"
	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/anvayalabs/battery-api/internal/repository"
	"github.com/anvayalabs/battery-api/internal/services"

	"github.com/google/uuid"
)

// Package represents a billing package for quota purchase. Quota is metered
// per passport (see ActivateBatch), not per batch — `PricePerBatch`/`price_per_batch`
// is a legacy field name kept for frontend API-contract stability; it means
// "price per quota unit" (i.e. per passport).
type Package struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Price                int      `json:"price"`         // Price in paise (INR)
	DisplayPrice         string   `json:"display_price"` // Formatted price string
	Quota                int      `json:"quota"`         // Number of passport activation slots
	PricePerBatch        string   `json:"price_per_batch"`
	Description          string   `json:"description"`
	Features             []string `json:"features"`
	IsPopular            bool     `json:"is_popular,omitempty"`
	IsEnterprise         bool     `json:"is_enterprise,omitempty"`
	BillingCycleDays     int      `json:"billing_cycle_days,omitempty"`
	MonthlyEquivalentINR int      `json:"monthly_equivalent_inr,omitempty"`
}

// tierDisplayMeta holds the display-only fields (feature bullets, popular/
// enterprise flags) shared by a tier's monthly and annual SKU — these don't
// live in services.Packages since they're presentation, not billing, data.
type tierDisplayMeta struct {
	name         string
	pricePerUnit string
	description  string
	isPopular    bool
	features     []string
}

var tierDisplayMetaBySKUPrefix = map[string]tierDisplayMeta{
	"starter": {
		name:         "Starter License",
		pricePerUnit: "₹30",
		description:  "Perfect for pilot runs and small scale manufacturing.",
		features: []string{
			"500 Passport Activations / month",
			"2 Team Seats",
			"Standard PDF Label Generation",
			"India Compliance (EPR/BIS)",
			"Email Support (48h SLA)",
			"Basic Analytics",
		},
	},
	"growth": {
		name:         "Growth License",
		pricePerUnit: "₹9",
		description:  "For high-volume production and export compliance.",
		isPopular:    true,
		features: []string{
			"Everything in Starter",
			"5,000 Passport Activations / month",
			"10 Team Seats",
			"Priority Label Generation",
			"Importer Mode (China/Korea)",
			"Priority Support (24h SLA) + Onboarding Call",
		},
	},
}

// AddOn represents a purchasable top-up (extra quota or an extra seat) — see
// PRICING_AND_PACKAGING_STRATEGY.md §4 "Overage & Add-On Packs". Unlike a
// Package, buying one never changes plan_type/subscription_expires_at.
type AddOn struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // "quota_addon" | "seat_addon"
	Price        int    `json:"price"`
	DisplayPrice string `json:"display_price"`
	Quota        int    `json:"quota,omitempty"`
	SeatBonus    int    `json:"seat_bonus,omitempty"`
	Description  string `json:"description"`
}

// GetPackages handles GET /api/v1/billing/packages
func (h *Handler) GetPackages(w http.ResponseWriter, r *http.Request) {
	// Tier SKUs are derived from services.Packages (the single source of
	// truth also used for order creation/verification) rather than kept as a
	// separate hardcoded copy here — that duplication is exactly what caused
	// prices to drift out of sync with the purchasable SKUs previously.
	var packages []Package
	for _, id := range []string{"starter", "starter-annual", "growth", "growth-annual"} {
		pkg, ok := services.GetPackage(id)
		if !ok {
			continue
		}
		meta := tierDisplayMetaBySKUPrefix[strings.TrimSuffix(id, "-annual")]
		packages = append(packages, Package{
			ID:                   pkg.ID,
			Name:                 meta.name,
			Price:                int(pkg.PricePaise),
			DisplayPrice:         fmt.Sprintf("₹%d", pkg.PriceINR),
			Quota:                pkg.QuotaUnits,
			PricePerBatch:        meta.pricePerUnit,
			Description:          meta.description,
			Features:             meta.features,
			IsPopular:            meta.isPopular,
			BillingCycleDays:     pkg.BillingCycleDays,
			MonthlyEquivalentINR: pkg.MonthlyEquivalentINR,
		})
	}
	packages = append(packages, Package{
		ID:            "enterprise",
		Name:          "Enterprise License",
		Price:         0, // Custom pricing — direct sales, floor ~₹1,50,000/mo
		DisplayPrice:  "Custom",
		Quota:         50000,
		PricePerBatch: "Contact Us",
		Description:   "Industrial scale solution for large manufacturers.",
		IsEnterprise:  true,
		Features: []string{
			"Everything in Growth",
			"50,000+ Passport Activations / month",
			"Up to 100 Team Seats",
			"Custom Label Formats",
			"Dedicated CSM + SLA Guarantees",
			"SSO/SAML & Multi-Entity Support",
		},
	})

	// Only show add-ons priced for the tenant's *current* plan (e.g. a Starter
	// tenant sees the Starter-rate extra-500-passports pack, not Growth's
	// cheaper one — CreateRazorpayOrder enforces this server-side regardless).
	tenantPlan := services.PlanStarter
	if tenantIDStr := middleware.GetTenantID(r.Context()); tenantIDStr != "" {
		if tenantID, err := uuid.Parse(tenantIDStr); err == nil {
			if plan, _, _, err := h.repo.GetTenantSubscriptionStatus(r.Context(), tenantID); err == nil {
				tenantPlan = plan
			}
		}
	}

	var addOns []AddOn
	for _, id := range services.AddOnPackageIDsForPlan(tenantPlan) {
		pkg, ok := services.GetPackage(id)
		if !ok {
			continue
		}
		addOns = append(addOns, AddOn{
			ID:           pkg.ID,
			Name:         pkg.Name,
			Kind:         string(pkg.Kind),
			Price:        int(pkg.PricePaise),
			DisplayPrice: fmt.Sprintf("₹%d", pkg.PriceINR),
			Quota:        pkg.QuotaUnits,
			SeatBonus:    pkg.SeatBonus,
			Description:  pkg.Description,
		})
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"packages": packages,
		"add_ons":  addOns,
	})
}

func (h *Handler) GetBalance(w http.ResponseWriter, r *http.Request) {
	// Extract tenant ID using helper
	tenantIDStr := middleware.GetTenantID(r.Context())
	if tenantIDStr == "" {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid tenant ID")
		return
	}

	balance, err := h.repo.GetQuotaBalance(r.Context(), tenantID)
	if err != nil {
		slog.Error("Failed to get quota balance", "error", err)
		respondError(w, http.StatusInternalServerError, "Failed to retrieve balance")
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"quota_balance": balance,
	})
}

// GetTransactions handles GET /api/v1/billing/transactions
func (h *Handler) GetTransactions(w http.ResponseWriter, r *http.Request) {
	tenantIDStr := middleware.GetTenantID(r.Context())
	if tenantIDStr == "" {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid tenant ID")
		return
	}

	transactions, err := h.repo.ListTransactions(r.Context(), tenantID, 50)
	if err != nil {
		slog.Error("Failed to get transactions", "error", err)
		respondError(w, http.StatusInternalServerError, "Failed to retrieve transactions")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"transactions": transactions,
		"count":        len(transactions),
	})
}

// ActivateBatch handles POST /api/v1/batches/{id}/activate
func (h *Handler) ActivateBatch(w http.ResponseWriter, r *http.Request) {
	// Get batch ID from path
	idStr := r.PathValue("id")
	batchID, err := uuid.Parse(idStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid batch ID format")
		return
	}

	// Get tenant ID
	tenantIDStr := middleware.GetTenantID(r.Context())
	if tenantIDStr == "" {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid tenant ID")
		return
	}

	// SECURITY: Enforce onboarding completion before batch activation
	if !h.checkIfOnboardingCompleted(w, r) {
		return
	}

	// Get batch to verify ownership and status
	batch, err := h.repo.GetBatch(r.Context(), batchID, tenantID)
	if err != nil {
		respondError(w, http.StatusNotFound, "Batch not found")
		return
	}

	// Verify ownership
	if batch.TenantID != tenantID {
		respondError(w, http.StatusForbidden, "Access denied")
		return
	}

	// Check if already active
	if batch.Status != models.BatchStatusDraft {
		respondError(w, http.StatusBadRequest, "Only DRAFT batches can be activated")
		return
	}

	// Accept bodyless calls from existing API clients. The dashboard submits
	// both reviewed values so a changed count or balance requires fresh consent.
	var reviewed struct {
		PassportCount *int `json:"passport_count"`
		QuotaBalance  *int `json:"quota_balance"`
	}
	if r.Body != nil {
		err := json.NewDecoder(r.Body).Decode(&reviewed)
		if !errors.Is(err, io.EOF) && (err != nil || reviewed.PassportCount == nil || reviewed.QuotaBalance == nil ||
			*reviewed.PassportCount < 0 || *reviewed.QuotaBalance < 0) {
			respondError(w, http.StatusBadRequest, "Expected reviewed passport_count and quota_balance")
			return
		}
	}

	// Compliance hard-block at activation
	tenant, err := h.repo.GetTenant(r.Context(), tenantID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to retrieve tenant details")
		return
	}
	tree, err := h.repo.GetComponentTreeByBatch(r.Context(), batchID, tenantID)
	if err != nil {
		respondIssuanceError(w, err)
		return
	}
	batch.Specs.Components = convertComponentTree(tree)
	compliance := h.assessBatchPublication(batch, tenant)
	if !compliance.Valid {
		respondJSON(w, http.StatusForbidden, map[string]interface{}{
			"error":     "Compliance requirements missing or invalid. Activation blocked.",
			"missing":   compliance.Missing,
			"readiness": compliance.Readiness,
			"errors":    compliance.Errors,
			"warnings":  compliance.Warnings,
		})
		return
	}

	// Re-validate and freeze the current data under the same lock as metering.
	var lockedAssessment *services.BatchReadiness
	balance, err := h.repo.ActivateBatchAtomic(r.Context(), batchID, tenantID, func(lockedBatch *models.Batch, lockedTenant *models.Tenant, tree []*repository.ComponentTreeNode) (json.RawMessage, error) {
		if reviewed.PassportCount != nil && (*reviewed.PassportCount != lockedBatch.TotalPassports ||
			*reviewed.QuotaBalance != lockedTenant.QuotaBalance) {
			return nil, fmt.Errorf("%w: passport count or credit balance changed. Review publication again", repository.ErrIssuanceChanged)
		}
		lockedBatch.Specs.Components = convertComponentTree(tree)
		result := h.assessBatchPublication(lockedBatch, lockedTenant)
		lockedAssessment = &result.Readiness
		if !result.Valid {
			return nil, repository.ErrIssuanceChanged
		}
		return h.issuanceSnapshot(r.Context(), lockedBatch, lockedTenant, tree)
	})
	if err != nil {
		if errors.Is(err, repository.ErrIssuanceChanged) && lockedAssessment != nil && lockedAssessment.Status == "blocked" {
			respondJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "readiness": lockedAssessment})
		} else {
			respondIssuanceError(w, err)
		}
		return
	}

	// Phase 3: run compliance engine asynchronously (non-blocking).
	// If batchService is not wired (tests / legacy startup), skip gracefully.
	if h.batchService != nil {
		// Re-fetch the batch now that it is ACTIVE so validators see the correct status.
		activeBatch, fetchErr := h.repo.GetBatch(r.Context(), batchID, tenantID)
		if fetchErr == nil {
			go h.batchService.RunAndSaveCompliance(context.Background(), batchID, activeBatch, tenant)
		} else {
			slog.Warn("ActivateBatch: could not re-fetch batch for compliance run", "error", fetchErr)
		}
	}

	// Phase 3: publish domain event (non-blocking).
	if h.eventBus != nil {
		h.eventBus.Publish(&events.BatchActivatedPayload{
			BatchID:      batchID.String(),
			TenantID:     tenantID.String(),
			ProductType:  string(batch.ProductType),
			MarketRegion: string(batch.MarketRegion),
		})
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":       "Batch activated successfully",
		"readiness":     lockedAssessment,
		"batch_id":      batchID,
		"quota_balance": balance,
	})
}

// DownloadInvoice handles GET /api/v1/billing/invoices/{payment_id}/download
func (h *Handler) DownloadInvoice(w http.ResponseWriter, r *http.Request) {
	tenantID, err := parseTenantID(r)
	if err != nil {
		respondError(w, http.StatusUnauthorized, "Invalid tenant")
		return
	}

	paymentID := r.PathValue("payment_id")
	if paymentID == "" {
		respondError(w, http.StatusBadRequest, "Payment ID is required")
		return
	}

	// Fetch tenant details for invoice info
	tenant, err := h.repo.GetTenant(r.Context(), tenantID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to retrieve tenant details")
		return
	}

	// Fetch transaction details
	tx, err := h.repo.GetTransactionByPaymentID(r.Context(), tenantID, paymentID)
	if err != nil {
		slog.Error("Invoice download: transaction not found", "payment_id", paymentID, "error", err)
		respondError(w, http.StatusNotFound, "Transaction details not found for payment ID")
		return
	}

	// Determine package
	pkg := services.Packages["starter"] // default fallback
	if strings.Contains(strings.ToLower(tx.Description), "growth") {
		pkg = services.Packages["growth"]
	}

	// Generate PDF
	buf, err := services.GenerateInvoicePDF(tenant, pkg, paymentID)
	if err != nil {
		slog.Error("Failed to generate invoice PDF", "payment_id", paymentID, "error", err)
		respondError(w, http.StatusInternalServerError, "Failed to generate invoice PDF")
		return
	}

	// Set headers for file download
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=invoice_%s.pdf", paymentID))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))

	_, _ = io.Copy(w, buf)
}
