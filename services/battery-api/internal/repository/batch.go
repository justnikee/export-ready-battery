package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/anvayalabs/battery-api/internal/models"
)

// CreateBatchRequest contains all parameters for creating a batch.
// Battery-specific fields (CellSource, HSNCode, BISNumber, etc.) are stored
// inside Specs JSONB — do not set them as top-level fields.
var ErrReleasedRevisionRequired = errors.New("select a released model revision from this workspace")

type CreateBatchRequest struct {
	WizardDraft      *BatchWizardDraftRef
	ModelRevisionID  *uuid.UUID
	TenantID         uuid.UUID
	BatchName        string
	ModelName        string
	Specs            models.BatchSpec
	MarketRegion     models.MarketRegion
	ProductType      models.ProductType // v2: defaults to BATTERY if empty
	PLICompliant     bool
	DomesticValueAdd float64

	// Manufacturing window
	ManufacturingStartDate *time.Time
	ManufacturingEndDate   *time.Time

	// EU Battery Regulation 2023/1542 compliance fields
	CEMarking                   bool
	CarbonPerformanceClass      string
	RemovableAndReplaceable     bool
	NotifiedBodyNumber          string
	DeclarationOfConformityPath string

	// GS1 Digital Link GTIN for EU Battery Passport QR code compliance
	GTIN string

	CarbonFootprintResult json.RawMessage
}

