package repository

import (
	"context"
	"time"

	"github.com/anvayalabs/battery-api/internal/models"

	"github.com/google/uuid"
)

// RepositoryInterface defines the methods that the Repository must implement.
// This interface is used for mocking the repository in tests.
type RepositoryInterface interface {
	// apikey.go
	CreateAPIKey(ctx context.Context, key *models.APIKey) error
	ListAPIKeys(ctx context.Context, tenantID uuid.UUID) ([]*models.APIKey, error)
	GetAPIKeyByID(ctx context.Context, id uuid.UUID) (*models.APIKey, error)
	GetAPIKeyByPrefix(ctx context.Context, prefix string) (*models.APIKey, error)
	GetAllActiveAPIKeys(ctx context.Context) ([]*models.APIKey, error)
	UpdateAPIKeyLastUsed(ctx context.Context, keyID uuid.UUID) error
	UpdateAPIKey(ctx context.Context, id uuid.UUID, name *string, isActive *bool) error
	DeleteAPIKey(ctx context.Context, id uuid.UUID) error
	GetOrCreateUsageWindow(ctx context.Context, keyID uuid.UUID, endpoint string) (*models.APIKeyUsage, error)
	IncrementUsage(ctx context.Context, keyID uuid.UUID, endpoint string) (int, error)
	CleanupOldUsage(ctx context.Context) error

	// battery_models.go
	CreateBatteryModel(ctx context.Context, tenantID uuid.UUID, code, name string) (models.BatteryModel, error)
	ListBatteryModels(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]models.BatteryModel, int, error)
	GetBatteryModelRevision(ctx context.Context, tenantID, revisionID uuid.UUID) (models.BatteryModelRevision, models.BatteryModelRevisionLink, error)
	ListBatteryModelRevisionBatches(ctx context.Context, tenantID, revisionID uuid.UUID, limit, offset int) ([]models.BatteryModelRevisionBatch, error)
	GetBatteryModel(ctx context.Context, tenantID, modelID uuid.UUID, limit, offset int) (models.BatteryModel, []models.BatteryModelRevision, int, error)
	CreateBatteryModelDraft(ctx context.Context, tenantID, modelID uuid.UUID) (models.BatteryModelRevision, error)
	UpdateBatteryModelDraft(ctx context.Context, tenantID, modelID, revisionID uuid.UUID, version int, specs models.ModelRevisionSpecs) (models.BatteryModelRevision, error)
	ReleaseBatteryModelDraft(ctx context.Context, tenantID, modelID, revisionID, actorID uuid.UUID, version int) (models.BatteryModelRevision, error)
	// release_evidence.go
	CheckReleaseEvidenceBatch(ctx context.Context, tenantID, batchID uuid.UUID) error
	AppendReleaseEvidence(ctx context.Context, tenantID uuid.UUID, evidence models.ReleaseEvidenceRevision, expected int) error
	AppendReleaseEvidenceRevalidation(ctx context.Context, tenantID, batchID, revisionID uuid.UUID, review models.ReleaseEvidenceRevalidation) (models.ReleaseEvidenceRevalidation, error)
	ListReleaseEvidence(ctx context.Context, tenantID, subjectID uuid.UUID, byPack bool, limit, offset int) ([]models.ReleaseEvidenceRevision, error)
	GetReleaseEvidenceDownload(ctx context.Context, tenantID, revisionID uuid.UUID) (models.ReleaseEvidenceRevision, error)
	// traceability.go
	FindTracePacks(ctx context.Context, tenantID uuid.UUID, serial string, limit, offset int) ([]models.TracePack, error)
	GetTracePack(ctx context.Context, tenantID, packID uuid.UUID, limit, offset int) (models.TracePack, []models.TracePackLot, error)
	FindTraceLots(ctx context.Context, tenantID uuid.UUID, lotCode string, limit, offset int) ([]models.TraceLot, error)
	GetTraceLot(ctx context.Context, tenantID, lotID uuid.UUID, limit, offset int) (models.TraceLot, []models.TraceLotImpact, error)
	// component_lots.go
	ProcessComponentLotImport(ctx context.Context, tenantID, actorID uuid.UUID, input models.ComponentLotImportInput) (models.ComponentLotImportResult, error)
	// batch.go
	ListBatchWizardDrafts(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]BatchWizardDraft, error)
	GetBatchWizardDraft(ctx context.Context, tenantID, id uuid.UUID) (BatchWizardDraft, error)
	SaveBatchWizardDraft(ctx context.Context, tenantID uuid.UUID, draft BatchWizardDraft) (BatchWizardDraft, error)
	CreateBatch(ctx context.Context, req CreateBatchRequest) (*models.Batch, error)
	GetBatch(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) (*models.Batch, error)
	ActivateBatchAtomic(ctx context.Context, batchID, tenantID uuid.UUID, prepare PrepareIssuance) (int, error)
	InsertPassportsAtomic(ctx context.Context, batchID, tenantID uuid.UUID, expectedStatus string, passports []*models.Passport, events []*models.PassportEvent, prepare PrepareIssuance) (int, error)
	ListBatches(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, limit, offset int) ([]*models.Batch, int, error)
	// marketRegions empty = no market filter; otherwise COALESCE(market_region,'GLOBAL') = ANY(marketRegions) (P-07).
	ListBatchesFiltered(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, limit, offset int, status, search string, marketRegions []string) ([]*models.Batch, int, error)
	ListAllBatches(ctx context.Context, productType models.ProductType, limit, offset int) ([]*models.Batch, error)
	GetBatchesChartData(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.BatchChartData, error)
	DeleteBatch(ctx context.Context, id uuid.UUID) error
	DeleteEmptyDraftBatch(ctx context.Context, batchID, tenantID uuid.UUID) (string, error)
	UpdateBatchMetadata(ctx context.Context, id uuid.UUID, domesticValue *float64) error
	DeclareBatchCertification(ctx context.Context, tenantID, id, actor uuid.UUID, certification string) error
	PatchBatchDraft(ctx context.Context, id uuid.UUID, tenantID uuid.UUID, req models.PatchBatchRequest) error
	SetBatchStatus(ctx context.Context, batchID uuid.UUID, status string) error
	GetBatchMarketRegion(ctx context.Context, batchID uuid.UUID) (models.MarketRegion, error)
	GetBatchTenantID(ctx context.Context, batchID uuid.UUID) (uuid.UUID, error)
	SaveCarbonFootprintResult(ctx context.Context, batchID, tenantID uuid.UUID, resultJSON []byte, carbonClass string) error
	UpdateBatchComplianceResult(ctx context.Context, batchID uuid.UUID, score float64, gapsJSON []byte) error

	// schema_repository.go
	GetActiveSchema(ctx context.Context, productType models.ProductType) (*models.ProductSchema, error)
	GetSchemaByVersion(ctx context.Context, productType models.ProductType, version int) (*models.ProductSchema, error)
	UpsertProductSchema(ctx context.Context, s *models.ProductSchema) error
	ListProductSchemas(ctx context.Context) ([]*models.ProductSchema, error)

	// compliance_rules.go
	GetActiveComplianceRules(ctx context.Context, productType, marketRegion string) ([]*models.ComplianceRule, error)
	GetComplianceDeadlines(ctx context.Context, productType, marketRegion string) ([]*models.ComplianceDeadline, error)

	// carbon_factors.go
	GetAllFactors(ctx context.Context) ([]models.CarbonFactor, error)
	GetFactorByCategoryAndSubcategory(ctx context.Context, category, subcategory string) (*models.CarbonFactor, error)
	GetFactorsByCategory(ctx context.Context, category string) ([]models.CarbonFactor, error)

	// outbound_webhook.go
	CreateOutboundWebhook(ctx context.Context, wh *models.OutboundWebhook) error
	ListOutboundWebhooks(ctx context.Context, tenantID uuid.UUID) ([]*models.OutboundWebhook, error)
	GetOutboundWebhookByID(ctx context.Context, id, tenantID uuid.UUID) (*models.OutboundWebhook, error)
	GetOutboundWebhookByIDAny(ctx context.Context, id uuid.UUID) (*models.OutboundWebhook, error)
	GetWebhooksByEvent(ctx context.Context, tenantID uuid.UUID, eventType string) ([]*models.OutboundWebhook, error)
	IncrementWebhookFailure(ctx context.Context, id uuid.UUID) error
	UpdateWebhookLastTriggered(ctx context.Context, id uuid.UUID, at time.Time) error
	DeleteOutboundWebhook(ctx context.Context, id, tenantID uuid.UUID) error
	CreateWebhookDelivery(ctx context.Context, d *models.WebhookDelivery) error
	UpdateWebhookDeliveryResult(ctx context.Context, id uuid.UUID, responseStatus *int, responseBody string, deliveredAt *time.Time, retryCount int, errorMessage string) error
	GetWebhookDeliveriesByWebhook(ctx context.Context, webhookID uuid.UUID, limit int) ([]*models.WebhookDelivery, error)
	GetWebhookDeliveryByID(ctx context.Context, id uuid.UUID) (*models.WebhookDelivery, error)
	GetFailedDeliveriesForRetry(ctx context.Context, maxRetries, limit int) ([]*models.WebhookDelivery, error)

	// signup_requests.go
	CreateSignupRequest(ctx context.Context, req *models.SignupRequest) error
	GetSignupRequestByEmail(ctx context.Context, email string) (*models.SignupRequest, error)
	ListSignupRequests(ctx context.Context, status string, limit, offset int) ([]*models.SignupRequest, int, error)
	UpdateSignupRequestStatus(ctx context.Context, id uuid.UUID, status, reason string, reviewedBy uuid.UUID) error

	// eu_buyer_leads.go
	CreateEUBuyerLead(ctx context.Context, lead *models.EUBuyerLead) error

	// bulk.go
	BulkUpdatePassportStatus(ctx context.Context, passportIDs []uuid.UUID, newStatus string) (int64, error)
	BulkDeletePassports(ctx context.Context, passportIDs []uuid.UUID) (int64, error)
	DeleteBatchWithPassports(ctx context.Context, batchID uuid.UUID) (int64, error)
	GetPassportsByIDs(ctx context.Context, passportIDs []uuid.UUID) ([]*struct {
		UUID    uuid.UUID
		BatchID uuid.UUID
	}, error)

	// magic_link.go
	CreateMagicLinkToken(ctx context.Context, req CreateMagicLinkTokenRequest) error
	GetMagicLinkTokenByHash(ctx context.Context, tokenHash string) (*MagicLinkTokenRecord, error)
	MarkMagicTokenUsed(ctx context.Context, tokenHash string) error
	IsMagicTokenUsed(ctx context.Context, tokenHash string) (bool, error)
	UpdatePassportOwner(ctx context.Context, passportID uuid.UUID, email string) error
	UpdatePassportRecycledAt(ctx context.Context, passportID uuid.UUID) error
	CleanupExpiredMagicTokens(ctx context.Context) (int, error)
	// Phase 7: OTP methods
	SetRequiresOTP(ctx context.Context, tokenHash string, required bool) error
	SavePendingEvidence(ctx context.Context, tokenHash string, evidence models.Evidence) error
	CreateMagicLinkOTP(ctx context.Context, tokenHash, otpHash string) error
	GetMagicLinkOTP(ctx context.Context, tokenHash string) (*OTPRecord, error)
	IncrementOTPAttempt(ctx context.Context, otpID uuid.UUID) error
	MarkOTPUsed(ctx context.Context, otpID uuid.UUID) error
	RecordOTPResend(ctx context.Context, otpID uuid.UUID) error
	ReplaceOTP(ctx context.Context, tokenHash, newOTPHash string) error
	CleanupExpiredOTPs(ctx context.Context) error

	// passport.go
	CreatePassport(ctx context.Context, passport *models.Passport) error
	CreatePassportsBatch(ctx context.Context, passports []*models.Passport) (int, error)
	CreatePassportsWithEvents(ctx context.Context, passports []*models.Passport, events []*models.PassportEvent) (int, error)
	GetPassport(ctx context.Context, id uuid.UUID) (*models.Passport, error)
	GetIssuedPassport(ctx context.Context, id uuid.UUID) (*models.Passport, error)
	GetPassportWithSpecs(ctx context.Context, id uuid.UUID) (*models.PassportWithSpecs, error)
	GetPassportsByBatch(ctx context.Context, batchID uuid.UUID, limit, offset int) ([]*models.Passport, error)
	CountPassportsByBatch(ctx context.Context, batchID uuid.UUID) (int, error)
	ListPassportsByTenant(ctx context.Context, tenantID uuid.UUID, status, search, batchID string, productType models.ProductType, limit, offset int) ([]*PassportListItem, int, error)
	GetPassportStatusCounts(ctx context.Context, tenantID uuid.UUID, batchID string) (map[string]int, error)
	FindDuplicateSerials(ctx context.Context, serials []string) ([]DuplicateInfo, error)
	GetPassportByUUID(ctx context.Context, id uuid.UUID) (*models.Passport, error)
	GetPassportBySerialForTenant(ctx context.Context, tenantID uuid.UUID, serial string) (*models.Passport, error)
	UpdatePassportStatus(ctx context.Context, id uuid.UUID, status string) error
	ApplyLifecycleTransition(ctx context.Context, params models.TransitionPersistence) error
	UndoLifecycleTransition(ctx context.Context, passportID uuid.UUID, fromStatus, toStatus string, event *models.PassportEvent) error
	UpdatePassportLifecycle(ctx context.Context, passport *models.Passport) error
	CreatePassportEvent(ctx context.Context, event *models.PassportEvent) error
	GetPassportEvents(ctx context.Context, passportID uuid.UUID) ([]*models.PassportEvent, error)
	GetLatestEventHash(ctx context.Context, passportID uuid.UUID) (string, error)
	GetEventsByBatch(ctx context.Context, batchID uuid.UUID) ([]*models.AuditEventRow, error)
	CreatePassportEventBatch(ctx context.Context, events []*models.PassportEvent) error
	UpdatePassportOwnerID(ctx context.Context, passportID uuid.UUID, newOwnerID uuid.UUID) error
	CountPassportsMissingShippedEvent(ctx context.Context, batchID uuid.UUID) (int, error)
	AppendOwnershipHistory(ctx context.Context, passportID uuid.UUID, entryJSON []byte) error
	AppendRepairEvent(ctx context.Context, passportID uuid.UUID, entryJSON []byte) error
	AppendReplacementEvent(ctx context.Context, passportID uuid.UUID, entryJSON []byte) error
	UpdateStateOfHealth(ctx context.Context, passportID uuid.UUID, soh float64, ts time.Time) error
	AppendSoHHistory(ctx context.Context, entry models.SoHHistoryEntry) error
	GetSoHHistory(ctx context.Context, passportID uuid.UUID) ([]models.SoHHistoryEntry, error)
	SetRecyclingInfo(ctx context.Context, passportID uuid.UUID, status, recyclerEprID string, date time.Time) error

	// reward.go
	CreateRewardEntry(ctx context.Context, entry *models.RewardLedger) error
	GetRewardBalance(ctx context.Context, tenantID uuid.UUID, email string) (*models.RewardBalance, error)
	GetRewardLeaderboard(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.RewardBalance, error)
	GetRewardHistory(ctx context.Context, tenantID uuid.UUID, email string, limit int) ([]*models.RewardLedger, error)

	// scan.go
	CreateScanEvent(ctx context.Context, event *models.ScanEvent) error
	GetLastScanTime(ctx context.Context, passportID uuid.UUID) (*time.Time, error)
	GetScanFeed(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.ScanFeedItem, error)
	GetScanFeedSince(ctx context.Context, tenantID uuid.UUID, since time.Time, limit int) ([]*models.ScanFeedItem, error)
	GetDashboardStats(ctx context.Context, tenantID uuid.UUID, productType models.ProductType) (*models.DashboardStats, error)
	GetRecentBatches(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.BatchSummary, error)

	// analytics.go
	ListBatchCertificateReviews(ctx context.Context, tenantID, batchID uuid.UUID) ([]models.CertificateReview, error)
	CreateCertificateReviewAlerts(ctx context.Context, asOf time.Time, windowDays int) ([]*models.TenantAlert, error)
	GetAnalyticsOverview(ctx context.Context, tenantID uuid.UUID, productType models.ProductType) (*models.AnalyticsOverview, error)
	GetGapsByRegulation(ctx context.Context, tenantID uuid.UUID) ([]models.RegulationGapCount, error)
	GetActionFeed(ctx context.Context, tenantID uuid.UUID) ([]models.ActionFeedItem, error)
	GetDGFTValue(ctx context.Context, tenantID uuid.UUID) (*models.DGFTValueSummary, error)

	// fleet.go
	GetFleetStats(ctx context.Context, tenantID uuid.UUID, productType models.ProductType) (*FleetStats, error)
	GetWorstHealthPassports(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, limit int) ([]FleetPassportHealth, error)
	GetFleetLifecycleEvents(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, since time.Time, limit int) ([]FleetLifecycleEvent, error)
	GetFleetGeoLocations(ctx context.Context, tenantID uuid.UUID, productType models.ProductType) ([]FleetGeoLocation, error)
	GetFleetThermalEvents(ctx context.Context, tenantID uuid.UUID, productType models.ProductType, since time.Time, limit int) ([]FleetThermalEvent, error)

	// team_repository.go
	CountTeamMembers(ctx context.Context, tenantID uuid.UUID) (int, error)
	CreateTeamMember(ctx context.Context, member *models.TeamMember) error
	GetTeamMembers(ctx context.Context, tenantID uuid.UUID) ([]*models.TeamMember, error)
	GetActiveMembershipRole(ctx context.Context, tenantID, userID uuid.UUID) (string, error)
	GetTeamMemberByToken(ctx context.Context, token string) (*models.TeamMember, error)
	GetTeamMemberByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*models.TeamMember, error)
	// GetUserIDByEmail returns the identity (users.id) for an email, if one exists.
	GetUserIDByEmail(ctx context.Context, email string) (uuid.UUID, error)
	// GetTenantSubscriptionStatus returns plan type, plan status, and expiry in one query.
	GetTenantSubscriptionStatus(ctx context.Context, tenantID uuid.UUID) (planType, planStatus string, expiresAt *time.Time, err error)
	UpdateTeamMemberStatus(ctx context.Context, id uuid.UUID, status string, userID *uuid.UUID) error
	UpdateTeamMemberRole(ctx context.Context, id uuid.UUID, role string) error
	DeleteTeamMember(ctx context.Context, id uuid.UUID) error
	GetTeamMemberByID(ctx context.Context, id uuid.UUID) (*models.TeamMember, error)
	GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.TeamMember, error)
	CreateTeamAuditLog(ctx context.Context, log *models.TeamAuditLog) error

	// template.go
	CreateTemplate(ctx context.Context, tenantID uuid.UUID, name string, productType models.ProductType, marketRegion models.MarketRegion, specs models.BatchSpec) (*models.Template, error)
	ListTemplates(ctx context.Context, tenantID uuid.UUID) ([]*models.Template, error)
	GetTemplate(ctx context.Context, id, tenantID uuid.UUID) (*models.Template, error)
	DeleteTemplate(ctx context.Context, id, tenantID uuid.UUID) error

	// tenant.go
	CreateTenant(ctx context.Context, companyName string) (*models.Tenant, error)
	GetTenant(ctx context.Context, id uuid.UUID) (*models.Tenant, error)
	UpdateTenantProfile(ctx context.Context, id uuid.UUID, req models.UpdateProfileRequest) (*models.Tenant, error)
	DeductQuota(ctx context.Context, tenantID uuid.UUID, count int) error
	AddQuota(ctx context.Context, tenantID uuid.UUID, amount int) error
	AddBonusSeats(ctx context.Context, tenantID uuid.UUID, count int) error
	UpdateTenantSubscription(ctx context.Context, tenantID uuid.UUID, planType string, expiresAt time.Time, planStatus string) error
	GetQuotaBalance(ctx context.Context, tenantID uuid.UUID) (int, error)
	UpdateCertificatePath(ctx context.Context, tenantID uuid.UUID, docType string, path string) error
	UpdateDocumentStatus(ctx context.Context, tenantID uuid.UUID, docType string, status string) error
	UpdateLogoURL(ctx context.Context, tenantID uuid.UUID, logoURL string) error
	GetTenantByEmail(ctx context.Context, email string) (*models.Tenant, error)
	NextSequence(ctx context.Context, prefix string) (int, error)
	NextSequenceBatch(ctx context.Context, prefix string, count int) (int, error)
	GetOrCreateManufacturerCode(ctx context.Context, tenantID uuid.UUID, companyName string) (string, error)

	// transaction.go
	CreateTransaction(ctx context.Context, tx *models.Transaction) error
	ApplyPaymentGrant(ctx context.Context, grant PaymentGrant) (PaymentGrantResult, error)
	ListTransactions(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.Transaction, error)
	TransactionExistsForPayment(ctx context.Context, paymentID string) (bool, error)
	GetTransactionByPaymentID(ctx context.Context, tenantID uuid.UUID, paymentID string) (*models.Transaction, error)

	// trusted_domain.go
	CreateTrustedDomain(ctx context.Context, domain *models.TrustedDomain) error
	GetTrustedDomainByDomain(ctx context.Context, tenantID uuid.UUID, domain string) (*models.TrustedDomain, error)
	GetTrustedDomainsByTenant(ctx context.Context, tenantID uuid.UUID) ([]*models.TrustedDomain, error)
	DeleteTrustedDomain(ctx context.Context, tenantID, domainID uuid.UUID) error
	UpdateTrustedDomainActive(ctx context.Context, tenantID, domainID uuid.UUID, isActive bool) error
	LookupTrustedDomainByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*models.TrustedDomain, error)

	// trusted_partners.go
	CheckTrustedPartner(ctx context.Context, email string) (*TrustedPartner, error)
	ValidatePartnerCode(ctx context.Context, code string) (*PartnerCode, error)
	IncrementPartnerCodeUsage(ctx context.Context, codeID uuid.UUID, email string, passportID *uuid.UUID) error
	VerifyPartnerAccess(ctx context.Context, email, partnerCode string) (*VerificationResult, error)
	CreateTrustedPartner(ctx context.Context, partner *TrustedPartner) error
	ListTrustedPartners(ctx context.Context, tenantID uuid.UUID) ([]*TrustedPartner, error)
	DeleteTrustedPartner(ctx context.Context, id uuid.UUID) error
	CreatePartnerCode(ctx context.Context, code *PartnerCode) error
	ListPartnerCodes(ctx context.Context, tenantID uuid.UUID) ([]*PartnerCode, error)
	DeactivatePartnerCode(ctx context.Context, id uuid.UUID) error

	// device_tokens.go
	CreateDeviceToken(ctx context.Context, token *DeviceToken) error
	GetDeviceTokenByHash(ctx context.Context, hash string) (*DeviceToken, error)
	ListDeviceTokens(ctx context.Context, tenantID uuid.UUID) ([]*DeviceToken, error)
	RevokeDeviceToken(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) error
	UpdateDeviceTokenLastUsed(ctx context.Context, tokenID uuid.UUID) error

	// telemetry.go
	InsertTelemetry(ctx context.Context, reading *TelemetryReading) error
	UpdatePassportDynamicFields(ctx context.Context, passportID uuid.UUID, soh *float64, cycleCount *int, temp *float64, voltage *float64, thermalIncrement int, recordedAt time.Time) error
	GetTelemetryHistory(ctx context.Context, passportID uuid.UUID, limit, offset int, from, to *time.Time) ([]*TelemetryReading, int, error)

	// data_access.go
	CreateDataAccessToken(ctx context.Context, req CreateDataAccessTokenRequest) (*DataAccessToken, error)
	GetDataAccessTokenByHash(ctx context.Context, tokenHash string) (*DataAccessToken, error)
	ListDataAccessTokens(ctx context.Context, tenantID uuid.UUID) ([]*DataAccessToken, error)
	RevokeDataAccessToken(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) error
	UpdateDataAccessTokenLastUsed(ctx context.Context, tokenID uuid.UUID) error

	// epr_certificate_repository.go
	CreateEPRCertificate(ctx context.Context, cert *models.EPRCertificate) error
	ListEPRCertificates(ctx context.Context, tenantID uuid.UUID, financialYear string) ([]*models.EPRCertificate, error)
	GetEPRCertificateSummary(ctx context.Context, tenantID uuid.UUID, financialYear string) (float64, int, error)
	RetireEPRCertificate(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) error
	DeleteEPRCertificate(ctx context.Context, id uuid.UUID, tenantID uuid.UUID) error

	// passport_documents.go
	InsertPassportDocument(ctx context.Context, doc *PassportDocument) error
	GetPassportDocument(ctx context.Context, id, tenantID uuid.UUID) (*PassportDocument, error)
	LinkDocumentToEvent(ctx context.Context, docID, eventID uuid.UUID) error
	ListPassportDocuments(ctx context.Context, passportID, tenantID uuid.UUID) ([]*PassportDocument, error)

	// passport.go — geolocation
	AppendGeolocationHistory(ctx context.Context, passportID uuid.UUID, entryJSON []byte) error

	// passport.go — batch bulk action
	GetPassportIDsByBatch(ctx context.Context, batchID, tenantID uuid.UUID) ([]uuid.UUID, error)

	// certificate_anchor.go
	CreateCertificateAnchor(ctx context.Context, anchor *models.CertificateAnchor) error
	GetCertificateAnchorsByBatch(ctx context.Context, batchID uuid.UUID) ([]*models.CertificateAnchor, error)
	GetCertificateAnchorsByTenant(ctx context.Context, tenantID uuid.UUID, certType, status string, limit, offset int) ([]*CertificateAnchorWithBatch, error)
	GetAnchorsNeedingUpgrade(ctx context.Context) ([]*models.CertificateAnchor, error)
	UpdateCertificateAnchorStatus(ctx context.Context, id string, status string, otsProof, bitcoinTxID *string, anchoredAt *time.Time) error

	// alerts.go
	CreateAlert(ctx context.Context, alert *models.TenantAlert) error
	GetAlertsByTenant(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]*models.TenantAlert, error)
	GetUnreadAlerts(ctx context.Context, tenantID uuid.UUID, limit int) ([]*models.TenantAlert, error)
	GetUnreadAlertCount(ctx context.Context, tenantID uuid.UUID) (int, error)
	MarkAlertRead(ctx context.Context, alertID, tenantID uuid.UUID) error
	MarkAlertEmailed(ctx context.Context, alertID uuid.UUID) error
	HasRecentAlert(ctx context.Context, tenantID uuid.UUID, alertType string, resourceID *string, within time.Duration) (bool, error)

	// mass_balance.go
	CreateMassBalanceLedger(ctx context.Context, ledger *models.MassBalanceLedger) error
	GetMassBalanceLedgersByTenant(ctx context.Context, tenantID uuid.UUID, materialType string) ([]*models.MassBalanceLedger, error)
	GetMassBalanceLedgerByID(ctx context.Context, id uuid.UUID) (*models.MassBalanceLedger, error)
	UpdateMassBalanceLedger(ctx context.Context, id uuid.UUID, incomingDelta, allocatedDelta float64) error
	CreateMassBalanceAllocation(ctx context.Context, allocation *models.MassBalanceAllocation) error
	GetMassBalanceAllocationsByBatch(ctx context.Context, batchID uuid.UUID) ([]*models.MassBalanceAllocation, error)

	// vc_repository.go
	CreatePassportVC(ctx context.Context, vc *models.PassportVC) error
	GetPassportVCByPassportID(ctx context.Context, passportID uuid.UUID) (*models.PassportVC, error)

	// tally_import.go
	CreateTallyImportLog(ctx context.Context, log *TallyImportLog) error
	GetTallyImportLogsByTenant(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]*TallyImportLog, int, error)

	// tally_sync.go
	UpsertTallySyncConfig(ctx context.Context, cfg *TallySyncConfig) error
	GetTallySyncConfig(ctx context.Context, tenantID uuid.UUID) (*TallySyncConfig, error)
	ListEnabledTallySyncConfigs(ctx context.Context) ([]*TallySyncConfig, error)
	UpdateTallySyncLastSync(ctx context.Context, tenantID uuid.UUID, t time.Time) error
	CreateTallySyncStaging(ctx context.Context, item *TallySyncStaging) error
	GetTallySyncStagingByTenant(ctx context.Context, tenantID uuid.UUID, status string, limit, offset int) ([]*TallySyncStaging, int, error)
	GetTallySyncStagingByID(ctx context.Context, id, tenantID uuid.UUID) (*TallySyncStaging, error)
	ApplyTallySyncStaging(ctx context.Context, id, tenantID, batchID uuid.UUID) error
	DiscardTallySyncStaging(ctx context.Context, id, tenantID uuid.UUID) error
	CreateTallySyncRun(ctx context.Context, run *TallySyncRun) error
	UpdateTallySyncRun(ctx context.Context, id uuid.UUID, status, errorMsg string, fetched, staged int) error

	// component.go
	CreateComponent(ctx context.Context, c *Component) error
	GetComponent(ctx context.Context, id, tenantID uuid.UUID) (*Component, error)
	UpdateComponent(ctx context.Context, c *Component) error
	DeleteComponent(ctx context.Context, id, tenantID uuid.UUID) error
	ListComponentsByBatch(ctx context.Context, batchID, tenantID uuid.UUID) ([]*Component, error)
	GetComponentTreeByBatch(ctx context.Context, batchID, tenantID uuid.UUID) ([]*ComponentTreeNode, error)

	// DGFT Claims
	ListDGFTSchemeConfigs(ctx context.Context) ([]models.DGFTSchemeConfig, error)
	CreateDGFTClaim(ctx context.Context, claim *models.DGFTClaim) error
	GetDGFTClaimByID(ctx context.Context, id, tenantID uuid.UUID) (*models.DGFTClaim, error)
	GetLatestDGFTClaimByBatch(ctx context.Context, batchID, tenantID uuid.UUID) (*models.DGFTClaim, error)
	UpdateDGFTClaim(ctx context.Context, claim *models.DGFTClaim) error
	DeleteDGFTClaim(ctx context.Context, id, tenantID uuid.UUID) error
	ListDGFTClaimsByTenant(ctx context.Context, tenantID uuid.UUID, schemeType, status, search string, page, pageSize int) ([]models.DGFTClaim, int, error)
	SubmitDGFTClaim(ctx context.Context, id, tenantID uuid.UUID) error
	AddDGFTClaimDocument(ctx context.Context, id, tenantID uuid.UUID, doc models.DGFTClaimDocument) error

	// registry_verifications.go
	CreateRegistryVerification(ctx context.Context, v *models.RegistryVerification) error
	GetRegistryVerificationsByBatch(ctx context.Context, batchID uuid.UUID) ([]models.RegistryVerification, error)
	GetRegistryVerificationByBatchAndType(ctx context.Context, batchID uuid.UUID, registryType string, certificateNo string) (*models.RegistryVerification, error)
	DeleteExpiredRegistryVerifications(ctx context.Context) (int64, error)

	// registry_jobs.go
	CreateRegistryJob(ctx context.Context, j *models.RegistryJob) error
	GetPendingRegistryJobs(ctx context.Context, limit int) ([]models.RegistryJob, error)
	GetRegistryJobByID(ctx context.Context, id uuid.UUID) (*models.RegistryJob, error)
	GetRegistryJobsByBatch(ctx context.Context, batchID uuid.UUID) ([]models.RegistryJob, error)
	UpdateRegistryJobStatus(ctx context.Context, id uuid.UUID, status string, attemptCount int, nextAttemptAt *time.Time, resultStatus, resultTrustTier, resultID, errorMessage string) error

	// registry_audit_log.go
	CreateRegistryAuditLog(ctx context.Context, a *models.RegistryAuditLog) error
	GetRegistryAuditLogsByCertificate(ctx context.Context, registryType, certificateNo string) ([]models.RegistryAuditLog, error)
	GetRegistryAuditLogsByJob(ctx context.Context, jobID uuid.UUID) ([]models.RegistryAuditLog, error)

	// Suppliers
	CreateSupplier(ctx context.Context, supplier *models.Supplier) error
	GetSupplierByID(ctx context.Context, id uuid.UUID) (*models.Supplier, error)
	GetSupplierByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*models.Supplier, error)
	GetSupplierByInvitationToken(ctx context.Context, token string) (*models.Supplier, error)
	ListSuppliersByTenant(ctx context.Context, tenantID uuid.UUID, status string) ([]models.Supplier, error)
	UpdateSupplierStatus(ctx context.Context, tenantID, id uuid.UUID, status string) error
	UpdateSupplierAcceptance(ctx context.Context, id uuid.UUID, passwordHash string) error
	UpdateSupplierLastLogin(ctx context.Context, id uuid.UUID) error

	// Supplier Documents
	CreateSupplierDocument(ctx context.Context, doc *models.SupplierDocument) error
	GetSupplierDocumentByID(ctx context.Context, id uuid.UUID) (*models.SupplierDocument, error)
	ListTenantSupplierDocuments(ctx context.Context, tenantID uuid.UUID, status string, supplierID *uuid.UUID) ([]models.SupplierDocument, error)
	GetSupplierDocumentForDownload(ctx context.Context, tenantID, documentID uuid.UUID, supplierID *uuid.UUID) (*models.SupplierDocument, error)
	GetActiveSupplierCompanyName(ctx context.Context, tenantID, supplierID uuid.UUID) (string, error)
	ReviewSupplierDocument(ctx context.Context, tenantID, id, reviewerID uuid.UUID, status, notes string) (docType, supplierEmail string, err error)

	// supplier_risk_profiles.go
	CreateSupplierRiskProfile(ctx context.Context, p *models.SupplierRiskProfile) error
	GetSupplierRiskProfileBySupplier(ctx context.Context, supplierID uuid.UUID) (*models.SupplierRiskProfile, error)
	UpdateSupplierRiskProfile(ctx context.Context, p *models.SupplierRiskProfile) error
	ListSupplierRiskProfilesByTenant(ctx context.Context, tenantID uuid.UUID) ([]models.SupplierRiskProfile, error)
	GetSupplierRiskProfilesBySuppliers(ctx context.Context, tenantID uuid.UUID, supplierIDs []uuid.UUID) ([]models.SupplierRiskProfile, error)

	// due_diligence_assessments.go
	CreateDueDiligenceAssessment(ctx context.Context, a *models.DueDiligenceAssessment) error
	GetDueDiligenceAssessmentsBySupplier(ctx context.Context, supplierID uuid.UUID) ([]models.DueDiligenceAssessment, error)
	GetDueDiligenceAssessmentByID(ctx context.Context, id uuid.UUID) (*models.DueDiligenceAssessment, error)
	UpdateDueDiligenceAssessment(ctx context.Context, a *models.DueDiligenceAssessment) error

	// supplier_cmrt_reports.go
	CreateSupplierCMRTReport(ctx context.Context, rep *models.SupplierCMRTReport) error
	GetSupplierCMRTReports(ctx context.Context, supplierID uuid.UUID) ([]models.SupplierCMRTReport, error)
	GetLatestSupplierCMRTReport(ctx context.Context, supplierID uuid.UUID) (*models.SupplierCMRTReport, error)

	// corrective_actions.go
	CreateCorrectiveAction(ctx context.Context, ca *models.CorrectiveAction) error
	GetCorrectiveActionByID(ctx context.Context, id uuid.UUID) (*models.CorrectiveAction, error)
	ListCorrectiveActionsByTenant(ctx context.Context, tenantID uuid.UUID, status string) ([]models.CorrectiveAction, error)
	ListCorrectiveActionsBySupplier(ctx context.Context, supplierID uuid.UUID) ([]models.CorrectiveAction, error)
	UpdateCorrectiveActionStatus(ctx context.Context, id uuid.UUID, status string, remediatedAt interface{}, verifiedBy interface{}) error

	// regulatory_sources.go
	CreateRegulatorySource(ctx context.Context, s *models.RegulatorySource) error
	ListRegulatorySources(ctx context.Context, activeOnly bool) ([]*models.RegulatorySource, error)
	GetRegulatorySourceByID(ctx context.Context, id uuid.UUID) (*models.RegulatorySource, error)
	UpdateRegulatorySource(ctx context.Context, s *models.RegulatorySource) error
	UpdateRegulatorySourceFetchMeta(ctx context.Context, id uuid.UUID, fetchedAt time.Time, etag string) error
	DeleteRegulatorySource(ctx context.Context, id uuid.UUID) error

	// regulatory_items.go
	UpsertRegulatoryItem(ctx context.Context, item *models.RegulatoryItem) error
	GetRegulatoryItemBySourceAndExternalID(ctx context.Context, sourceID uuid.UUID, externalID string) (*models.RegulatoryItem, error)
	ListRegulatoryItems(ctx context.Context, f ListRegulatoryItemsFilter) ([]*models.RegulatoryItem, int, error)
	GetRegulatoryItemByID(ctx context.Context, id uuid.UUID) (*models.RegulatoryItem, error)

	// tenant_regulatory_alerts.go
	CreateTenantRegulatoryAlert(ctx context.Context, alert *models.TenantRegulatoryAlert) error
	GetTenantRegulatoryAlerts(ctx context.Context, tenantID uuid.UUID, unreadOnly bool, limit, offset int) ([]*models.TenantRegulatoryAlert, int, error)
	GetTenantRegulatoryAlertUnreadCount(ctx context.Context, tenantID uuid.UUID) (int, error)
	MarkTenantRegulatoryAlertRead(ctx context.Context, alertID, tenantID uuid.UUID) error
	MarkTenantRegulatoryAlertDismissed(ctx context.Context, alertID, tenantID uuid.UUID) error
	ListTenantsForRegulatoryItem(ctx context.Context, item *models.RegulatoryItem) ([]uuid.UUID, error)

	// ai_parse_cache.go
	GetAIParseCache(ctx context.Context, textHash string, promptVersion int, task string) (*models.AIParseCacheEntry, error)
	SetAIParseCache(ctx context.Context, entry *models.AIParseCacheEntry) error

	// ai_call_log.go
	LogAICall(ctx context.Context, entry *models.AICallLogEntry) error
	GetDailyAICallCount(ctx context.Context, provider string, since time.Time) (int, error)

	// ai_regulation_chunk.go
	SaveRegulationChunk(ctx context.Context, chunk *models.AIRegulationChunk) error
	QuerySemanticChunks(ctx context.Context, queryEmbedding []float32, limit int) ([]*models.AIRegulationChunk, error)
	QueryTextChunks(ctx context.Context, query string, limit int) ([]*models.AIRegulationChunk, error)
}
