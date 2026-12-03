package lunixi

// Sanctions screening (/api/v1/sanction/*, product SANCTION_SERVICE): value
// sets, the route table and the clear-reading rule.

// Risk domains a screening can be narrowed to (riskDomains). Omitted: every
// domain.
const (
	SanctionRiskDomainSanctions  = "sanctions"
	SanctionRiskDomainPep        = "pep"
	SanctionRiskDomainRca        = "rca"
	SanctionRiskDomainWanted     = "wanted"
	SanctionRiskDomainRegulatory = "regulatory"
	SanctionRiskDomainDebarment  = "debarment"
	SanctionRiskDomainOwnership  = "ownership"
	SanctionRiskDomainVessel     = "vessel"
	SanctionRiskDomainSecurities = "securities"
)

// Name-screening presets (mode). Sent with riskDomains, their intersection is
// screened.
const (
	SanctionScreenModeSanctionsOnly = "sanctions_only"
	SanctionScreenModeSanctionsPep  = "sanctions_pep"
	SanctionScreenModeFullRisk      = "full_risk"
)

// Wallet-screening depth (mode); the wider modes add exposure and
// crypto-intelligence hits.
const (
	SanctionWalletScreenModeSanctions = "wallet_sanctions"
	SanctionWalletScreenModeRisk      = "wallet_risk"
	SanctionWalletScreenModeFullAML   = "wallet_full_aml"
)

// Subject of a name screening or a monitoring registration (subjectType).
const (
	SanctionSubjectTypePerson       = "person"
	SanctionSubjectTypeOrganization = "organization"
)

// How much of the requested scope a screening covered (coverageStatus).
// COMPLETE: every requested risk domain was screened. PARTIAL: some requested
// domain has no list (uncoveredRiskDomains, uncoveredSources); no match is
// clear only for what was screened. DEGRADED: the candidate search was
// limited; run the screening again.
const (
	SanctionCoverageStatusComplete = "COMPLETE"
	SanctionCoverageStatusPartial  = "PARTIAL"
	SanctionCoverageStatusDegraded = "DEGRADED"
)

// Strength of a screening hit (hitType).
const (
	SanctionHitTypeExact    = "exact"
	SanctionHitTypeProbable = "probable"
	SanctionHitTypePossible = "possible"
)

// Sanction webhook events.
const (
	SanctionEventMatchDetected          = "screening.match.detected"
	SanctionEventFalsePositiveCleared   = "screening.false_positive.cleared"
	SanctionEventMonitoringAlertCreated = "ongoing_monitoring.alert.created"
	SanctionEventMonitoringClear        = "ongoing_monitoring.clear"
	// A bulk screening job finished (batchId, status, counts, scopeHash,
	// resultsSha256, startedAt, finishedAt, expiresAt).
	SanctionEventBatchScreeningCompleted = "sanction.batch_screening.completed"
	// A bulk screening job failed: the completed payload plus failureCode.
	SanctionEventBatchScreeningFailed = "sanction.batch_screening.failed"
	// A bulk screening job was erased (batchId, erasedAt, certificateSha256).
	SanctionEventBatchScreeningErased = "sanction.batch_screening.erased"
	// A monitored subject's country was added to the FATF call-for-action
	// list (monitoredEntityId, externalCustomerId, subjectName, fields,
	// country, listCode, listName, listDate, listVersionId,
	// screeningRequestId, detectedAt, caseId, severity). Event id
	// sanction.monitoring.jurisdiction_risk_found:<finding id>.
	SanctionEventMonitoringJurisdictionRiskFound = "sanction.monitoring.jurisdiction_risk_found"
)

// Why a screening's coverage is not COMPLETE (coverageReasons).
// JURISDICTION_LISTS_UNAVAILABLE is informational: the country risk lists
// could not be read, so the country was not assessed; the name result and
// coverageStatus are unchanged.
const (
	SanctionCoverageReasonNoApplicableDomain           = "NO_APPLICABLE_DOMAIN"
	SanctionCoverageReasonDomainNotPublished           = "DOMAIN_NOT_PUBLISHED"
	SanctionCoverageReasonDatasetNotPublished          = "DATASET_NOT_PUBLISHED"
	SanctionCoverageReasonJurisdictionListsUnavailable = "JURISDICTION_LISTS_UNAVAILABLE"
)

// Country risk lists of name screening (jurisdictionRisk). The subject's
// countries (country, nationality, residenceCountry, registrationCountry)
// are compared with each list one by one. FATF_CALL_FOR_ACTION (effect
// REVIEW) turns an allow into a review; FATF_INCREASED_MONITORING and
// EU_HIGH_RISK_THIRD_COUNTRIES (EU Delegated Regulation 2016/1675) are
// information only (INFO). A country never blocks on its own.
const (
	SanctionJurisdictionListFATFCallForAction        = "FATF_CALL_FOR_ACTION"
	SanctionJurisdictionListFATFIncreasedMonitoring  = "FATF_INCREASED_MONITORING"
	SanctionJurisdictionListEUHighRiskThirdCountries = "EU_HIGH_RISK_THIRD_COUNTRIES"
)