// CreateBatch creates a new batch with dual-mode support
func (r *Repository) CreateBatch(ctx context.Context, req CreateBatchRequest) (*models.Batch, error) {
	if req.WizardDraft == nil {
		return insertBatch(ctx, r.db.Pool, req)
	}
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE public.batch_wizard_drafts SET form_data=NULL
		WHERE tenant_id=$1 AND id=$2 AND version=$3 AND form_data IS NOT NULL`,
		req.TenantID, req.WizardDraft.ID, req.WizardDraft.Version)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrBatchWizardDraftChanged
	}
	batch, err := insertBatch(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return batch, nil
}

func insertBatch(ctx context.Context, db execer, req CreateBatchRequest) (*models.Batch, error) {
	// Default to GLOBAL if not specified
	marketRegion := req.MarketRegion
	if marketRegion == "" {
		marketRegion = models.MarketRegionGlobal
	}

	// v2: Default product type to BATTERY
	productType := req.ProductType
	if !productType.IsValid() {
		productType = models.DefaultProductType()
	}

	// Ensure GTIN is synchronized between top-level field and specs JSONB
	req.Specs.CertificationDeclarations = nil
	specs := req.Specs
	specs.GTIN = req.GTIN

	batch := &models.Batch{
		ID:                          uuid.New(),
		TenantID:                    req.TenantID,
		BatchName:                   req.BatchName,
		ModelName:                   req.ModelName,
		ModelRevisionID:             req.ModelRevisionID,
		Specs:                       specs,
		CreatedAt:                   time.Now(),
		ProductType:                 productType,
		SchemaVersion:               1,
		MarketRegion:                marketRegion,
		PLICompliant:                req.PLICompliant,
		DomesticValueAdd:            req.DomesticValueAdd,
		ManufacturingStartDate:      req.ManufacturingStartDate,
		ManufacturingEndDate:        req.ManufacturingEndDate,
		CEMarking:                   req.CEMarking,
		CarbonPerformanceClass:      req.CarbonPerformanceClass,
		RemovableAndReplaceable:     req.RemovableAndReplaceable,
		NotifiedBodyNumber:          req.NotifiedBodyNumber,
		DeclarationOfConformityPath: req.DeclarationOfConformityPath,
		GTIN:                        req.GTIN,
	}

	specsJSON, err := json.Marshal(req.Specs)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal specs: %w", err)
	}

	var carbonJSON interface{}
	if len(req.CarbonFootprintResult) > 0 {
		carbonJSON = string(req.CarbonFootprintResult)
		batch.CarbonFootprintResult = req.CarbonFootprintResult
	}

	query := `INSERT INTO public.batches
		(id, tenant_id, batch_name, model_name, specs, created_at, status, market_region, pli_compliant, domestic_value_add,
		 manufacturing_start_date, manufacturing_end_date,
		 carbon_footprint_result,
		 product_type, schema_version,
		 ce_marking, carbon_performance_class, removable_and_replaceable, notified_body_number, declaration_of_conformity_path,
		 gtin, model_revision_id)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14, $15, $16, $17, $18, $19, $20, $21, $22)`

	_, err = db.Exec(ctx, query,
		batch.ID,
		batch.TenantID,
		batch.BatchName,
		batch.ModelName,
		string(specsJSON), // Pass as string, let PostgreSQL cast to jsonb
		batch.CreatedAt,
		models.BatchStatusDraft, // New batches start as DRAFT
		string(marketRegion),
		batch.PLICompliant,
		batch.DomesticValueAdd,
		req.ManufacturingStartDate,
		req.ManufacturingEndDate,
		carbonJSON,
		string(productType),
		batch.SchemaVersion,
		batch.CEMarking,
		nullIfEmpty(batch.CarbonPerformanceClass),
		batch.RemovableAndReplaceable,
		batch.NotifiedBodyNumber,
		batch.DeclarationOfConformityPath,
		batch.GTIN, batch.ModelRevisionID,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "batch_released_revision" {
			return nil, ErrReleasedRevisionRequired
		}
		return nil, fmt.Errorf("failed to create batch: %w", err)
	}

	return batch, nil
}

// GetBatch retrieves a batch by ID with all dual-mode fields
// SECURITY: Requires tenantID to prevent IDOR attacks
func (r *Repository) GetBatch(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) (*models.Batch, error) {
	return getBatch(ctx, r.db.Pool, id, tenantID)
}

func getBatch(ctx context.Context, q rowQuerier, id, tenantID uuid.UUID) (*models.Batch, error) {
	batch := &models.Batch{}
	var specsJSON []byte
	var marketRegion string
	var manufacturingStart, manufacturingEnd *time.Time

	query := `SELECT b.id, b.tenant_id, b.batch_name, b.model_name, b.model_revision_id, b.specs, b.created_at,
	          COALESCE(b.status, 'DRAFT') as status,
	          COALESCE(b.market_region, 'GLOBAL') as market_region,
	          COALESCE(b.pli_compliant, false),
	          COALESCE(b.domestic_value_add, 0),
	          b.manufacturing_start_date,
	          b.manufacturing_end_date,
	          b.carbon_footprint_result,
	          COALESCE(b.product_type, 'BATTERY') as product_type,
	          COALESCE(b.schema_version, 1) as schema_version,
	          COALESCE(b.compliance_score, 0) as compliance_score,
	          b.compliance_gaps,
	          COALESCE(b.ce_marking, false),
	          COALESCE(b.carbon_performance_class, '') as carbon_performance_class,
	          COALESCE(b.removable_and_replaceable, false),
	          COALESCE(b.notified_body_number, '') as notified_body_number,
	          COALESCE(b.declaration_of_conformity_path, '') as declaration_of_conformity_path,
	          COALESCE(b.gtin, '') as gtin,
	          COUNT(p.uuid)::int as total_passports
	          FROM public.batches b
	          LEFT JOIN public.passports p ON b.id = p.batch_id AND p.deleted_at IS NULL
	          WHERE b.id = $1 AND b.tenant_id = $2 AND b.deleted_at IS NULL
	          GROUP BY b.id`

	var productType string
	err := q.QueryRow(ctx, query, id, tenantID).Scan(
		&batch.ID,
		&batch.TenantID,
		&batch.BatchName,
		&batch.ModelName, &batch.ModelRevisionID,
		&specsJSON,
		&batch.CreatedAt,
		&batch.Status,
		&marketRegion,
		&batch.PLICompliant,
		&batch.DomesticValueAdd,
		&manufacturingStart,
		&manufacturingEnd,
		&batch.CarbonFootprintResult,
		&productType,
		&batch.SchemaVersion,
		&batch.ComplianceScore,
		&batch.ComplianceGaps,
		&batch.CEMarking,
		&batch.CarbonPerformanceClass,
		&batch.RemovableAndReplaceable,
		&batch.NotifiedBodyNumber,
		&batch.DeclarationOfConformityPath,
		&batch.GTIN,
		&batch.TotalPassports,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("batch not found")
		}
		return nil, fmt.Errorf("failed to get batch: %w", err)
	}

	if err := json.Unmarshal(specsJSON, &batch.Specs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal specs: %w", err)
	}

	batch.MarketRegion = models.MarketRegion(marketRegion)
	batch.ProductType = models.ProductType(productType)
	batch.ManufacturingStartDate = manufacturingStart
	batch.ManufacturingEndDate = manufacturingEnd

	return batch, nil
}

// ListBatches retrieves batches for a tenant with dual-mode fields and pagination
func (r *Repository) ListBatches(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, limit, offset int) ([]*models.Batch, int, error) {
	return r.ListBatchesFiltered(ctx, tenantID, productType, limit, offset, "", "", nil)
}

// ListBatchesFiltered retrieves batches for a tenant with optional status,
// text-search, and market_region filters applied server-side (P-07).
// Empty status/search/marketRegions mean "no filter" for that dimension.
// Search matches batch name, model name, or batch ID (partial, case-insensitive).
// marketRegions values are compared to COALESCE(market_region::text, 'GLOBAL').
func (r *Repository) ListBatchesFiltered(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, limit, offset int, status, search string, marketRegions []string) ([]*models.Batch, int, error) {
	// Default limit if not specified
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200 // Cap at 200
	}
	if marketRegions == nil {
		marketRegions = []string{}
	}

	// Get total count first (same filters as the page query)
	var totalCount int
	countQuery := `SELECT COUNT(*) FROM public.batches
	          WHERE tenant_id = $1 AND deleted_at IS NULL
	            AND ($2 = '' OR product_type = $2)
	            AND ($3 = '' OR COALESCE(status, 'DRAFT') = $3)
	            AND ($4 = '' OR batch_name ILIKE '%' || $4 || '%'
	                 OR COALESCE(model_name, '') ILIKE '%' || $4 || '%'
	                 OR id::text ILIKE '%' || $4 || '%')
	            AND (cardinality($5::text[]) = 0
	                 OR COALESCE(market_region::text, 'GLOBAL') = ANY($5::text[]))`
	if err := r.db.Pool.QueryRow(ctx, countQuery, tenantID, productType, status, search, marketRegions).Scan(&totalCount); err != nil {
		return nil, 0, fmt.Errorf("failed to count batches: %w", err)
	}

	query := `SELECT b.id, b.tenant_id, b.batch_name, b.model_name, b.model_revision_id, b.specs, b.created_at,
	          COALESCE(b.status, 'DRAFT') as status,
	          COALESCE(b.market_region::text, 'GLOBAL') as market_region,
	          COALESCE(b.pli_compliant, false),
	          COALESCE(b.domestic_value_add, 0),
	          b.manufacturing_start_date,
	          b.manufacturing_end_date,
	          b.carbon_footprint_result,
	          COALESCE(b.product_type, 'BATTERY') as product_type,
	          COALESCE(b.schema_version, 1) as schema_version,
	          COALESCE(b.compliance_score, 0) as compliance_score,
	          b.compliance_gaps,
	          COALESCE(b.ce_marking, false),
	          COALESCE(b.carbon_performance_class, '') as carbon_performance_class,
	          COALESCE(b.removable_and_replaceable, false),
	          COALESCE(b.notified_body_number, '') as notified_body_number,
	          COALESCE(b.declaration_of_conformity_path, '') as declaration_of_conformity_path,
	          COALESCE(b.gtin, '') as gtin,
	          COUNT(p.uuid)::int as total_passports
	          FROM public.batches b
	          LEFT JOIN public.passports p ON b.id = p.batch_id AND p.deleted_at IS NULL
	          WHERE b.tenant_id = $1 AND b.deleted_at IS NULL AND ($4 = '' OR b.product_type = $4)
	            AND ($5 = '' OR COALESCE(b.status, 'DRAFT') = $5)
	            AND ($6 = '' OR b.batch_name ILIKE '%' || $6 || '%'
	                 OR COALESCE(b.model_name, '') ILIKE '%' || $6 || '%'
	                 OR b.id::text ILIKE '%' || $6 || '%')
	            AND (cardinality($7::text[]) = 0
	                 OR COALESCE(b.market_region::text, 'GLOBAL') = ANY($7::text[]))
	          GROUP BY b.id, b.tenant_id, b.batch_name, b.model_name, b.model_revision_id, b.specs, b.created_at, b.status,
	                   b.market_region, b.pli_compliant, b.domestic_value_add,
	                   b.manufacturing_start_date, b.manufacturing_end_date,
	                   b.carbon_footprint_result, b.product_type, b.schema_version, b.compliance_score, b.compliance_gaps,
	                   b.ce_marking, b.carbon_performance_class, b.removable_and_replaceable,
	                   b.notified_body_number, b.declaration_of_conformity_path, b.gtin
	          ORDER BY b.created_at DESC
	          LIMIT $2 OFFSET $3`

	rows, err := r.db.Pool.Query(ctx, query, tenantID, limit, offset, productType, status, search, marketRegions)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list batches: %w", err)
	}
	defer rows.Close()

	var batches []*models.Batch
	for rows.Next() {
		batch := &models.Batch{}
		var specsJSON []byte
		var marketRegion string
		var manufacturingStart, manufacturingEnd *time.Time
		var productType string

		if err := rows.Scan(
			&batch.ID,
			&batch.TenantID,
			&batch.BatchName,
			&batch.ModelName, &batch.ModelRevisionID,
			&specsJSON,
			&batch.CreatedAt,
			&batch.Status,
			&marketRegion,
			&batch.PLICompliant,
			&batch.DomesticValueAdd,
			&manufacturingStart,
			&manufacturingEnd,
			&batch.CarbonFootprintResult,
			&productType,
			&batch.SchemaVersion,
			&batch.ComplianceScore,
			&batch.ComplianceGaps,
			&batch.CEMarking,
			&batch.CarbonPerformanceClass,
			&batch.RemovableAndReplaceable,
			&batch.NotifiedBodyNumber,
			&batch.DeclarationOfConformityPath,
			&batch.GTIN,
			&batch.TotalPassports,
		); err != nil {
			return nil, 0, fmt.Errorf("failed to scan batch: %w", err)
		}

		if len(specsJSON) > 0 {
			if err := json.Unmarshal(specsJSON, &batch.Specs); err != nil {
				return nil, 0, fmt.Errorf("failed to unmarshal specs: %w", err)
			}
		}

		batch.MarketRegion = models.MarketRegion(marketRegion)
		batch.ProductType = models.ProductType(productType)
		batch.ManufacturingStartDate = manufacturingStart
		batch.ManufacturingEndDate = manufacturingEnd

		batches = append(batches, batch)
	}

	return batches, totalCount, nil
}

// GetBatchesChartData returns the minimal per-batch fields needed for the
// dashboard production chart and compliance score card (id, status,
// created_at, total_passports), without the cost of the full specs JSON.
func (r *Repository) GetBatchesChartData(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.BatchChartData, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	query := `
		SELECT b.id, b.created_at, COALESCE(b.status, 'DRAFT') as status,
		       COUNT(p.uuid)::int as total_passports
		FROM public.batches b
		LEFT JOIN public.passports p ON b.id = p.batch_id AND p.deleted_at IS NULL
		WHERE b.tenant_id = $1 AND b.deleted_at IS NULL
		GROUP BY b.id, b.created_at, b.status
		ORDER BY b.created_at DESC
		LIMIT $2`

	rows, err := r.db.Pool.Query(ctx, query, tenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get batches chart data: %w", err)
	}
	defer rows.Close()

	var batches []*models.BatchChartData
	for rows.Next() {
		b := &models.BatchChartData{}
		var id uuid.UUID
		if err := rows.Scan(&id, &b.CreatedAt, &b.Status, &b.TotalPassports); err != nil {
			return nil, fmt.Errorf("failed to scan batch chart data: %w", err)
		}
		b.ID = id.String()
		batches = append(batches, b)
	}

	return batches, nil
}

// ListAllBatches returns all batches across all tenants (for background jobs like alert scanning).
// Does not include passport counts — lightweight read for compliance scanning.
func (r *Repository) ListAllBatches(ctx context.Context, productType models.ProductType, limit, offset int) ([]*models.Batch, error) {
	if limit <= 0 {
		limit = 500
	}
	if limit > 2000 {
		limit = 2000
	}

	query := `SELECT b.id, b.tenant_id, b.batch_name, b.model_name, b.model_revision_id, b.specs, b.created_at,
			  COALESCE(b.status, 'DRAFT') as status,
			  COALESCE(b.market_region::text, 'GLOBAL') as market_region,
			  COALESCE(b.pli_compliant, false),
			  COALESCE(b.domestic_value_add, 0),
			  b.manufacturing_start_date,
			  b.manufacturing_end_date,
			  b.carbon_footprint_result,
			  COALESCE(b.product_type, 'BATTERY') as product_type,
			  COALESCE(b.schema_version, 1) as schema_version,
			  COALESCE(b.compliance_score, 0) as compliance_score,
			  b.compliance_gaps,
			  COALESCE(b.ce_marking, false),
			  COALESCE(b.carbon_performance_class, '') as carbon_performance_class,
			  COALESCE(b.removable_and_replaceable, false),
			  COALESCE(b.notified_body_number, '') as notified_body_number,
			  COALESCE(b.declaration_of_conformity_path, '') as declaration_of_conformity_path,
			  COALESCE(b.gtin, '') as gtin
			  FROM public.batches b
			  WHERE b.deleted_at IS NULL AND ($3 = '' OR b.product_type = $3)
			  ORDER BY b.created_at DESC
			  LIMIT $1 OFFSET $2`

	rows, err := r.db.Pool.Query(ctx, query, limit, offset, productType)
	if err != nil {
		return nil, fmt.Errorf("failed to list all batches: %w", err)
	}
	defer rows.Close()

	var batches []*models.Batch
	for rows.Next() {
		batch := &models.Batch{}
		var specsJSON []byte
		var marketRegion string
		var manufacturingStart, manufacturingEnd *time.Time
		var productType string

		if err := rows.Scan(
			&batch.ID,
			&batch.TenantID,
			&batch.BatchName,
			&batch.ModelName, &batch.ModelRevisionID,
			&specsJSON,
			&batch.CreatedAt,
			&batch.Status,
			&marketRegion,
			&batch.PLICompliant,
			&batch.DomesticValueAdd,
			&manufacturingStart,
			&manufacturingEnd,
			&batch.CarbonFootprintResult,
			&productType,
			&batch.SchemaVersion,
			&batch.ComplianceScore,
			&batch.ComplianceGaps,
			&batch.CEMarking,
			&batch.CarbonPerformanceClass,
			&batch.RemovableAndReplaceable,
			&batch.NotifiedBodyNumber,
			&batch.DeclarationOfConformityPath,
			&batch.GTIN,
		); err != nil {
			return nil, fmt.Errorf("failed to scan batch: %w", err)
		}

		if len(specsJSON) > 0 {
			if err := json.Unmarshal(specsJSON, &batch.Specs); err != nil {
				return nil, fmt.Errorf("failed to unmarshal specs: %w", err)
			}
		}

		batch.MarketRegion = models.MarketRegion(marketRegion)
		batch.ProductType = models.ProductType(productType)
		batch.ManufacturingStartDate = manufacturingStart
		batch.ManufacturingEndDate = manufacturingEnd

		batches = append(batches, batch)
	}

	return batches, nil
}

func (r *Repository) DeleteBatch(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE public.batches SET deleted_at = $1 WHERE id = $2`
	_, err := r.db.Pool.Exec(ctx, query, time.Now(), id)
	if err != nil {
		return fmt.Errorf("failed to delete batch: %w", err)
	}
	return nil
}

