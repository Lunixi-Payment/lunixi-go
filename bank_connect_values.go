package lunixi

import (
	"regexp"
	"slices"
	"strings"
)

// Bank accounts (/api/v1/bank-connect, product BANK_CONNECT): value sets,
// query filters, the transfer, exchange and saved recipient route table, the
// POS account values, provider and capability status values, error codes
// and webhook events.

// Status of a bank connection. Data is read only while a connection is
// ACTIVE or DEGRADED (DEGRADED: the last reads from the bank failed, so the
// data may be older; see the account's freshness). RequestSync on any other
// status is 409 bank_connect.connection.not_active.
const (
	BankConnectionStatusPendingDocuments = "PENDING_DOCUMENTS"
	BankConnectionStatusUnderReview      = "UNDER_REVIEW"
	BankConnectionStatusPendingSetup     = "PENDING_SETUP"
	BankConnectionStatusActive           = "ACTIVE"
	BankConnectionStatusDegraded         = "DEGRADED"
	BankConnectionStatusSuspended        = "SUSPENDED"
	BankConnectionStatusDisconnected     = "DISCONNECTED"
)

// Status of a connected bank account.
const (
	BankAccountStatusActive   = "ACTIVE"
	BankAccountStatusInactive = "INACTIVE"
)

// Direction of a bank transaction: money in (CREDIT) or out (DEBIT).
// amountMinor is always positive.
const (
	BankTransactionDirectionCredit = "CREDIT"
	BankTransactionDirectionDebit  = "DEBIT"
)

// Lunixi's bank-independent transaction type (canonicalType).
const (
	BankTransactionTypeTransferIn          = "TRANSFER_IN"
	BankTransactionTypeTransferOut         = "TRANSFER_OUT"
	BankTransactionTypeInternalIn          = "INTERNAL_IN"
	BankTransactionTypeInternalOut         = "INTERNAL_OUT"
	BankTransactionTypePosSettlement       = "POS_SETTLEMENT"
	BankTransactionTypePosSettlementRefund = "POS_SETTLEMENT_REFUND"
	BankTransactionTypeFee                 = "FEE"
	BankTransactionTypeTax                 = "TAX"
	BankTransactionTypeCashIn              = "CASH_IN"
	BankTransactionTypeCashOut             = "CASH_OUT"
	BankTransactionTypeCard                = "CARD"
	BankTransactionTypeLoan                = "LOAN"
	BankTransactionTypeFX                  = "FX"
	BankTransactionTypeInterest            = "INTEREST"
	BankTransactionTypeOther               = "OTHER"
)

// Availability of a bank in the catalogue. AVAILABLE: the bank can be
// connected (connections are started in the Lunixi dashboard).
const (
	BankAvailabilityAvailable  = "AVAILABLE"
	BankAvailabilityComingSoon = "COMING_SOON"
)

// What a bank or a connection offers (capabilities). OUTGOING_TRANSFER and
// FX_EXCHANGE: the connection can send transfers (BankConnect.Transfers) and
// exchange currency (BankConnect.FX). POS_ACQUIRING: the bank's merchant
// (POS) records are read (BankConnect.PosAccounts). A bank's capabilities
// are those of its recommended provider; a connection's capabilities list
// only the ENABLED ones (see capabilityStatus and BankCapabilityStatus*).
// Every capability except ACCOUNT_LIST can be turned off in the Lunixi
// dashboard.
const (
	BankCapabilityAccountList      = "ACCOUNT_LIST"
	BankCapabilityBalance          = "BALANCE"
	BankCapabilityTransactions     = "TRANSACTIONS"
	BankCapabilityOutgoingTransfer = "OUTGOING_TRANSFER"
	BankCapabilityFXExchange       = "FX_EXCHANGE"
	BankCapabilityPosAcquiring     = "POS_ACQUIRING"
)

// Kind of a provider in a bank's providers (ListBanks): BANK_DIRECT (the
// bank's own channel), AGGREGATOR (a channel that serves several banks) or
// SIMULATOR (test environment). The field is absent when unknown; keep an
// unlisted value as it is.
const (
	BankProviderKindBankDirect = "BANK_DIRECT"
	BankProviderKindAggregator = "AGGREGATOR"
	BankProviderKindSimulator  = "SIMULATOR"
)