// Effect of a country risk match; jurisdictionRisk.effect is the strongest
// match's effect, NONE without a match.
const (
	SanctionJurisdictionRiskEffectReview = "REVIEW"
	SanctionJurisdictionRiskEffectInfo   = "INFO"
	SanctionJurisdictionRiskEffectNone   = "NONE"
)

// Whether the country risk was assessed (jurisdictionRisk.status). ASSESSED:
// a country was compared; NO_COUNTRY: the request gave none; UNAVAILABLE: the
// lists could not be read.
const (
	SanctionJurisdictionRiskStatusAssessed    = "ASSESSED"
	SanctionJurisdictionRiskStatusNoCountry   = "NO_COUNTRY"
	SanctionJurisdictionRiskStatusUnavailable = "UNAVAILABLE"
)

// Why a website hit matched (hits[].matchType): the screened host is the
// listed host (EXACT_HOST, score 100) or a subdomain of it (PARENT_DOMAIN,
// score 80).
const (
	SanctionWebsiteMatchExactHost    = "EXACT_HOST"
	SanctionWebsiteMatchParentDomain = "PARENT_DOMAIN"
)

// Bulk screening job states (status): DRAFT → UPLOADED → VALIDATING →
// VALIDATED → QUEUED → RUNNING → REPORTING → COMPLETED, or FAILED
// (failureCode), CANCELLED, ERASED.
const (
	SanctionBatchStatusDraft      = "DRAFT"
	SanctionBatchStatusUploaded   = "UPLOADED"
	SanctionBatchStatusValidating = "VALIDATING"
	SanctionBatchStatusValidated  = "VALIDATED"
	SanctionBatchStatusQueued     = "QUEUED"
	SanctionBatchStatusRunning    = "RUNNING"
	SanctionBatchStatusReporting  = "REPORTING"
	SanctionBatchStatusCompleted  = "COMPLETED"
	SanctionBatchStatusFailed     = "FAILED"
	SanctionBatchStatusCancelled  = "CANCELLED"
	SanctionBatchStatusErased     = "ERASED"
)

// Bulk screening report formats (GetBatchReportUrl). pdf takes the language
// from lang, then Accept-Language, then Turkish.
const (
	SanctionBatchReportPDF   = "pdf"
	SanctionBatchReportPDFTr = "pdf_tr"
	SanctionBatchReportPDFEn = "pdf_en"
	SanctionBatchReportXLSX  = "xlsx"
	SanctionBatchReportCSV   = "csv"
)

// Bulk screening row and hit decisions (decision filter).
const (
	SanctionBatchDecisionBlock  = "block"
	SanctionBatchDecisionReview = "review"
	SanctionBatchDecisionAllow  = "allow"
)