var ErrBatchNotEmptyDraft = errors.New("batch is not an empty draft")
var ErrBatchHasLotAssignments = errors.New("batch has component lot assignments")
var ErrBatchHasReleaseEvidence = errors.New("batch has release evidence")

// DeleteEmptyDraftBatch removes an owned draft with no passport, quota, lot assignment or release evidence history.
func (r *Repository) DeleteEmptyDraftBatch(ctx context.Context, batchID, tenantID uuid.UUID) (string, error) {
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	name, err := deleteEmptyDraftBatchTx(ctx, tx, batchID, tenantID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return name, nil
}

func deleteEmptyDraftBatchTx(ctx context.Context, tx pgx.Tx, batchID, tenantID uuid.UUID) (string, error) {
	if err := lockBatchForWrite(ctx, tx, batchID, tenantID); err != nil {
		return "", err
	}

	// Check for dependent records in a new statement after waiting for the locks.
	// READ COMMITTED sees inserts committed by a preceding lock holder.
	var name string
	err := tx.QueryRow(ctx, `
		DELETE FROM public.batches AS b
		WHERE b.id = $1 AND b.tenant_id = $2 AND b.status = $3 AND b.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM public.passports AS p WHERE p.batch_id = b.id)
		  AND NOT EXISTS (SELECT 1 FROM public.transactions AS t WHERE t.batch_id = b.id)
		RETURNING b.batch_name`, batchID, tenantID, models.BatchStatusDraft).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrBatchNotEmptyDraft
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		switch pgErr.ConstraintName {
		case "lot_assignments_batch_fk":
			return "", ErrBatchHasLotAssignments
		case "release_evidence_batch_fk":
			return "", ErrBatchHasReleaseEvidence
		}
	}
	return name, err
}

