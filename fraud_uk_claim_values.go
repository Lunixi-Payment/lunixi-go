package lunixi

import "slices"

// UK APP reimbursement claims (POST /api/v1/fraud/uk-claims): wire values.
// The gateway rejects an unknown key with 400; these lists let the SDK fail
// locally with the offending key name.

// Which side of the payment the claim is recorded for (role).
const (
	FraudUkClaimRoleSending   = "sending"
	FraudUkClaimRoleReceiving = "receiving"
)

// Payer category (payerType).
const (
	FraudUkClaimPayerTypeIndividual      = "individual"
	FraudUkClaimPayerTypeMicroEnterprise = "micro_enterprise"
	FraudUkClaimPayerTypeCharity         = "charity"
	FraudUkClaimPayerTypeBusinessOther   = "business_other"
)

// Who reported the claim (reportedBy).
const (
	FraudUkClaimReportedByVictim = "victim"
	FraudUkClaimReportedByAgent  = "agent"
)

// Scam category (scamType).
const (
	FraudUkClaimScamTypeImpersonationBankPolice = "impersonation_bank_police"
	FraudUkClaimScamTypeImpersonationOther      = "impersonation_other"
	FraudUkClaimScamTypeInvestment              = "investment"
	FraudUkClaimScamTypeRomance                 = "romance"
	FraudUkClaimScamTypePurchase                = "purchase"
	FraudUkClaimScamTypeAdvanceFee              = "advance_fee"
	FraudUkClaimScamTypeInvoiceMandate          = "invoice_mandate"
	FraudUkClaimScamTypeCeoFraud                = "ceo_fraud"
	FraudUkClaimScamTypeOther                   = "other"
)

// Payment scheme of a claimed payment (payments[].scheme).
const (
	FraudUkClaimSchemeFasterPayments = "faster_payments"
	FraudUkClaimSchemeChaps          = "chaps"
	FraudUkClaimSchemeBacs           = "bacs"
	FraudUkClaimSchemeSepa           = "sepa"
	FraudUkClaimSchemeSwift          = "swift"
	FraudUkClaimSchemeOnUs           = "on_us"
	FraudUkClaimSchemeCard           = "card"
	FraudUkClaimSchemeOther          = "other"
)

// Deadline kinds carried by the fraud.uk_claim.deadline webhook event.
const (
	FraudUkClaimDeadlineKindReceivingNotify = "receiving_notify"
	FraudUkClaimDeadlineKindReimburse       = "reimburse"
	FraudUkClaimDeadlineKindHardClose       = "hard_close"
)

// FraudEventUkClaimDeadline: a UK APP claim obligation (receiving-firm
// notice, reimbursement, hard close) is due soon or overdue.
const FraudEventUkClaimDeadline = "fraud.uk_claim.deadline"

// FraudUkClaimPaymentLimit is the largest number of payments one claim holds.
const FraudUkClaimPaymentLimit = 200

var fraudUkClaimFields = []string{"role", "reportedAt", "externalClaimRef", "linkedClaimIds", "subMerchantRef", "victimRef", "payerType", "payerStaffCount", "payerTurnoverOrBalanceEurMinor", "payerAnnualIncomeGbpMinor", "reportedBy", "scamType", "currency", "counterpartyPspCode", "payments"}

var fraudUkClaimPaymentFields = []string{"paymentRef", "fraudDecisionLogId", "traceId", "scheme", "executedAt", "amountMinor", "receivingPspCode", "payeeIban", "payeeSortCode", "payeeAccountNumber", "warningRecord", "delayRecord"}

var fraudUkClaimRoles = []string{FraudUkClaimRoleSending, FraudUkClaimRoleReceiving}

var fraudUkClaimPayerTypes = []string{FraudUkClaimPayerTypeIndividual, FraudUkClaimPayerTypeMicroEnterprise, FraudUkClaimPayerTypeCharity, FraudUkClaimPayerTypeBusinessOther}

var fraudUkClaimReportedBy = []string{FraudUkClaimReportedByVictim, FraudUkClaimReportedByAgent}

var fraudUkClaimScamTypes = []string{FraudUkClaimScamTypeImpersonationBankPolice, FraudUkClaimScamTypeImpersonationOther, FraudUkClaimScamTypeInvestment, FraudUkClaimScamTypeRomance, FraudUkClaimScamTypePurchase, FraudUkClaimScamTypeAdvanceFee, FraudUkClaimScamTypeInvoiceMandate, FraudUkClaimScamTypeCeoFraud, FraudUkClaimScamTypeOther}

var fraudUkClaimSchemes = []string{FraudUkClaimSchemeFasterPayments, FraudUkClaimSchemeChaps, FraudUkClaimSchemeBacs, FraudUkClaimSchemeSepa, FraudUkClaimSchemeSwift, FraudUkClaimSchemeOnUs, FraudUkClaimSchemeCard, FraudUkClaimSchemeOther}

var fraudUkClaimDeadlineKinds = []string{FraudUkClaimDeadlineKindReceivingNotify, FraudUkClaimDeadlineKindReimburse, FraudUkClaimDeadlineKindHardClose}

// FraudUkClaimFields returns the fields a UK claim body may carry.
func FraudUkClaimFields() []string { return slices.Clone(fraudUkClaimFields) }

// FraudUkClaimPaymentFields returns the fields of one claimed payment.
func FraudUkClaimPaymentFields() []string { return slices.Clone(fraudUkClaimPaymentFields) }

// FraudUkClaimRoles returns the role values.
func FraudUkClaimRoles() []string { return slices.Clone(fraudUkClaimRoles) }

// FraudUkClaimPayerTypes returns the payerType values.
func FraudUkClaimPayerTypes() []string { return slices.Clone(fraudUkClaimPayerTypes) }

// FraudUkClaimReportedByValues returns the reportedBy values.
func FraudUkClaimReportedByValues() []string { return slices.Clone(fraudUkClaimReportedBy) }

// FraudUkClaimScamTypes returns the scamType values.
func FraudUkClaimScamTypes() []string { return slices.Clone(fraudUkClaimScamTypes) }

// FraudUkClaimSchemes returns the payments[].scheme values.
func FraudUkClaimSchemes() []string { return slices.Clone(fraudUkClaimSchemes) }

// FraudUkClaimDeadlineKinds returns the deadline kinds of the
// fraud.uk_claim.deadline event.
func FraudUkClaimDeadlineKinds() []string { return slices.Clone(fraudUkClaimDeadlineKinds) }