// How a provider is set up (providers[].onboardingMode): MANUAL (the bank's
// own application process) or API. The field is absent when unknown; keep an
// unlisted value as it is.
const (
	BankOnboardingModeManual = "MANUAL"
	BankOnboardingModeAPI    = "API"
)

// Status of one capability of a connection (capabilityStatus[].status of
// ListConnections and GetConnection). ENABLED: in use (listed in
// capabilities). DISABLED: you turned it off in the Lunixi dashboard.
// SETUP_REQUIRED: the connection's credentials or signing certificate do not
// cover it yet. BANK_DENIED: the bank refused this service. UNAVAILABLE: the
// connection's provider does not offer it. Keep an unlisted value as it is.
const (
	BankCapabilityStatusEnabled       = "ENABLED"
	BankCapabilityStatusDisabled      = "DISABLED"
	BankCapabilityStatusSetupRequired = "SETUP_REQUIRED"
	BankCapabilityStatusBankDenied    = "BANK_DENIED"
	BankCapabilityStatusUnavailable   = "UNAVAILABLE"
)

// Why a capability is not ENABLED (capabilityStatus[].reason; absent on
// ENABLED). merchant_disabled (DISABLED), credential_fields and
// signing_certificate (SETUP_REQUIRED), provider_denied (BANK_DENIED),
// not_supported_by_provider (UNAVAILABLE). Keep an unlisted value as it is.
const (
	BankCapabilityStatusReasonMerchantDisabled       = "merchant_disabled"
	BankCapabilityStatusReasonCredentialFields       = "credential_fields"
	BankCapabilityStatusReasonSigningCertificate     = "signing_certificate"
	BankCapabilityStatusReasonProviderDenied         = "provider_denied"
	BankCapabilityStatusReasonNotSupportedByProvider = "not_supported_by_provider"
)

// BankConnectionStatusReasonProviderMigrated is the statusReasonCode of a
// connection that was DISCONNECTED because its provider was changed; the
// new connection is announced by BankConnectionEventProviderChanged.
// statusReasonCode is an open set of short codes.
const BankConnectionStatusReasonProviderMigrated = "provider_migrated"

// How an account of the previous connection was matched to the new one in a
// bank_connection.provider_changed webhook (accountLinks[].matchedBy).
const (
	BankAccountLinkMatchedByIBAN          = "IBAN"
	BankAccountLinkMatchedByAccountNumber = "ACCOUNT_NUMBER"
)

// Error codes of the bank-connect endpoints (APIError.Code).
const (
	// BankConnectErrorCapabilityDisabled: 409, the capability is turned off
	// on this connection (transfer and exchange endpoints);
	// details.capability names it. It is turned on in the Lunixi dashboard.
	BankConnectErrorCapabilityDisabled = "bank_connect.capability.disabled"
	// BankConnectErrorCapabilityInUseByCollection: 409, the capability is in
	// use by a bank transfer collection on the connection's accounts
	// (details.accountIds).
	BankConnectErrorCapabilityInUseByCollection = "bank_connect.capability.in_use_by_collection"
	// BankConnectErrorProviderNotAvailable: 409, the connection's provider is
	// no longer available for this bank; change the provider in the Lunixi
	// dashboard.
	BankConnectErrorProviderNotAvailable = "bank_connect.connection.provider_not_available"
)

// Answer of RequestSync. QUEUED: the read starts now or is already waiting.
// SCHEDULED: it runs at scheduledAt.
const (
	BankSyncStatusQueued    = "QUEUED"
	BankSyncStatusScheduled = "SCHEDULED"
)

// BankConnectEventTransactionReceived: a new transaction (CREDIT or DEBIT)
// was read from one of your connected accounts. Sent once per transaction,
// for transactions first seen by a regular read after the connection became
// active; the history loaded when an account is first connected does not
// send it. The event id is the same on every redelivery: dedupe on it. Read
// the data with ParseBankAccountTransactionReceived.
const BankConnectEventTransactionReceived = "bank_account.transaction.received"

// BankConnectEventPattern is the subscription pattern of every bank-account
// event.
const BankConnectEventPattern = "bank_account.*"