func lockBatchForWrite(ctx context.Context, tx pgx.Tx, batchID, tenantID uuid.UUID) error {
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.tenants WHERE id=$1 FOR UPDATE`, tenantID).Scan(&id); err != nil {
		return err
	}
	return tx.QueryRow(ctx, `SELECT id FROM public.batches WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL FOR UPDATE`, batchID, tenantID).Scan(&id)
}

// UpdateBatchMetadata updates the domestic_value_add of a batch.
// Battery-specific fields (cell_source, bill_of_entry, country_of_origin) are
// now stored in specs JSONB and updated via PatchBatchDraft.
func (r *Repository) UpdateBatchMetadata(ctx context.Context, id uuid.UUID, domesticValue *float64) error {
	query := `UPDATE public.batches SET
		domestic_value_add = COALESCE($2, domestic_value_add)
		WHERE id = $1`

	_, err := r.db.Pool.Exec(ctx, query, id, domesticValue)
	if err != nil {
		return fmt.Errorf("failed to update batch metadata: %w", err)
	}
	return nil
}

// PatchBatchDraft applies a partial update to a DRAFT batch (batch + specs JSONB).
// Returns an error if the batch is not found, not owned by tenantID, or not in DRAFT status.
func (r *Repository) PatchBatchDraft(ctx context.Context, id uuid.UUID, tenantID uuid.UUID, req models.PatchBatchRequest) error {
	// Merge specs patch into existing JSONB using PostgreSQL || operator (top-level merge).
	var specsFragment interface{}
	if len(req.Specs) > 0 {
		raw, err := json.Marshal(req.Specs)
		if err != nil {
			return fmt.Errorf("failed to marshal specs patch: %w", err)
		}
		specsFragment = string(raw)
	}

	// Extract GTIN from specs patch to keep top-level column in sync
	var gtinPatch interface{}
	if req.Specs != nil {
		if gtinVal, ok := req.Specs["gtin"]; ok {
			if gtinStr, ok := gtinVal.(string); ok && gtinStr != "" {
				gtinPatch = gtinStr
			}
		}
	}

	query := `UPDATE public.batches SET
		model_name              = COALESCE($3,  model_name),
		manufacturing_start_date= COALESCE($4,  manufacturing_start_date),
		manufacturing_end_date  = COALESCE($5,  manufacturing_end_date),
		domestic_value_add      = COALESCE($6,  domestic_value_add),
		ce_marking              = COALESCE($7,  ce_marking),
		carbon_performance_class= COALESCE($8,  carbon_performance_class),
		removable_and_replaceable = COALESCE($9,  removable_and_replaceable),
		notified_body_number    = COALESCE($10, notified_body_number),
		declaration_of_conformity_path = COALESCE($11, declaration_of_conformity_path),
		specs = CASE WHEN $12::text IS NULL THEN specs ELSE specs || $12::jsonb END,
		gtin = COALESCE($13, gtin)
	WHERE id = $1 AND tenant_id = $2 AND COALESCE(status, 'DRAFT') = 'DRAFT'`

	result, err := r.db.Pool.Exec(ctx, query,
		id, tenantID,
		req.ModelName,
		req.ManufacturingStartDate,
		req.ManufacturingEndDate,
		req.DomesticValueAdd,
		req.CEMarking,
		req.CarbonPerformanceClass,
		req.RemovableAndReplaceable,
		req.NotifiedBodyNumber,
		req.DeclarationOfConformityPath,
		specsFragment,
		gtinPatch,
	)
	if err != nil {
		return fmt.Errorf("failed to patch batch: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("batch not found or not a DRAFT")
	}
	return nil
}

// DeclareBatchCertification records an operator assertion on a private draft.
func (r *Repository) DeclareBatchCertification(ctx context.Context, tenantID, id, actor uuid.UUID, certification string) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE public.batches SET specs =
		COALESCE(specs, '{}'::jsonb) || jsonb_build_object(
			'certification_declarations', COALESCE(specs->'certification_declarations', '{}'::jsonb)
				|| jsonb_build_object($3::text, jsonb_build_object('by', $4::uuid, 'at', statement_timestamp())),
			'certifications', CASE WHEN COALESCE(specs->'certifications','[]'::jsonb) ? $3::text
				THEN specs->'certifications' ELSE COALESCE(specs->'certifications','[]'::jsonb) || jsonb_build_array($3::text) END
		) WHERE tenant_id=$1 AND id=$2 AND status='DRAFT' AND deleted_at IS NULL`, tenantID, id, certification, actor)
	if err == nil && tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	return err
}

