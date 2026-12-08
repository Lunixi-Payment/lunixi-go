package lunixi

import "slices"

// Warnings of a fraud decision (Data.warnings of Evaluate): each names a
// request field that was missing (field) and the check family that is
// weaker without it (affects). Warnings are informational: they never change
// the decision. New codes and families may be added; ignore unknown ones.

// FraudDecisionWarningFieldMissing is the code of a warning about a request
// field that would strengthen a check but was not sent.
const FraudDecisionWarningFieldMissing = "field_missing"

// Check family a decision warning names (affects).
const (
	FraudDecisionWarningAffectsCustomerHistory = "customer_history"
	FraudDecisionWarningAffectsAmountRules     = "amount_rules"
	FraudDecisionWarningAffectsOutcomeLabels   = "outcome_labels"
	FraudDecisionWarningAffectsDeviceSignals   = "device_signals"
	FraudDecisionWarningAffectsNetworkSignals  = "network_signals"
	FraudDecisionWarningAffectsCardSignals     = "card_signals"
	FraudDecisionWarningAffectsPayeeHistory    = "payee_history"
)

var fraudDecisionWarningCodes = []string{"field_missing"}

var fraudDecisionWarningAffects = []string{"customer_history", "amount_rules", "outcome_labels", "device_signals", "network_signals", "card_signals", "payee_history"}

// FraudDecisionWarningCodes returns the warning code values.
func FraudDecisionWarningCodes() []string { return slices.Clone(fraudDecisionWarningCodes) }

// FraudDecisionWarningAffects returns the check families a warning can name.
func FraudDecisionWarningAffects() []string { return slices.Clone(fraudDecisionWarningAffects) }

// FraudDecisionWarning is one entry of Data.warnings of an Evaluate response,
// for decoding with encoding/json.
type FraudDecisionWarning struct {
	// Code is the warning code, e.g. FraudDecisionWarningFieldMissing.
	Code string `json:"code"`
	// Field is the request field that was missing, e.g. "customer.id".
	Field string `json:"field"`
	// Affects is the check family that is weaker without it.
	Affects string `json:"affects"`
}
