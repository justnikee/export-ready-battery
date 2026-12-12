package services

import (
	"fmt"
	"sync"

	"github.com/anvayalabs/battery-api/internal/compliance"
	"github.com/anvayalabs/battery-api/internal/compliance/battery"
	"github.com/anvayalabs/battery-api/internal/models"
)

// defaultRegistry is a lazily-initialized compliance registry containing the
// built-in validators. It is used by ValidateActivationCompliance so that
// the standalone function can delegate market-specific rules to the same
// validators used by the BatchService, eliminating drift between the
// activation gate and the compliance scoring engine.
var defaultRegistry *compliance.Registry
var defaultRegistryOnce sync.Once

func getDefaultRegistry() *compliance.Registry {
	defaultRegistryOnce.Do(func() {
		r := compliance.NewRegistry()
		r.Register(models.ProductTypeBattery, models.MarketRegionIndia, battery.NewIndiaValidator())
		r.Register(models.ProductTypeBattery, models.MarketRegionEU, battery.NewEUValidator())
		defaultRegistry = r
	})
	return defaultRegistry
}

// ActivationComplianceResult captures missing or invalid fields for activation
type ActivationComplianceResult struct {
	Valid     bool           `json:"valid"`
	Missing   []string       `json:"missing"`
	Errors    []string       `json:"errors"`
	Warnings  []string       `json:"warnings,omitempty"`
	Readiness BatchReadiness `json:"readiness"`
}

func (r *ActivationComplianceResult) AddError(field, message string) {
	r.Valid = false
	r.Errors = append(r.Errors, message)
	r.Readiness.AddIssue(BatchReadinessIssue{Field: field, Severity: "ERROR", Message: message})
}

// ValidateActivationCompliance enforces design_system.md rules at batch activation.
//
// Deprecated: Use BatchService.ValidateActivation when a registry is available.
// This standalone function remains for backward compatibility in tests and
// delegates market-specific rules to the built-in compliance registry.
func ValidateActivationCompliance(batch *models.Batch, tenant *models.Tenant) ActivationComplianceResult {
	return validateActivationWithRegistry(batch, tenant, getDefaultRegistry())
}

// validateActivationWithRegistry performs activation gating by running
// activation-common checks first, then delegating market-specific regulatory
// validation to the provided compliance registry.
func validateActivationWithRegistry(batch *models.Batch, tenant *models.Tenant, registry *compliance.Registry) ActivationComplianceResult {
	readiness := NewBatchReadiness(BatchReadinessPublication)
	if batch == nil || tenant == nil {
		readiness.AddIssue(BatchReadinessIssue{Field: "context", Severity: "ERROR", Message: "Batch and workspace are required"})
		return ActivationComplianceResult{
			Valid:     false,
			Missing:   []string{"batch and tenant are required"},
			Readiness: readiness,
		}
	}

	productType := batch.ProductType
	if !productType.IsValid() || productType == models.ProductTypeElectronics {
		productType = models.DefaultProductType()
	}

	missing := []string{}
	errors := []string{}
	warnings := []string{}

	addMissing := func(field, legacy, message string) {
		missing = append(missing, legacy)
		readiness.AddIssue(BatchReadinessIssue{Field: field, Severity: "ERROR", Message: message})
	}

	// Common required fields (all markets)
	if batch.ModelName == "" {
		addMissing("batch.model_name", "batch.model_name", "Model name is required")
	}
	if productType == models.ProductTypeBattery {
		if batch.Specs.Chemistry == "" {
			addMissing("batch.specs.chemistry", "batch.specs.chemistry", "Battery chemistry is required")
		}
		// Capacity is treated as rated capacity for compliance purposes.
		if batch.Specs.Capacity == "" {
			addMissing("batch.specs.capacity", "batch.specs.capacity (rated_capacity)", "Rated capacity is required")
		}
	}
	if batch.ManufacturingStartDate == nil {
		addMissing("batch.manufacturing_start_date", "batch.manufacturing_start_date", "Manufacturing start date is required")
	}
	if batch.ManufacturingEndDate == nil {
		addMissing("batch.manufacturing_end_date", "batch.manufacturing_end_date", "Manufacturing end date is required")
	}

	// Market-specific regulatory validation via the registry.
	result, err := registry.ValidateBatch(productType, batch.MarketRegion, batch, tenant)
	if err != nil {
		// If no validator is registered, treat it as a hard error.
		message := fmt.Sprintf("compliance registry error: %v", err)
		errors = append(errors, message)
		readiness.AddIssue(BatchReadinessIssue{Field: "compliance_registry", Severity: "ERROR", Message: message})
	} else {
		missing = append(missing, result.Missing...)
		errors = append(errors, result.Errors...)
		warnings = append(warnings, result.Warnings...)
		for _, gap := range result.Gaps {
			readiness.AddIssue(BatchReadinessIssue{Field: gap.Field, Market: gap.Market, Regulation: gap.Regulation, Severity: gap.Severity, Message: gap.Message})
		}
		// The registered battery validators emit a Gap for every issue. Keep
		// the legacy verdict authoritative for validators returning strings only.
		if len(result.Gaps) == 0 {
			for _, field := range result.Missing {
				readiness.AddIssue(BatchReadinessIssue{Field: field, Severity: "ERROR", Message: field + " is required"})
			}
			for _, message := range result.Errors {
				readiness.AddIssue(BatchReadinessIssue{Field: "compliance", Severity: "ERROR", Message: message})
			}
			for _, message := range result.Warnings {
				readiness.AddIssue(BatchReadinessIssue{Field: "compliance", Severity: "WARNING", Message: message})
			}
		}
	}

	valid := len(missing) == 0 && len(errors) == 0
	return ActivationComplianceResult{
		Valid:     valid,
		Readiness: readiness,
		Missing:   missing,
		Errors:    errors,
		Warnings:  warnings,
	}
}