// SetBatchStatus updates batch status (for activation)
func (r *Repository) SetBatchStatus(ctx context.Context, batchID uuid.UUID, status string) error {
	query := `UPDATE public.batches SET status = $2 WHERE id = $1`
	_, err := r.db.Pool.Exec(ctx, query, batchID, status)
	if err != nil {
		return fmt.Errorf("failed to set batch status: %w", err)
	}
	return nil
}

// GetBatchMarketRegion retrieves the market region for a batch (no tenant filter)
func (r *Repository) GetBatchMarketRegion(ctx context.Context, batchID uuid.UUID) (models.MarketRegion, error) {
	var region string
	query := `SELECT COALESCE(market_region::text, 'GLOBAL') FROM public.batches WHERE id = $1`
	if err := r.db.Pool.QueryRow(ctx, query, batchID).Scan(&region); err != nil {
		return "", fmt.Errorf("failed to get batch market region: %w", err)
	}
	return models.MarketRegion(region), nil
}

// GetBatchTenantID returns the tenant_id for a batch. Used for ownership verification.
func (r *Repository) GetBatchTenantID(ctx context.Context, batchID uuid.UUID) (uuid.UUID, error) {
	var tenantID uuid.UUID
	query := `SELECT tenant_id FROM public.batches WHERE id = $1 AND deleted_at IS NULL`
	if err := r.db.Pool.QueryRow(ctx, query, batchID).Scan(&tenantID); err != nil {
		return uuid.Nil, fmt.Errorf("failed to get batch tenant: %w", err)
	}
	return tenantID, nil
}

