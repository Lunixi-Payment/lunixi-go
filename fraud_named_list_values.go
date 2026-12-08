package lunixi

import "slices"

// Named lists (/api/v1/fraud/named-lists): wire values. A list is referenced
// in a rule value as "@list:<slug>" and resolved at decision time, so a change
// reaches decisions without republishing the flow.

// Kind of values a named list holds (valueKind). It cannot be changed later.
const (
	FraudNamedListKindCountry         = "country"
	FraudNamedListKindCurrency        = "currency"
	FraudNamedListKindMcc             = "mcc"
	FraudNamedListKindBin             = "bin"
	FraudNamedListKindIP              = "ip"
	FraudNamedListKindAsn             = "asn"
	FraudNamedListKindCustomerID      = "customer_id"
	FraudNamedListKindTerminalID      = "terminal_id"
	FraudNamedListKindText            = "text"
	FraudNamedListKindEmail           = "email"
	FraudNamedListKindPhone           = "phone"
	FraudNamedListKindTcNumber        = "tc_number"
	FraudNamedListKindCardFingerprint = "card_fingerprint"
)

// Per-row result of AddItems (rows[].verdict).
const (
	FraudNamedListVerdictNew                = "new"
	FraudNamedListVerdictDuplicateInRequest = "duplicate_in_request"
	FraudNamedListVerdictAlreadyListed      = "already_listed"
	FraudNamedListVerdictInvalid            = "invalid"
)

// Reason of an invalid row (rows[].reason).
const (
	FraudNamedListReasonInvalidValue     = "invalid_value"
	FraudNamedListReasonNoteTooLong      = "note_too_long"
	FraudNamedListReasonInvalidExpiresAt = "invalid_expires_at"
)

// FraudNamedListReferencePrefix precedes the slug in a rule value.
const FraudNamedListReferencePrefix = "@list:"

// Limits of named lists.
const (
	FraudNamedListMaxListsPerMerchant = 200
	FraudNamedListMaxItemsPerList     = 100000
	FraudNamedListMaxItemsPerCall     = 5000
	FraudNamedListMaxLabelLength      = 120
	FraudNamedListMaxDescriptionLen   = 500
	FraudNamedListMaxNoteLength       = 200
	FraudNamedListMaxValueLength      = 256
	FraudNamedListMaxPageSize         = 500
)

var fraudNamedListValueKinds = []string{"country", "currency", "mcc", "bin", "ip", "asn", "customer_id", "terminal_id", "text", "email", "phone", "tc_number", "card_fingerprint"}

var fraudNamedListPersonalDataKinds = []string{"email", "phone", "tc_number", "card_fingerprint"}

var fraudNamedListItemVerdicts = []string{"new", "duplicate_in_request", "already_listed", "invalid"}

var fraudNamedListItemReasons = []string{"invalid_value", "note_too_long", "invalid_expires_at"}

var fraudNamedListScopes = []string{"platform", "merchant"}

var fraudNamedListStatuses = []string{"ACTIVE", "ARCHIVED"}

var fraudNamedListCreateFields = []string{"slug", "label", "valueKind", "description"}

var fraudNamedListUpdateFields = []string{"label", "description"}

var fraudNamedListItemFields = []string{"value", "note", "expiresAt"}

var fraudNamedListRemoveFields = []string{"values", "itemIds"}

// FraudNamedListValueKinds returns the valueKind values.
func FraudNamedListValueKinds() []string { return slices.Clone(fraudNamedListValueKinds) }

// FraudNamedListPersonalDataKinds returns the kinds stored only as a keyed
// digest plus a mask; their values are returned masked.
func FraudNamedListPersonalDataKinds() []string {
	return slices.Clone(fraudNamedListPersonalDataKinds)
}

// FraudNamedListItemVerdicts returns the rows[].verdict values of AddItems.
func FraudNamedListItemVerdicts() []string { return slices.Clone(fraudNamedListItemVerdicts) }

// FraudNamedListItemReasons returns the rows[].reason values of an invalid row.
func FraudNamedListItemReasons() []string { return slices.Clone(fraudNamedListItemReasons) }

// FraudNamedListScopes returns the scope values (platform lists are read-only).
func FraudNamedListScopes() []string { return slices.Clone(fraudNamedListScopes) }

// FraudNamedListStatuses returns the status values.
func FraudNamedListStatuses() []string { return slices.Clone(fraudNamedListStatuses) }

// FraudNamedListCreateFields returns the fields a create body may carry.
func FraudNamedListCreateFields() []string { return slices.Clone(fraudNamedListCreateFields) }

// FraudNamedListUpdateFields returns the fields an update body may carry.
func FraudNamedListUpdateFields() []string { return slices.Clone(fraudNamedListUpdateFields) }

// FraudNamedListItemFields returns the fields of one added value.
func FraudNamedListItemFields() []string { return slices.Clone(fraudNamedListItemFields) }

// FraudNamedListRemoveFields returns the fields a remove body may carry.
func FraudNamedListRemoveFields() []string { return slices.Clone(fraudNamedListRemoveFields) }