// Status of an outgoing bank transfer. PENDING_OTP: started in the
// dashboard, waiting for the user's e-mail code (an API-key transfer never
// has it). SUBMITTED: approved and queued or sent to the bank. PROCESSING:
// the bank is processing it. COMPLETED: the bank completed it; it can still
// become RETURNED if the receiving bank sends it back. FAILED, RETURNED and
// CANCELED are final.
const (
	BankTransferStatusPendingOtp = "PENDING_OTP"
	BankTransferStatusSubmitted  = "SUBMITTED"
	BankTransferStatusProcessing = "PROCESSING"
	BankTransferStatusCompleted  = "COMPLETED"
	BankTransferStatusFailed     = "FAILED"
	BankTransferStatusReturned   = "RETURNED"
	BankTransferStatusCanceled   = "CANCELED"
)

// The rail the bank chose: own accounts, same bank, FAST, EFT; UNKNOWN until
// it says.
const (
	BankTransferRailInternal  = "INTERNAL"
	BankTransferRailIntrabank = "INTRABANK"
	BankTransferRailFast      = "FAST"
	BankTransferRailEft       = "EFT"
	BankTransferRailUnknown   = "UNKNOWN"
)

// When a previewed transfer arrives (Transfers.Preview): INSTANT (own
// account, same bank, FAST) or BANK_HOURS (EFT).
const (
	BankTransferArrivalInstant   = "INSTANT"
	BankTransferArrivalBankHours = "BANK_HOURS"
	BankTransferArrivalUnknown   = "UNKNOWN"
)

// The receiving bank's FAST status in a route preview; UNKNOWN means EFT is
// used (safe default).
const (
	BankFastStatusActive         = "ACTIVE"
	BankFastStatusNotParticipant = "NOT_PARTICIPANT"
	BankFastStatusOutOfService   = "OUT_OF_SERVICE"
	BankFastStatusUnknown        = "UNKNOWN"
)

// Machine codes in the notes of Transfers.Preview; they explain why a route
// was chosen. Treat an unlisted code as informational.
const (
	BankTransferPreviewNoteOwnAccountInternal                = "own_account_internal"
	BankTransferPreviewNoteOwnAccountOtherConnection         = "own_account_other_connection"
	BankTransferPreviewNoteOwnAccountCurrencyMismatch        = "own_account_currency_mismatch"
	BankTransferPreviewNoteFastLimitExceeded                 = "fast_limit_exceeded"
	BankTransferPreviewNoteFastReceiverNotParticipant        = "fast_receiver_not_participant"
	BankTransferPreviewNoteFastReceiverOutOfService          = "fast_receiver_out_of_service"
	BankTransferPreviewNoteFastParticipantsUnknown           = "fast_participants_unknown"
	BankTransferPreviewNoteFastSenderIdentityMissing         = "fast_sender_identity_missing"
	BankTransferPreviewNoteEftLargeAmountDescriptionRequired = "eft_large_amount_description_required"
)

// Where a transfer or an exchange order was started.
const (
	BankTransferInitiatedViaPanel = "PANEL"
	BankTransferInitiatedViaAPI   = "API"
)

// Status of a currency exchange order. An order is created SUBMITTED.
const (
	BankFXOrderStatusSubmitted = "SUBMITTED"
	BankFXOrderStatusCompleted = "COMPLETED"
	BankFXOrderStatusFailed    = "FAILED"
)

// Which amount of an exchange quote you fixed: SOURCE (the amount you sell)
// or TARGET (the amount you buy).
const (
	BankFXRequestedSideSource = "SOURCE"
	BankFXRequestedSideTarget = "TARGET"
)

// Transfer webhook events (product BANK_CONNECT, bank_transfer.*), one per
// transfer and type; the event id is the same on every redelivery. Read the
// data with ParseBankTransferWebhook. They are not the payment events of a
// BANK_TRANSFER payment (PaymentBankTransferEvent*, payment.bank_transfer.*).
// Exchange orders have no webhook.
const (
	// BankTransferEventCreated: a transfer was created (API: SUBMITTED;
	// dashboard: PENDING_OTP).
	BankTransferEventCreated = "bank_transfer.created"
	// BankTransferEventCompleted: the bank completed the transfer.
	BankTransferEventCompleted = "bank_transfer.completed"
	// BankTransferEventFailed: the transfer failed; failureCode says why.
	BankTransferEventFailed = "bank_transfer.failed"
	// BankTransferEventReturned: the receiving bank sent a completed
	// transfer back.
	BankTransferEventReturned = "bank_transfer.returned"
)