// UpdateBatchComplianceResult saves the compliance engine score and gap list for a batch.
// Called after ActivateBatch runs the compliance validators.
// gapsJSON must be valid JSON (e.g. `[]` or `[{"field":"...","regulation":"..."}]`).
func (r *Repository) UpdateBatchComplianceResult(ctx context.Context, batchID uuid.UUID, score float64, gapsJSON []byte) error {
	if len(gapsJSON) == 0 {
		gapsJSON = []byte("[]")
	}
	query := `UPDATE public.batches
	          SET compliance_score = $2, compliance_gaps = $3::jsonb
	          WHERE id = $1`
	tag, err := r.db.Pool.Exec(ctx, query, batchID, score, string(gapsJSON))
	if err != nil {
		return fmt.Errorf("failed to update compliance result: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("batch not found")
	}
	return nil
}

// SaveCarbonFootprintResult stores the carbon calculator result on a batch and
// updates the top-level carbon_performance_class from the computed class.
func (r *Repository) SaveCarbonFootprintResult(ctx context.Context, batchID, tenantID uuid.UUID, resultJSON []byte, carbonClass string) error {
	query := `UPDATE public.batches SET carbon_footprint_result = $3::jsonb, carbon_performance_class = COALESCE($4, carbon_performance_class) WHERE id = $1 AND tenant_id = $2`
	tag, err := r.db.Pool.Exec(ctx, query, batchID, tenantID, string(resultJSON), nullableString(carbonClass))
	if err != nil {
		return fmt.Errorf("failed to save carbon footprint result: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("batch not found")
	}
	return nil
}