// sanctionRoutes is the single description of every sanction route the SDK
// calls: method, path template, the body fields the gateway forwards to the
// sanction service (it drops any other field silently, so the SDK refuses it
// before sending) and the query parameters it reads. Screening routes are
// read only when the answer is status "success".
//
// Only routes an API key can reach are listed (all need
// sanction:view_results): the screening report PDF is a panel route, and
// adding deny-list entries, analyst decisions, case assignment, entity
// resolution, list-source syncs and the adverse-media policy need
// permissions an API key does not carry.
var sanctionRoutes = map[string]Route{
	"screenName":                 {Method: "POST", Path: "/api/v1/sanction/screening/name", Screening: true, Required: []string{"name"}, Optional: []string{"subjectType", "country", "dateOfBirth", "identifiers", "riskDomains", "mode", "threshold", "customerReference", "nationality", "residenceCountry", "registrationCountry"}},
	"screenWallet":               {Method: "POST", Path: "/api/v1/sanction/screening/wallet", Screening: true, Required: []string{"walletAddress"}, Optional: []string{"chain", "mode", "customerReference"}},
	"screenWebsite":              {Method: "POST", Path: "/api/v1/sanction/screening/website", Screening: true, Required: []string{"website"}, Optional: []string{"customerReference"}},
	"screenAccount":              {Method: "POST", Path: "/api/v1/sanction/screening/account", Screening: true, Required: []string{"accountValue", "accountScheme"}, Optional: []string{"providerCode", "productChannel", "customerReference"}},
	"screenTransaction":          {Method: "POST", Path: "/api/v1/sanction/screening/transaction", Screening: true, Required: []string{}, Optional: []string{"transactionType", "direction", "amount", "currency", "channel", "occurredAt", "parties", "accounts", "metadataJson"}, AnyOf: []string{"parties", "accounts"}},
	"screenPublicProcurementBan": {Method: "POST", Path: "/api/v1/sanction/intelligence/public-procurement-ban", Screening: true, Required: []string{}, Optional: []string{"entityName", "tckn", "vkn", "entityType", "onlyActive", "limit", "customerReference", "productChannel"}, AnyOf: []string{"entityName", "tckn", "vkn"}},
	"screenAdverseMedia":         {Method: "POST", Path: "/api/v1/sanction/intelligence/adverse-media", Screening: true, Required: []string{}, Optional: []string{"entityName", "entityType", "tckn", "vkn", "countryCode", "limit", "onlyActive", "customerReference", "productChannel"}},
	"evaluateBehavioralAlert":    {Method: "POST", Path: "/api/v1/sanction/intelligence/behavioral-alert", Screening: true, Required: []string{}, Optional: []string{"subjectReference", "customerReference", "productChannel", "velocityScore", "unusualPattern", "countryRiskLevel", "metadataJson"}},
	"listScreeningHistory":       {Method: "GET", Path: "/api/v1/sanction/screening/history", Query: []string{"limit", "cursor"}},
	"registerMonitoring":         {Method: "POST", Path: "/api/v1/sanction/monitoring/register", Required: []string{"externalCustomerId"}, Optional: []string{"subjectType", "profileJson", "frequency", "riskDomainScope"}},
	"listMonitoringAlerts":       {Method: "GET", Path: "/api/v1/sanction/monitoring/alerts", Query: []string{"status", "limit", "cursor", "includeTotal"}},
	"listMonitoredEntities":      {Method: "GET", Path: "/api/v1/sanction/monitoring/entities", Query: []string{"activeOnly", "limit", "cursor", "includeTotal"}},
	"listMonitoringMatches":      {Method: "GET", Path: "/api/v1/sanction/monitoring/matches", Query: []string{"status", "limit", "cursor"}},
	"getDatasetFreshness":        {Method: "GET", Path: "/api/v1/sanction/monitoring/dataset-freshness"},
	"searchEntities":             {Method: "GET", Path: "/api/v1/sanction/intelligence/entity-search", Query: []string{"q", "limit"}},
	"getEntityProfile":           {Method: "GET", Path: "/api/v1/sanction/intelligence/entity-profiles/:entityId", Query: []string{"screeningRequestId"}},
	"getEntityGraph":             {Method: "GET", Path: "/api/v1/sanction/intelligence/entity-graph/:entityId", Query: []string{"depth"}},
	"getIndirectExposure":        {Method: "GET", Path: "/api/v1/sanction/intelligence/indirect-exposure/:entityId", Query: []string{"maxDepth", "entityIds"}},
	"getOwnershipAggregation":    {Method: "GET", Path: "/api/v1/sanction/intelligence/ownership-aggregation/:entityId", Query: []string{"depth", "entityIds"}},
	"listBlacklistEntries":       {Method: "GET", Path: "/api/v1/sanction/blacklist", Query: []string{"limit", "cursor"}},

	// Bulk screening: writes need sanction:batch_screen and X-Actor-Id
	// (ActorID), reads sanction:batch_view.
	"listCatalog":                {Method: "GET", Path: "/api/v1/sanction/lists", Query: []string{"riskDomain"}},
	"createBatch":                {Method: "POST", Path: "/api/v1/sanction/batches", ActorID: true, IdempotencyKey: true, Required: []string{"name"}, Optional: []string{"retentionDays", "defaultSubjectType", "listScope", "headlineGroups"}},
	"createBatchUploadSession":   {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/upload-session", ActorID: true, Required: []string{"fileName", "contentType", "bytes", "sha256"}, Optional: []string{}},
	"completeBatchUpload":        {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/upload-complete", ActorID: true, Required: []string{"uploadId", "parts"}, Optional: []string{}},
	"appendBatchRows":            {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/rows", ActorID: true, Required: []string{"chunkNo", "rows"}, Optional: []string{}},
	"setBatchColumnMapping":      {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/column-mapping", ActorID: true, Required: []string{"mapping"}, Optional: []string{"defaultSubjectType"}},
	"getBatchValidation":         {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/validation"},
	"getBatchEstimate":           {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/estimate"},
	"submitBatch":                {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/submit", ActorID: true, Required: []string{"confirmEstimate", "estimateAmountMinor"}, Optional: []string{}},
	"cancelBatch":                {Method: "POST", Path: "/api/v1/sanction/batches/:batchId/cancel", ActorID: true, Required: []string{}, Optional: []string{"reason"}},
	"listBatches":                {Method: "GET", Path: "/api/v1/sanction/batches", Query: []string{"limit", "cursor", "status"}},
	"getBatch":                   {Method: "GET", Path: "/api/v1/sanction/batches/:batchId"},
	"listBatchResults":           {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/results", Query: []string{"limit", "cursor", "decision", "tier", "group", "listId", "basis", "customerReference", "status"}},
	"getBatchResultRow":          {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/results/:rowNo"},
	"getBatchReportUrl":          {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/reports/:format", Query: []string{"lang"}},
	"eraseBatch":                 {Method: "DELETE", Path: "/api/v1/sanction/batches/:batchId", ActorID: true, Required: []string{}, Optional: []string{"reason"}},
	"getBatchErasureCertificate": {Method: "GET", Path: "/api/v1/sanction/batches/:batchId/erasure-certificate"},
}

// sanctionNestedFields are the fields of the nested lists, checked element
// by element (the service drops anything else).
var sanctionNestedFields = map[string]NestedFields{
	"screenName.identifiers":     {Required: []string{"type", "value"}, Optional: []string{}},
	"screenTransaction.parties":  {Required: []string{"name"}, Optional: []string{"role", "subjectType", "countryCode", "customerId", "dateOfBirth", "nationalId"}},
	"screenTransaction.accounts": {Required: []string{"accountType", "value"}, Optional: []string{"role", "providerCode", "chain"}},
	"createBatch.headlineGroups": {Required: []string{"id", "listIds"}, Optional: []string{"labelTr", "labelEn"}},
	"completeBatchUpload.parts":  {Required: []string{"partNo", "etag"}, Optional: []string{}},
	"appendBatchRows.rows":       {Required: []string{"name"}, Optional: []string{"subjectType", "dateOfBirth", "country", "identifiers", "customerReference", "nationality", "residenceCountry", "registrationCountry"}},
}

// sanctionValueSets are checked before sending; the sanction service refuses
// anything else with 400.
var sanctionValueSets = map[string][]string{
	"screenName.riskDomains":             SanctionRiskDomains(),
	"screenName.mode":                    SanctionScreenModes(),
	"screenName.subjectType":             SanctionSubjectTypes(),
	"screenWallet.mode":                  SanctionWalletScreenModes(),
	"registerMonitoring.subjectType":     SanctionSubjectTypes(),
	"registerMonitoring.riskDomainScope": SanctionRiskDomains(),
	// The row field is checked by the gateway; it is listed for the catalog.
	"appendBatchRows.rows.subjectType":         SanctionSubjectTypes(),
	"createBatch.defaultSubjectType":           SanctionSubjectTypes(),
	"setBatchColumnMapping.defaultSubjectType": SanctionSubjectTypes(),
}

// SanctionRoutes returns a copy of the sanction route table (route name →
// Route), the same table as the other Lunixi SDKs.
func SanctionRoutes() map[string]Route { return cloneRoutes(sanctionRoutes) }

// SanctionNestedFields returns a copy of the fields of the nested lists
// ("route.field" → fields).
func SanctionNestedFields() map[string]NestedFields { return cloneNested(sanctionNestedFields) }

// SanctionValueSets returns a copy of the value sets checked before sending
// ("route.field" → values).
func SanctionValueSets() map[string][]string { return cloneLists(sanctionValueSets) }

// SanctionRiskDomains lists the risk domains in wire order.
func SanctionRiskDomains() []string {
	return []string{SanctionRiskDomainSanctions, SanctionRiskDomainPep, SanctionRiskDomainRca, SanctionRiskDomainWanted, SanctionRiskDomainRegulatory, SanctionRiskDomainDebarment, SanctionRiskDomainOwnership, SanctionRiskDomainVessel, SanctionRiskDomainSecurities}
}

// SanctionScreenModes lists the name-screening modes in wire order.
func SanctionScreenModes() []string {
	return []string{SanctionScreenModeSanctionsOnly, SanctionScreenModeSanctionsPep, SanctionScreenModeFullRisk}
}

// SanctionWalletScreenModes lists the wallet-screening modes in wire order.
func SanctionWalletScreenModes() []string {
	return []string{SanctionWalletScreenModeSanctions, SanctionWalletScreenModeRisk, SanctionWalletScreenModeFullAML}
}

// SanctionSubjectTypes lists the subject types in wire order.
func SanctionSubjectTypes() []string {
	return []string{SanctionSubjectTypePerson, SanctionSubjectTypeOrganization}
}

// SanctionCoverageStatuses lists the coverage statuses in wire order.
func SanctionCoverageStatuses() []string {
	return []string{SanctionCoverageStatusComplete, SanctionCoverageStatusPartial, SanctionCoverageStatusDegraded}
}

// SanctionHitTypes lists the hit types in wire order.
func SanctionHitTypes() []string {
	return []string{SanctionHitTypeExact, SanctionHitTypeProbable, SanctionHitTypePossible}
}