// BankTransferEventPattern is the subscription pattern of every transfer
// event.
const BankTransferEventPattern = "bank_transfer.*"

// Type of a POS transaction in the bank's records; the amount is positive,
// the direction comes from the type.
const (
	BankPosTransactionTypeSale            = "SALE"
	BankPosTransactionTypeInstallmentSale = "INSTALLMENT_SALE"
	BankPosTransactionTypeRefund          = "REFUND"
	BankPosTransactionTypeVoid            = "VOID"
	BankPosTransactionTypePreauthClose    = "PREAUTH_CLOSE"
	BankPosTransactionTypeBonusSale       = "BONUS_SALE"
	BankPosTransactionTypeOther           = "OTHER"
)

// Channel of a POS transaction: CARD_PRESENT, ECOMMERCE, MOTO (mail or
// telephone order) or UNKNOWN.
const (
	BankPosChannelCardPresent = "CARD_PRESENT"
	BankPosChannelEcommerce   = "ECOMMERCE"
	BankPosChannelMoto        = "MOTO"
	BankPosChannelUnknown     = "UNKNOWN"
)

// Source of a POS transaction row. DAILY: intraday (provisional).
// END_OF_DAY: the bank's final record. FORWARD: the forward value date list.
const (
	BankPosTransactionSourceDaily    = "DAILY"
	BankPosTransactionSourceEndOfDay = "END_OF_DAY"
	BankPosTransactionSourceForward  = "FORWARD"
)

// Status of a POS account or terminal. MISSING: not in the bank's latest
// list; the record is kept.
const (
	BankPosRecordStatusActive  = "ACTIVE"
	BankPosRecordStatusMissing = "MISSING"
)

// End-of-day read status of one POS account day (PosAccounts.GetDaySummary).
const (
	BankPosDayStatusPending  = "PENDING"
	BankPosDayStatusComplete = "COMPLETE"
	BankPosDayStatusFailed   = "FAILED"
)

// BankPosEventDayClosed: a POS account's day closed — the bank's end of day
// was read for the first time (once per account and day, usually after
// 01:30 the next day). Product BANK_CONNECT, same signed envelope as every
// Lunixi webhook. Read the data with ParseBankPosDayClosed.
const BankPosEventDayClosed = "bank_pos.day_closed"

// BankPosEventPattern is the subscription pattern of every POS account
// event.
const BankPosEventPattern = "bank_pos.*"

// BankConnectionEventProviderChanged: the provider of one of your bank
// connections was changed (in the Lunixi dashboard). The previous connection
// becomes DISCONNECTED (statusReasonCode provider_migrated) and a new
// connection takes its place; accountLinks pairs each previous account with
// its new account. Sent once per change; the event id is the same on every
// redelivery. Product BANK_CONNECT, same signed envelope as every Lunixi
// webhook. Read the data with ParseBankConnectionProviderChanged.
const BankConnectionEventProviderChanged = "bank_connection.provider_changed"

// BankConnectionEventPattern is the subscription pattern of every bank
// connection event.
const BankConnectionEventPattern = "bank_connection.*"

// Limits of the bank-connect lists and transfer bodies.
const (
	// BankConnectMaxLimit is the largest page (limit 1–100; the gateway's
	// default is 25).
	BankConnectMaxLimit = 100
	// BankConnectMaxAccountFilter is the most account ids one accountId
	// filter may carry.
	BankConnectMaxAccountFilter = 100
	// BankConnectBookedRangeMaxDays is the widest bookedFrom … bookedTo
	// window of one transaction request.
	BankConnectBookedRangeMaxDays = 92
	// BankTransferDescriptionMax is the longest description of a transfer or
	// an exchange order (characters).
	BankTransferDescriptionMax = 140
	// BankTransferReceiverNameMin and BankTransferReceiverNameMax bound
	// receiverName (characters).
	BankTransferReceiverNameMin = 2
	BankTransferReceiverNameMax = 140
	// BankTransferIBANMax is the longest receiverIban the gateway accepts
	// (spaces included); the service checks the TR IBAN checksum.
	BankTransferIBANMax = 42
	// BankTransferRecipientNicknameMax is the longest saved recipient
	// nickname (characters).
	BankTransferRecipientNicknameMax = 64
	// BankTransferRecipientSearchMax is the longest q of
	// TransferRecipients.List (characters).
	BankTransferRecipientSearchMax = 64
	// BankPosTransactionRangeMaxDays is the widest from … to window of one
	// POS transaction request.
	BankPosTransactionRangeMaxDays = 92
)

