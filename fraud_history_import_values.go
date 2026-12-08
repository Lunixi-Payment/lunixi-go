package lunixi

import "slices"

// History import (/api/v1/fraud/history-imports): wire values. A job imports
// up to 13 months of past events, outcome labels, block / trusted list
// entries and declared customer profiles, in batches. Imported rows are not
// billed and raise no alerts; counters are built once the job is sealed.

// Kind of rows a job imports (kinds), also the kind of Upload.
const (
	FraudHistoryImportKindEvents           = "events"
	FraudHistoryImportKindLabels           = "labels"
	FraudHistoryImportKindListEntries      = "list_entries"
	FraudHistoryImportKindCustomerProfiles = "customer_profiles"
)

// Status of a history import job.
const (
	FraudHistoryImportStatusOpen       = "OPEN"
	FraudHistoryImportStatusSealed     = "SEALED"
	FraudHistoryImportStatusRebuilding = "REBUILDING"
	FraudHistoryImportStatusDone       = "DONE"
	FraudHistoryImportStatusFailed     = "FAILED"
	FraudHistoryImportStatusCancelled  = "CANCELLED"
	FraudHistoryImportStatusRolledBack = "ROLLED_BACK"
)

// Label of an outcome label row.
const (
	FraudHistoryImportLabelFraud        = "fraud"
	FraudHistoryImportLabelLegit        = "legit"
	FraudHistoryImportLabelLossNonFraud = "loss_non_fraud"
)

// List type of a list entry row.
const (
	FraudHistoryImportListTypeBlock   = "block"
	FraudHistoryImportListTypeTrusted = "trusted"
)

// FraudHistoryImportTimestampPattern is ISO-8601 with an explicit offset (Z
// or ±hh:mm), matched case-insensitively; a timestamp without one is
// rejected.
const FraudHistoryImportTimestampPattern = `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?(?:Z|[+-]\d{2}:?\d{2})$`

// Limits of history import.
const (
	FraudHistoryImportMaxEventsPerBatch           = 500
	FraudHistoryImportMaxLabelsPerBatch           = 1000
	FraudHistoryImportMaxListEntriesPerBatch      = 1000
	FraudHistoryImportMaxCustomerProfilesPerBatch = 1000
	FraudHistoryImportMaxDepthMonths              = 13
	FraudHistoryImportMaxLabelLength              = 120
	FraudHistoryImportMaxBatchSeq                 = 2147483647
	FraudHistoryImportMaxListPageSize             = 100
	FraudHistoryImportMaxRejectionsPageSize       = 500
)

var fraudHistoryImportKinds = []string{"events", "labels", "list_entries", "customer_profiles"}

var fraudHistoryImportStatuses = []string{"OPEN", "SEALED", "REBUILDING", "DONE", "FAILED", "CANCELLED", "ROLLED_BACK"}

var fraudHistoryImportLabelOutcomes = []string{"fraud", "legit", "loss_non_fraud"}

var fraudHistoryImportListTypes = []string{"block", "trusted"}

var fraudHistoryImportCreateFields = []string{"rangeFrom", "cutoverAt", "kinds", "label"}

var fraudHistoryImportLabelFields = []string{"eventId", "paymentId", "label", "labeledAt", "reasonCode"}

var fraudHistoryImportListEntryFields = []string{"ref", "listType", "dataType", "value", "description", "expiresAt"}

var fraudHistoryImportCustomerProfileFields = []string{"ref", "customerId", "declaredMonthlyIncome", "expectedMonthlyVolume", "declaredAt"}

// FraudHistoryImportKinds returns the kinds a job imports.
func FraudHistoryImportKinds() []string { return slices.Clone(fraudHistoryImportKinds) }

// FraudHistoryImportStatuses returns the job status values.
func FraudHistoryImportStatuses() []string { return slices.Clone(fraudHistoryImportStatuses) }

// FraudHistoryImportLabelOutcomes returns the label values of an outcome
// label row.
func FraudHistoryImportLabelOutcomes() []string { return slices.Clone(fraudHistoryImportLabelOutcomes) }

// FraudHistoryImportListTypes returns the listType values of a list entry row.
func FraudHistoryImportListTypes() []string { return slices.Clone(fraudHistoryImportListTypes) }

// FraudHistoryImportCreateFields returns the fields a create body may carry.
func FraudHistoryImportCreateFields() []string { return slices.Clone(fraudHistoryImportCreateFields) }

// FraudHistoryImportLabelFields returns the fields of an outcome label row.
func FraudHistoryImportLabelFields() []string { return slices.Clone(fraudHistoryImportLabelFields) }

// FraudHistoryImportListEntryFields returns the fields of a list entry row.
func FraudHistoryImportListEntryFields() []string {
	return slices.Clone(fraudHistoryImportListEntryFields)
}

// FraudHistoryImportCustomerProfileFields returns the fields of a declared
// customer profile row.
func FraudHistoryImportCustomerProfileFields() []string {
	return slices.Clone(fraudHistoryImportCustomerProfileFields)
}