// bankTransferReceiverFields: the receiver of a transfer or a preview is
// exactly one of these fields.
var bankTransferReceiverFields = []string{"receiverIban", "recipientId", "receiverAccountId"}

// bankPosCardBrandPattern: the cardBrand filter of POS transactions (VISA,
// MASTERCARD, TROY, AMEX; the gateway accepts 1–16 letters).
var bankPosCardBrandPattern = regexp.MustCompile(`^[A-Za-z]{1,16}$`)

// bankTransferPaymentPurposePattern: a code from ListPurposes.
var bankTransferPaymentPurposePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

const bankConnectCursorMax = 2048

const bankConnectBase = "/api/v1/bank-connect"

// bankConnectFilters are the query filters each read accepts (the gateway
// rejects any other with 400).
var bankConnectFilters = map[string][]string{
	"listBanks":        {"limit", "cursor"},
	"listConnections":  {"limit", "cursor", "status", "bankId"},
	"listAccounts":     {"limit", "cursor", "connectionId", "bankId", "currency", "status"},
	"listBalances":     {"limit", "cursor", "accountId", "currency"},
	"listTransactions": {"limit", "cursor", "accountId", "bookedFrom", "bookedTo", "direction", "minAmountMinor", "maxAmountMinor", "canonicalType"},
}

// bankPosFilters are the query fields each POS account list accepts.
var bankPosFilters = map[string][]string{
	"listPosAccounts":     {"limit", "cursor", "connectionId"},
	"listPosTerminals":    {"limit", "cursor"},
	"listPosTransactions": {"limit", "cursor", "terminalId", "from", "to", "type", "cardBrand", "minAmountMinor", "maxAmountMinor", "provisional"},
	"listPosStatement":    {"limit", "cursor", "terminalId", "from", "to"},
}

// bankTransferRoutes is the single source of method, path, body fields,
// query fields and the Idempotency-Key rule of BankTransferClient and
// BankFXClient (the gateway runs with forbidNonWhitelisted: any other field
// is a 400). Every route is signed and needs bank-connect:transfer plus a key
// with an IP allowlist.
var bankTransferRoutes = map[string]Route{
	"listTransferPurposes": {Method: "GET", Path: bankConnectBase + "/transfer-purposes", Query: []string{"connectionId"}},
	"previewTransfer": {
		Method: "POST", Path: bankConnectBase + "/transfers/preview",
		Required: []string{"accountId", "amountMinor"},
		Optional: []string{"receiverIban", "recipientId", "receiverAccountId", "currency"},
	},
	"createTransfer": {
		Method: "POST", Path: bankConnectBase + "/transfers", IdempotencyKey: true,
		Required: []string{"accountId", "amountMinor"},
		Optional: []string{"receiverIban", "recipientId", "receiverAccountId", "receiverName", "currency", "paymentPurpose", "description", "saveRecipient"},
	},
	"listTransfers": {Method: "GET", Path: bankConnectBase + "/transfers", Query: []string{"limit", "cursor", "accountId", "status", "createdFrom", "createdTo"}},
	"getTransfer":   {Method: "GET", Path: bankConnectBase + "/transfers/:transferId"},
	"listFxRates":   {Method: "GET", Path: bankConnectBase + "/fx/rates", Query: []string{"connectionId"}},
	"createFxQuote": {
		Method: "POST", Path: bankConnectBase + "/fx/quotes",
		Required: []string{"sourceAccountId", "targetAccountId"},
		Optional: []string{"sourceAmountMinor", "targetAmountMinor"},
	},
	"createFxOrder": {
		Method: "POST", Path: bankConnectBase + "/fx/orders", IdempotencyKey: true,
		Required: []string{"quoteId"},
		Optional: []string{"description"},
	},
	"listFxOrders":           {Method: "GET", Path: bankConnectBase + "/fx/orders", Query: []string{"limit", "cursor", "status"}},
	"getFxOrder":             {Method: "GET", Path: bankConnectBase + "/fx/orders/:orderId"},
	"listTransferRecipients": {Method: "GET", Path: bankConnectBase + "/transfer-recipients", Query: []string{"limit", "cursor", "q"}},
	"createTransferRecipient": {
		Method: "POST", Path: bankConnectBase + "/transfer-recipients",
		Required: []string{"iban", "name"},
		Optional: []string{"nickname"},
	},
	"updateTransferRecipient": {
		Method: "PATCH", Path: bankConnectBase + "/transfer-recipients/:recipientId",
		Optional: []string{"name", "nickname"},
	},
	"deleteTransferRecipient": {Method: "DELETE", Path: bankConnectBase + "/transfer-recipients/:recipientId"},
}

// BankConnectFilters returns a copy of the query filters each bank-account
// read accepts (route name → filter names).
func BankConnectFilters() map[string][]string { return cloneLists(bankConnectFilters) }

// BankTransferRoutes returns a copy of the transfer and exchange route table
// (route name → Route), the same table as the other Lunixi SDKs.
func BankTransferRoutes() map[string]Route { return cloneRoutes(bankTransferRoutes) }

// BankPosFilters returns a copy of the query fields each POS account list
// accepts (route name → filter names).
func BankPosFilters() map[string][]string { return cloneLists(bankPosFilters) }

// BankTransferReceiverFields lists the receiver fields of a transfer or a
// preview; a request carries exactly one of them.
func BankTransferReceiverFields() []string { return slices.Clone(bankTransferReceiverFields) }

// BankConnectionStatuses lists the connection statuses in wire order.
func BankConnectionStatuses() []string {
	return []string{BankConnectionStatusPendingDocuments, BankConnectionStatusUnderReview, BankConnectionStatusPendingSetup, BankConnectionStatusActive, BankConnectionStatusDegraded, BankConnectionStatusSuspended, BankConnectionStatusDisconnected}
}

// BankAccountStatuses lists the account statuses in wire order.
func BankAccountStatuses() []string {
	return []string{BankAccountStatusActive, BankAccountStatusInactive}
}

// BankTransactionDirections lists the transaction directions in wire order.
func BankTransactionDirections() []string {
	return []string{BankTransactionDirectionCredit, BankTransactionDirectionDebit}
}

// BankTransactionTypes lists the canonical transaction types in wire order.
func BankTransactionTypes() []string {
	return []string{BankTransactionTypeTransferIn, BankTransactionTypeTransferOut, BankTransactionTypeInternalIn, BankTransactionTypeInternalOut, BankTransactionTypePosSettlement, BankTransactionTypePosSettlementRefund, BankTransactionTypeFee, BankTransactionTypeTax, BankTransactionTypeCashIn, BankTransactionTypeCashOut, BankTransactionTypeCard, BankTransactionTypeLoan, BankTransactionTypeFX, BankTransactionTypeInterest, BankTransactionTypeOther}
}

// BankCapabilities lists the bank and connection capabilities in wire order.
func BankCapabilities() []string {
	return []string{BankCapabilityAccountList, BankCapabilityBalance, BankCapabilityTransactions, BankCapabilityOutgoingTransfer, BankCapabilityFXExchange, BankCapabilityPosAcquiring}
}

// BankProviderKinds lists the provider kinds in wire order.
func BankProviderKinds() []string {
	return []string{BankProviderKindBankDirect, BankProviderKindAggregator, BankProviderKindSimulator}
}

// BankOnboardingModes lists the provider onboarding modes in wire order.
func BankOnboardingModes() []string {
	return []string{BankOnboardingModeManual, BankOnboardingModeAPI}
}

// BankCapabilityStatuses lists the capability statuses in wire order.
func BankCapabilityStatuses() []string {
	return []string{BankCapabilityStatusEnabled, BankCapabilityStatusDisabled, BankCapabilityStatusSetupRequired, BankCapabilityStatusBankDenied, BankCapabilityStatusUnavailable}
}

// BankCapabilityStatusReasons lists the capability status reasons in wire
// order.
func BankCapabilityStatusReasons() []string {
	return []string{BankCapabilityStatusReasonMerchantDisabled, BankCapabilityStatusReasonCredentialFields, BankCapabilityStatusReasonSigningCertificate, BankCapabilityStatusReasonProviderDenied, BankCapabilityStatusReasonNotSupportedByProvider}
}

// BankAccountLinkMatchedByValues lists the accountLinks[].matchedBy values
// in wire order.
func BankAccountLinkMatchedByValues() []string {
	return []string{BankAccountLinkMatchedByIBAN, BankAccountLinkMatchedByAccountNumber}
}

// BankTransferStatuses lists the transfer statuses in wire order.
func BankTransferStatuses() []string {
	return []string{BankTransferStatusPendingOtp, BankTransferStatusSubmitted, BankTransferStatusProcessing, BankTransferStatusCompleted, BankTransferStatusFailed, BankTransferStatusReturned, BankTransferStatusCanceled}
}

// BankTransferRails lists the transfer rails in wire order.
func BankTransferRails() []string {
	return []string{BankTransferRailInternal, BankTransferRailIntrabank, BankTransferRailFast, BankTransferRailEft, BankTransferRailUnknown}
}

// BankTransferArrivals lists the preview arrival values in wire order.
func BankTransferArrivals() []string {
	return []string{BankTransferArrivalInstant, BankTransferArrivalBankHours, BankTransferArrivalUnknown}
}

// BankFastStatuses lists the preview FAST statuses in wire order.
func BankFastStatuses() []string {
	return []string{BankFastStatusActive, BankFastStatusNotParticipant, BankFastStatusOutOfService, BankFastStatusUnknown}
}

// BankTransferPreviewNotes lists the preview note codes in wire order.
func BankTransferPreviewNotes() []string {
	return []string{BankTransferPreviewNoteOwnAccountInternal, BankTransferPreviewNoteOwnAccountOtherConnection, BankTransferPreviewNoteOwnAccountCurrencyMismatch, BankTransferPreviewNoteFastLimitExceeded, BankTransferPreviewNoteFastReceiverNotParticipant, BankTransferPreviewNoteFastReceiverOutOfService, BankTransferPreviewNoteFastParticipantsUnknown, BankTransferPreviewNoteFastSenderIdentityMissing, BankTransferPreviewNoteEftLargeAmountDescriptionRequired}
}

// BankPosTransactionTypes lists the POS transaction types in wire order.
func BankPosTransactionTypes() []string {
	return []string{BankPosTransactionTypeSale, BankPosTransactionTypeInstallmentSale, BankPosTransactionTypeRefund, BankPosTransactionTypeVoid, BankPosTransactionTypePreauthClose, BankPosTransactionTypeBonusSale, BankPosTransactionTypeOther}
}

// BankPosChannels lists the POS transaction channels in wire order.
func BankPosChannels() []string {
	return []string{BankPosChannelCardPresent, BankPosChannelEcommerce, BankPosChannelMoto, BankPosChannelUnknown}
}

// BankPosTransactionSources lists the POS transaction sources in wire order.
func BankPosTransactionSources() []string {
	return []string{BankPosTransactionSourceDaily, BankPosTransactionSourceEndOfDay, BankPosTransactionSourceForward}
}

// BankPosRecordStatuses lists the POS account and terminal statuses in wire
// order.
func BankPosRecordStatuses() []string {
	return []string{BankPosRecordStatusActive, BankPosRecordStatusMissing}
}

// BankPosDayStatuses lists the POS day statuses in wire order.
func BankPosDayStatuses() []string {
	return []string{BankPosDayStatusPending, BankPosDayStatusComplete, BankPosDayStatusFailed}
}

// BankFXOrderStatuses lists the exchange order statuses in wire order.
func BankFXOrderStatuses() []string {
	return []string{BankFXOrderStatusSubmitted, BankFXOrderStatusCompleted, BankFXOrderStatusFailed}
}

// BankConnectEventTypes lists the bank-account webhook events.
func BankConnectEventTypes() []string { return []string{BankConnectEventTransactionReceived} }

// BankTransferEventTypes lists the transfer webhook events.
func BankTransferEventTypes() []string {
	return []string{BankTransferEventCreated, BankTransferEventCompleted, BankTransferEventFailed, BankTransferEventReturned}
}

// BankPosEventTypes lists the POS account webhook events.
func BankPosEventTypes() []string { return []string{BankPosEventDayClosed} }

// BankConnectionEventTypes lists the bank connection webhook events.
func BankConnectionEventTypes() []string { return []string{BankConnectionEventProviderChanged} }

func bankConnectRoute(path string) bool {
	return path == bankConnectBase || strings.HasPrefix(path, bankConnectBase+"/")
}
