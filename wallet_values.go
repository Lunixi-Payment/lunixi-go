package lunixi

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Wallet — the merchant (server-to-server) API of the closed-loop wallet,
// /api/v1/wallet/* (product WALLET_SERVICE).

// Account type of a wallet end user.
const (
	WalletAccountTypePersonal = "PERSONAL"
	WalletAccountTypeBusiness = "BUSINESS"
)

// Status of a wallet end user.
const (
	WalletEndUserStatusActive = "ACTIVE"
	WalletEndUserStatusFrozen = "FROZEN"
	WalletEndUserStatusClosed = "CLOSED"
)

// KYC level of a wallet end user.
const (
	WalletKycLevelNone        = "NONE"
	WalletKycLevelLow         = "LOW"
	WalletKycLevelSubstantial = "SUBSTANTIAL"
	WalletKycLevelHigh        = "HIGH"
)

// Channel of a wallet one-time code (otpChannel).
const (
	WalletOtpChannelEmail = "EMAIL"
	WalletOtpChannelSMS   = "SMS"
	WalletOtpChannelPush  = "PUSH"
)

// Type of a wallet QR code. Static codes carry no amount; dynamic ones
// require it.
const (
	WalletQRTypeP2PStatic       = "P2P_STATIC"
	WalletQRTypeP2PDynamic      = "P2P_DYNAMIC"
	WalletQRTypeMerchantStatic  = "MERCHANT_STATIC"
	WalletQRTypeMerchantDynamic = "MERCHANT_DYNAMIC"
)

// Image format of WalletQR.Image.
const (
	WalletQRImageFormatSVG = "svg"
	WalletQRImageFormatPNG = "png"
)

// Target of a bulk payout item (targetType).
const (
	WalletBulkTargetTypeWallet = "WALLET"
	WalletBulkTargetTypeIBAN   = "IBAN"
)

// Status of a wallet corporate account.
const (
	WalletCorporateAccountStatusActive   = "ACTIVE"
	WalletCorporateAccountStatusArchived = "ARCHIVED"
)

// Movements a fee can be defined for: operationType of Fees.Quote (15). Card
// spending (CARD_AUTH) is charged on the authorisation.
const (
	WalletFeeOperationTypeW2WTransfer      = "W2W_TRANSFER"
	WalletFeeOperationTypeW2IBANWithdraw   = "W2IBAN_WITHDRAW"
	WalletFeeOperationTypeWithdrawBank     = "WITHDRAW_BANK"
	WalletFeeOperationTypeTopupCard        = "TOPUP_CARD"
	WalletFeeOperationTypeTopupAgent       = "TOPUP_AGENT"
	WalletFeeOperationTypePaymentBuy       = "PAYMENT_BUY"
	WalletFeeOperationTypeBillPay          = "BILL_PAY"
	WalletFeeOperationTypeCashoutATM       = "CASHOUT_ATM"
	WalletFeeOperationTypeCashoutQR        = "CASHOUT_QR"
	WalletFeeOperationTypeTopupTransfer    = "TOPUP_TRANSFER"
	WalletFeeOperationTypeBulkPayoutWallet = "BULK_PAYOUT_WALLET"
	WalletFeeOperationTypeBulkPayoutIBAN   = "BULK_PAYOUT_IBAN"
	WalletFeeOperationTypeCryptoSwap       = "CRYPTO_SWAP"
	WalletFeeOperationTypeCryptoTransfer   = "CRYPTO_TRANSFER"
	WalletFeeOperationTypeCardAuth         = "CARD_AUTH"
)

var walletFeeOperationTypes = []string{WalletFeeOperationTypeW2WTransfer, WalletFeeOperationTypeW2IBANWithdraw, WalletFeeOperationTypeWithdrawBank, WalletFeeOperationTypeTopupCard, WalletFeeOperationTypeTopupAgent, WalletFeeOperationTypePaymentBuy, WalletFeeOperationTypeBillPay, WalletFeeOperationTypeCashoutATM, WalletFeeOperationTypeCashoutQR, WalletFeeOperationTypeTopupTransfer, WalletFeeOperationTypeBulkPayoutWallet, WalletFeeOperationTypeBulkPayoutIBAN, WalletFeeOperationTypeCryptoSwap, WalletFeeOperationTypeCryptoTransfer, WalletFeeOperationTypeCardAuth}

// WalletFeeOperationTypes lists every WalletFeeOperationType value.
func WalletFeeOperationTypes() []string { return slices.Clone(walletFeeOperationTypes) }

// operationType of an operation (Operations.Get, Operations.List).
const (
	WalletOperationTypeW2WTransfer       = "W2W_TRANSFER"
	WalletOperationTypeW2IBANWithdraw    = "W2IBAN_WITHDRAW"
	WalletOperationTypeWithdrawBank      = "WITHDRAW_BANK"
	WalletOperationTypeTopupCard         = "TOPUP_CARD"
	WalletOperationTypeTopupTransfer     = "TOPUP_TRANSFER"
	WalletOperationTypeTopupAgent        = "TOPUP_AGENT"
	WalletOperationTypeTopupRefund       = "TOPUP_REFUND"
	WalletOperationTypePaymentBuy        = "PAYMENT_BUY"
	WalletOperationTypeRefundCredit      = "REFUND_CREDIT"
	WalletOperationTypeCashoutATM        = "CASHOUT_ATM"
	WalletOperationTypeCashoutQR         = "CASHOUT_QR"
	WalletOperationTypeBillPay           = "BILL_PAY"
	WalletOperationTypeCryptoSwap        = "CRYPTO_SWAP"
	WalletOperationTypeCardAuth          = "CARD_AUTH"
	WalletOperationTypeFeeGoodwillCredit = "FEE_GOODWILL_CREDIT"
)

var walletOperationTypes = []string{WalletOperationTypeW2WTransfer, WalletOperationTypeW2IBANWithdraw, WalletOperationTypeWithdrawBank, WalletOperationTypeTopupCard, WalletOperationTypeTopupTransfer, WalletOperationTypeTopupAgent, WalletOperationTypeTopupRefund, WalletOperationTypePaymentBuy, WalletOperationTypeRefundCredit, WalletOperationTypeCashoutATM, WalletOperationTypeCashoutQR, WalletOperationTypeBillPay, WalletOperationTypeCryptoSwap, WalletOperationTypeCardAuth, WalletOperationTypeFeeGoodwillCredit}

// WalletOperationTypes lists every WalletOperationType value.
func WalletOperationTypes() []string { return slices.Clone(walletOperationTypes) }

// resultKind of a fee quote and feeResultKind of an operation.
const (
	WalletFeeResultKindNoTariff  = "NO_TARIFF"
	WalletFeeResultKindTariff    = "TARIFF"
	WalletFeeResultKindOwnFee    = "OWN_FEE"
	WalletFeeResultKindDiscount  = "DISCOUNT"
	WalletFeeResultKindFree      = "FREE"
	WalletFeeResultKindAllowance = "ALLOWANCE"
)

var walletFeeResultKinds = []string{WalletFeeResultKindNoTariff, WalletFeeResultKindTariff, WalletFeeResultKindOwnFee, WalletFeeResultKindDiscount, WalletFeeResultKindFree, WalletFeeResultKindAllowance}

// WalletFeeResultKinds lists every WalletFeeResultKind value.
func WalletFeeResultKinds() []string { return slices.Clone(walletFeeResultKinds) }

// feeReason the customer portal returns (no internal rule key).
const (
	WalletFeeReasonNoFee     = "NO_FEE"
	WalletFeeReasonTariff    = "TARIFF"
	WalletFeeReasonOwnFee    = "OWN_FEE"
	WalletFeeReasonDiscount  = "DISCOUNT"
	WalletFeeReasonFree      = "FREE"
	WalletFeeReasonAllowance = "ALLOWANCE"
)

var walletFeeReasons = []string{WalletFeeReasonNoFee, WalletFeeReasonTariff, WalletFeeReasonOwnFee, WalletFeeReasonDiscount, WalletFeeReasonFree, WalletFeeReasonAllowance}

// WalletFeeReasons lists every WalletFeeReason value.
func WalletFeeReasons() []string { return slices.Clone(walletFeeReasons) }

// rail of a fee quote (IBAN transfer / bank withdrawal).
const (
	WalletFeeRailFast   = "FAST"
	WalletFeeRailEFT    = "EFT"
	WalletFeeRailHavale = "HAVALE"
)

// recipientType of a fee quote (wallet-to-wallet transfer).
const (
	WalletFeeRecipientTypePersonal = "PERSONAL"
	WalletFeeRecipientTypeBusiness = "BUSINESS"
)

// spendRegion of a card spending (CARD_AUTH) fee quote.
const (
	WalletFeeSpendRegionDomestic      = "DOMESTIC"
	WalletFeeSpendRegionInternational = "INTERNATIONAL"
)

// cardEntryMode of a card spending (CARD_AUTH) fee quote: how the card was
// used.
const (
	WalletFeeCardEntryModeContactless = "CONTACTLESS"
	WalletFeeCardEntryModeChip        = "CHIP"
	WalletFeeCardEntryModeEcommerce   = "ECOMMERCE"
	WalletFeeCardEntryModeOther       = "OTHER"
)

// clamp of a fee quote: raised to the minimum or cut to the maximum.
const (
	WalletFeeClampMin = "MIN"
	WalletFeeClampMax = "MAX"
)

// Unit of a free allowance: movements or a minor-unit amount.
const (
	WalletFeeAllowanceUnitCount  = "COUNT"
	WalletFeeAllowanceUnitAmount = "AMOUNT"
)

// Period of a free allowance.
const (
	WalletFeeAllowancePeriodDay      = "DAY"
	WalletFeeAllowancePeriodWeek     = "WEEK"
	WalletFeeAllowancePeriodMonth    = "MONTH"
	WalletFeeAllowancePeriodYear     = "YEAR"
	WalletFeeAllowancePeriodLifetime = "LIFETIME"
)

// initiationChannel of an operation: where it was started (set by the gateway).
const (
	WalletInitiationChannelApp         = "APP"
	WalletInitiationChannelAPI         = "API"
	WalletInitiationChannelPanel       = "PANEL"
	WalletInitiationChannelQRMerchant  = "QR_MERCHANT"
	WalletInitiationChannelQRP2P       = "QR_P2P"
	WalletInitiationChannelTerminal    = "TERMINAL"
	WalletInitiationChannelCPM         = "CPM"
	WalletInitiationChannelInvoice     = "INVOICE"
	WalletInitiationChannelAgent       = "AGENT"
	WalletInitiationChannelATM         = "ATM"
	WalletInitiationChannelCardNetwork = "CARD_NETWORK"
	WalletInitiationChannelBankInbound = "BANK_INBOUND"
	WalletInitiationChannelBulk        = "BULK"
	WalletInitiationChannelSystem      = "SYSTEM"
)

var walletInitiationChannels = []string{WalletInitiationChannelApp, WalletInitiationChannelAPI, WalletInitiationChannelPanel, WalletInitiationChannelQRMerchant, WalletInitiationChannelQRP2P, WalletInitiationChannelTerminal, WalletInitiationChannelCPM, WalletInitiationChannelInvoice, WalletInitiationChannelAgent, WalletInitiationChannelATM, WalletInitiationChannelCardNetwork, WalletInitiationChannelBankInbound, WalletInitiationChannelBulk, WalletInitiationChannelSystem}

// WalletInitiationChannels lists every WalletInitiationChannel value.
func WalletInitiationChannels() []string { return slices.Clone(walletInitiationChannels) }

var walletFeeRails = []string{WalletFeeRailFast, WalletFeeRailEFT, WalletFeeRailHavale}

// WalletFeeRails lists every WalletFeeRail value.
func WalletFeeRails() []string { return slices.Clone(walletFeeRails) }

var walletFeeRecipientTypes = []string{WalletFeeRecipientTypePersonal, WalletFeeRecipientTypeBusiness}

// WalletFeeRecipientTypes lists every WalletFeeRecipientType value.
func WalletFeeRecipientTypes() []string { return slices.Clone(walletFeeRecipientTypes) }

var walletFeeSpendRegions = []string{WalletFeeSpendRegionDomestic, WalletFeeSpendRegionInternational}

// WalletFeeSpendRegions lists every WalletFeeSpendRegion value.
func WalletFeeSpendRegions() []string { return slices.Clone(walletFeeSpendRegions) }

var walletFeeCardEntryModes = []string{WalletFeeCardEntryModeContactless, WalletFeeCardEntryModeChip, WalletFeeCardEntryModeEcommerce, WalletFeeCardEntryModeOther}

// WalletFeeCardEntryModes lists every WalletFeeCardEntryMode value.
func WalletFeeCardEntryModes() []string { return slices.Clone(walletFeeCardEntryModes) }

var walletFeeClamps = []string{WalletFeeClampMin, WalletFeeClampMax}

// WalletFeeClamps lists every WalletFeeClamp value.
func WalletFeeClamps() []string { return slices.Clone(walletFeeClamps) }

var walletFeeAllowanceUnits = []string{WalletFeeAllowanceUnitCount, WalletFeeAllowanceUnitAmount}

// WalletFeeAllowanceUnits lists every WalletFeeAllowanceUnit value.
func WalletFeeAllowanceUnits() []string { return slices.Clone(walletFeeAllowanceUnits) }

var walletFeeAllowancePeriods = []string{WalletFeeAllowancePeriodDay, WalletFeeAllowancePeriodWeek, WalletFeeAllowancePeriodMonth, WalletFeeAllowancePeriodYear, WalletFeeAllowancePeriodLifetime}

// WalletFeeAllowancePeriods lists every WalletFeeAllowancePeriod value.
func WalletFeeAllowancePeriods() []string { return slices.Clone(walletFeeAllowancePeriods) }

// feeStatus of a card spend (portal card movements): NONE no fee; RESERVED the
// authorisation is open, the reserved fee is shown; CHARGED the spend cleared,
// the fee taken is shown; RETURNED declined, reversed or expired — the
// reserved fee is shown and totalCharge is "0".
const (
	WalletCardFeeStatusNone     = "NONE"
	WalletCardFeeStatusReserved = "RESERVED"
	WalletCardFeeStatusCharged  = "CHARGED"
	WalletCardFeeStatusReturned = "RETURNED"
)

var walletCardFeeStatuses = []string{WalletCardFeeStatusNone, WalletCardFeeStatusReserved, WalletCardFeeStatusCharged, WalletCardFeeStatusReturned}

// WalletCardFeeStatuses lists every WalletCardFeeStatus value.
func WalletCardFeeStatuses() []string { return slices.Clone(walletCardFeeStatuses) }

// walletBulkInsufficientFundsDetailFields are the details of 422
// WALLET_BULK_INSUFFICIENT_FUNDS: minor-unit amounts in the batch currency.
var walletBulkInsufficientFundsDetailFields = []string{"requiredMinor", "availableMinor", "shortfallMinor", "amountMinor", "feeTotalMinor", "taxTotalMinor", "currency"}

// walletEndUserExistsCode is the 409 of end user create / reopen when another
// end user already has the phone or external id; walletEndUserExistsDetailFields
// are its APIError.Details keys (a CLOSED one can be reopened).
const walletEndUserExistsCode = "WALLET_ENDUSER_EXISTS"

var walletEndUserExistsDetailFields = []string{"endUserId", "status", "matchedBy"}

// WalletBulkInsufficientFundsDetailFields lists the APIError.Details keys of a
// 422 WALLET_BULK_INSUFFICIENT_FUNDS (requiredMinor = amounts + fees + taxes,
// shortfallMinor = what is missing).
func WalletBulkInsufficientFundsDetailFields() []string {
	return slices.Clone(walletBulkInsufficientFundsDetailFields)
}

// WalletFeeRefundPurposePrefix starts the paymentPurpose of a fee refund
// credit (operationType FEE_GOODWILL_CREDIT): FEE_REFUND:<movement>.
const WalletFeeRefundPurposePrefix = "FEE_REFUND:"

var walletFeeRefundMovement = regexp.MustCompile(`^[A-Z0-9_]{1,48}$`)

// WalletFeeRefundMovement returns the movement whose fee a fee refund credit
// returned (FEE_REFUND:CASHOUT_ATM → CASHOUT_ATM) and false for any other
// purpose. The credit's destinationRef is the record the fee was taken on.
func WalletFeeRefundMovement(paymentPurpose string) (string, bool) {
	value := strings.TrimSpace(paymentPurpose)
	movement, ok := strings.CutPrefix(value, WalletFeeRefundPurposePrefix)
	if !ok || !walletFeeRefundMovement.MatchString(movement) {
		return "", false
	}
	return movement, true
}

// Fee related error codes of the wallet routes.
const (
	// WalletFeeErrorValidation is 400; with a "quote expired: … re-quote
	// required" message the fee changed since the quote.
	WalletFeeErrorValidation = "WALLET_VALIDATION"
	// WalletFeeErrorQuoteInvalid is 400: the feeQuoteToken sent back was
	// altered or is not readable. Quote again.
	WalletFeeErrorQuoteInvalid = "WALLET_INTEGRITY_INVALID"
	// WalletFeeErrorBulkInsufficientFunds is 422: a bulk payout with fees whose
	// balance does not cover amounts + fees + taxes.
	WalletFeeErrorBulkInsufficientFunds = "WALLET_BULK_INSUFFICIENT_FUNDS"
	// WalletFeeErrorTopupAmountTooLow is 422: a card top-up whose fee + tax is
	// not less than the amount, so nothing would reach the wallet. The card is
	// not charged; ask for a higher amount (the fee quote flags it with
	// amountTooLow).
	WalletFeeErrorTopupAmountTooLow = "WALLET_TOPUP_AMOUNT_TOO_LOW"
	// WalletFeeErrorAllowanceExhausted: the customer's free allowance was used
	// up by another operation.
	WalletFeeErrorAllowanceExhausted = "WALLET_FEE_ALLOWANCE_EXHAUSTED"
)

var walletFeeRequoteMessage = regexp.MustCompile(`(?i)quote expired:.*re-quote required`)

// IsWalletFeeRequoteRequired reports whether an Initiate… call was refused
// because the fee shown to the customer is no longer the fee that would be
// charged (the fee changed, the feeQuoteToken expired after 10 minutes, or it
// belongs to another request). Quote again, show the new fee and ask the
// customer to confirm again; do not retry silently.
//
// APIError carries no gateway message (by design); use
// IsWalletFeeRequoteError on a returned error, which also reads the safe
// APIError.Reason the client sets for this refusal.
func IsWalletFeeRequoteRequired(code, message string) bool {
	if code == WalletFeeErrorQuoteInvalid {
		return true
	}
	return code == WalletFeeErrorValidation && walletFeeRequoteMessage.MatchString(message)
}

// WalletIdempotencyKeyMax is the longest wallet Idempotency-Key (the gateway
// accepts 1–128 characters).
const WalletIdempotencyKeyMax = 128

// walletAmountPattern: minor units as digit text ("12550" is 125.50 TRY).
var walletAmountPattern = regexp.MustCompile(`^\d{1,18}$`)

// walletAmountFields are the body fields that carry a minor-unit amount.
var walletAmountFields = []string{"amount"}

const walletQRImageAccept = "image/svg+xml, image/png, application/json"

// walletRoutes is the single description of every wallet route the SDK
// calls: method, path template, whether the gateway requires an
// Idempotency-Key, and the body / query fields the gateway DTO accepts (it
// runs with forbidNonWhitelisted, so an unknown body field is a 400).
var walletRoutes = map[string]Route{
	// Ping and programs
	"ping":                {Method: "GET", Path: "/api/v1/wallet/ping"},
	"listMyPrograms":      {Method: "GET", Path: "/api/v1/wallet/programs/me"},
	"setCollectionAnchor": {Method: "PUT", Path: "/api/v1/wallet/programs/:programId/collection-anchor", Optional: []string{"collectionEndUserId", "reason", "expectedVersion"}},

	// End users
	// customerContact {email} pins the code address of the customer session
	// (requires externalCustomerId and accountType PERSONAL). referralCode: the
	// code the customer signed up with; deviceRef: your device reference for
	// referral abuse checks.
	"createEndUser":          {Method: "POST", Path: "/api/v1/wallet/end-users", IdempotencyKey: true, Required: []string{"programId", "accountType"}, Optional: []string{"phone", "externalCustomerId", "kycRef", "kycLevelCache", "displayName", "corporateAccountId", "defaultCurrency", "customerContact", "referralCode", "deviceRef"}},
	"listEndUsers":           {Method: "GET", Path: "/api/v1/wallet/end-users", Query: []string{"programId", "accountType", "status", "corporateAccountId", "merchantCategoryState", "limit", "cursor"}},
	"getEndUserByExternalId": {Method: "GET", Path: "/api/v1/wallet/end-users/by-external/:externalCustomerId", Query: []string{"programId"}},
	"getEndUser":             {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId"},
	"freezeEndUser":          {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/freeze", IdempotencyKey: true, Optional: []string{"reason"}},
	"closeEndUser":           {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/close", IdempotencyKey: true, Optional: []string{"reason"}},
	"reopenEndUser":          {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/reopen", IdempotencyKey: true, Optional: []string{"reason", "externalCustomerId"}},
	"getBalances":            {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/balances"},
	"getKycLevel":            {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/kyc-level"},
	"updateKycLevel":         {Method: "PUT", Path: "/api/v1/wallet/end-users/:endUserId/kyc-level", IdempotencyKey: true, Required: []string{"kycLevel", "sourceRef"}, Optional: []string{"externalCustomerId", "programId", "reason", "effectiveAt", "expectedCurrentLevel"}},
	"getLimits":              {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/limits", Query: []string{"operationType", "currency"}},
	"createWallet":           {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/wallets", IdempotencyKey: true, Optional: []string{"name", "currencies"}},

	// Funding cards: the buyer and billing address as on a card top-up;
	// returnUrl https only, at most 2048, no fragment.
	"startFundingCardSetup": {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/funding-cards/setup", IdempotencyKey: true, Required: []string{"buyer", "billingAddress"}, Optional: []string{"returnUrl", "shippingAddress"}},
	"getFundingCardSetup":   {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/funding-cards/setups/:setupId"},
	"listFundingCards":      {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/funding-cards"},
	"deleteFundingCard":     {Method: "DELETE", Path: "/api/v1/wallet/end-users/:endUserId/funding-cards/:cardId"},

	// Wallets and accounts
	"createWalletAccount": {Method: "POST", Path: "/api/v1/wallet/wallets/:walletId/accounts", IdempotencyKey: true, Required: []string{"currency"}},
	"lookupWallet":        {Method: "POST", Path: "/api/v1/wallet/wallets/lookup", Optional: []string{"programId", "phone", "walletNo"}},

	// Deposits (bank transfer in)
	"listDepositInstructions":  {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/deposit-instructions"},
	"createDepositInstruction": {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/deposit-instructions", Required: []string{"walletAccountId"}, Optional: []string{"currency"}},
	"simulateInboundCredit":    {Method: "POST", Path: "/api/v1/wallet/bank-integrations/inbound-credits", Required: []string{"programId", "railId", "amount", "currency", "rawReference"}, Optional: []string{"senderName", "senderIban", "creditedIban", "receiptNumber"}},

	// Corporate accounts
	"createCorporateAccount":     {Method: "POST", Path: "/api/v1/wallet/corporate-accounts", IdempotencyKey: true, Required: []string{"programId", "code", "name", "ownerEndUserId"}, Optional: []string{"fundingCurrency"}},
	"listCorporateAccounts":      {Method: "GET", Path: "/api/v1/wallet/corporate-accounts", Query: []string{"programId", "status", "limit", "cursor"}},
	"importCorporateEmployees":   {Method: "POST", Path: "/api/v1/wallet/corporate-accounts/:corporateAccountId/employees/import", IdempotencyKey: true, Required: []string{"rows"}},
	"offboardCorporateEmployees": {Method: "POST", Path: "/api/v1/wallet/corporate-accounts/:corporateAccountId/employees/offboard", IdempotencyKey: true, Required: []string{"rows"}, Optional: []string{"reason"}},

	// Fees
	// endUserId: fee rules for this customer + a signed feeQuoteToken in the
	// answer. rail, recipientType, merchantEndUserId: context of the fee rules.
	// merchantCode (4 digits), spendRegion, cardEntryMode: card spending
	// (operationType CARD_AUTH) only; the gateway refuses them otherwise.
	"quoteFees": {Method: "POST", Path: "/api/v1/wallet/fees/quote", Required: []string{"programId", "operationType", "currency", "amount"}, Optional: []string{"at", "endUserId", "rail", "recipientType", "merchantEndUserId", "merchantCode", "spendRegion", "cardEntryMode"}},

	// Wallet-to-wallet transfers
	"quoteW2W":    {Method: "POST", Path: "/api/v1/wallet/transfers/w2w/quote", Required: []string{"endUserId", "sourceWalletAccountId", "amount", "currency"}, Optional: []string{"destinationWalletNo", "destinationPhone", "paymentPurpose"}},
	"initiateW2W": {Method: "POST", Path: "/api/v1/wallet/transfers/w2w", IdempotencyKey: true, Required: []string{"endUserId", "sourceWalletAccountId", "amount", "currency"}, Optional: []string{"destinationWalletNo", "destinationPhone", "paymentPurpose", "scheduleVersionId", "feeQuoteToken", "otpDestination", "otpChannel", "locale"}},
	"completeW2W": {Method: "POST", Path: "/api/v1/wallet/transfers/w2w/:operationId/complete", IdempotencyKey: true, Required: []string{"endUserId", "operationId", "integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},
	// Sends the code again: merchant-API transfers waiting for the code only; no key.
	"resendW2WOtp": {Method: "POST", Path: "/api/v1/wallet/transfers/w2w/:operationId/otp/resend", Required: []string{"endUserId"}, Optional: []string{"otpDestination", "locale"}},
	"cancelW2W":    {Method: "POST", Path: "/api/v1/wallet/transfers/w2w/:operationId/cancel", Required: []string{"endUserId"}},

	// Transfers to an IBAN
	"quoteW2Iban":    {Method: "POST", Path: "/api/v1/wallet/transfers/w2iban/quote", Required: []string{"endUserId", "sourceWalletAccountId", "beneficiaryName", "iban", "amount", "currency"}, Optional: []string{"bankCode", "paymentPurpose"}},
	"initiateW2Iban": {Method: "POST", Path: "/api/v1/wallet/transfers/w2iban", IdempotencyKey: true, Required: []string{"endUserId", "sourceWalletAccountId", "beneficiaryName", "iban", "amount", "currency"}, Optional: []string{"bankCode", "paymentPurpose", "scheduleVersionId", "feeQuoteToken", "otpDestination", "otpChannel", "locale"}},
	"completeW2Iban": {Method: "POST", Path: "/api/v1/wallet/transfers/w2iban/:operationId/complete", IdempotencyKey: true, Required: []string{"endUserId", "operationId", "integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},

	// Withdrawals to the end user's own bank account
	"quoteBankWithdrawal":    {Method: "POST", Path: "/api/v1/wallet/withdrawals/bank/quote", Required: []string{"endUserId", "sourceWalletAccountId", "beneficiaryName", "iban", "amount", "currency"}, Optional: []string{"bankCode", "paymentPurpose"}},
	"initiateBankWithdrawal": {Method: "POST", Path: "/api/v1/wallet/withdrawals/bank", IdempotencyKey: true, Required: []string{"endUserId", "sourceWalletAccountId", "beneficiaryName", "iban", "amount", "currency"}, Optional: []string{"bankCode", "paymentPurpose", "scheduleVersionId", "feeQuoteToken", "otpDestination", "otpChannel", "locale"}},
	"completeBankWithdrawal": {Method: "POST", Path: "/api/v1/wallet/withdrawals/bank/:operationId/complete", IdempotencyKey: true, Required: []string{"endUserId", "operationId", "integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},
	"getWithdrawal":          {Method: "GET", Path: "/api/v1/wallet/withdrawals/:operationId"},

	// Operations
	"listOperations":      {Method: "GET", Path: "/api/v1/wallet/operations", Query: []string{"endUserId", "walletAccountId", "status", "operationType", "destinationWalletAccountId", "participantWalletAccountId", "createdFrom", "createdTo", "orderRefPrefix", "idempotencyKey", "limit", "cursor"}},
	"getOperation":        {Method: "GET", Path: "/api/v1/wallet/operations/:operationId"},
	"getOperationReceipt": {Method: "GET", Path: "/api/v1/wallet/operations/:operationId/receipt"},

	// Top-ups
	"startCardTopup": {Method: "POST", Path: "/api/v1/wallet/topups/card", IdempotencyKey: true, Required: []string{"creditWalletAccountId", "amount", "currency", "buyer", "billingAddress"}, Optional: []string{"fundingMerchantId", "savedCardUserKey", "savedCardToken", "savedConsumerToken", "savedPublicCardStorageToken", "returnUrl", "shippingAddress", "paymentMethods", "fundingCardId", "endUserId", "force3D"}},
	"getTopup":       {Method: "GET", Path: "/api/v1/wallet/topups/:operationId"},
	"refundTopup":    {Method: "POST", Path: "/api/v1/wallet/topups/:operationId/refund", Required: []string{"reason", "requesterPrincipal", "approverPrincipal"}},
	"agentTopup":     {Method: "POST", Path: "/api/v1/wallet/agent-topups", IdempotencyKey: true, Required: []string{"agentId", "creditWalletAccountId", "amount", "currency"}},

	// Payments to the merchant (payment request, payment code)
	"requestPayment": {Method: "POST", Path: "/api/v1/wallet/payments/buy", IdempotencyKey: true, Required: []string{"amount", "currency", "paymentPurpose", "basketItems"}, Optional: []string{"buyerWalletNo", "buyerPhone", "orderRef", "cashierRef", "otpDestination", "otpChannel", "locale", "orderDescription", "couponCode", "pointsToUse", "priceQuoteId"}},
	// Platform payment (wallet:payment:platform): no cashierRef, no businessAccountId.
	"requestPlatformPayment": {Method: "POST", Path: "/api/v1/wallet/payments/platform/buy", IdempotencyKey: true, Required: []string{"amount", "currency", "paymentPurpose", "basketItems", "businessExternalCustomerId"}, Optional: []string{"buyerWalletNo", "buyerPhone", "buyerExternalCustomerId", "orderRef", "otpDestination", "otpChannel", "locale", "orderDescription", "couponCode", "pointsToUse", "priceQuoteId"}},
	// Coupon / points preview at payment: reserves nothing; fees and tax are not part of it.
	"quotePaymentDiscount": {Method: "POST", Path: "/api/v1/wallet/payments/quote", Required: []string{"amount", "currency"}, Optional: []string{"buyerWalletNo", "buyerPhone", "couponCode", "pointsToUse"}},
	// Instant discount at the till (INSTANT campaigns): the basket rules of
	// requestPayment; no businessAccountId; the payment code is only read.
	// quoteId (2 minutes, single use) goes back as priceQuoteId.
	"priceBasket":           {Method: "POST", Path: "/api/v1/wallet/baskets/price", Required: []string{"amount", "currency", "basketItems"}, Optional: []string{"buyerWalletNo", "buyerPhone", "paymentCode", "orderDescription"}},
	"approvePayment":        {Method: "POST", Path: "/api/v1/wallet/payments/:operationId/approve", IdempotencyKey: true, Required: []string{"buyerEndUserId", "integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},
	"collectByCode":         {Method: "POST", Path: "/api/v1/wallet/collect", IdempotencyKey: true, Required: []string{"code", "amount", "currency", "basketItems"}, Optional: []string{"orderRef", "paymentPurpose", "locale", "orderDescription", "couponCode", "priceQuoteId"}},
	"getPayment":            {Method: "GET", Path: "/api/v1/wallet/payments/:operationId"},
	"refundPayment":         {Method: "POST", Path: "/api/v1/wallet/payments/:operationId/refund", IdempotencyKey: true, Optional: []string{"amount", "currency", "orderRef", "reason", "items"}},
	"getBusinessCommission": {Method: "GET", Path: "/api/v1/wallet/business-accounts/:businessAccountId/commission"},

	// QR codes
	"createQr":   {Method: "POST", Path: "/api/v1/wallet/qr", IdempotencyKey: true, Required: []string{"qrType", "currency"}, Optional: []string{"targetEndUserId", "targetExternalCustomerId", "programId", "amount", "expiresInSeconds", "metadata", "basketItems", "orderDescription"}},
	"listQr":     {Method: "GET", Path: "/api/v1/wallet/qr", Query: []string{"programId", "qrType", "status", "targetEndUserId", "limit", "cursor"}},
	"getQr":      {Method: "GET", Path: "/api/v1/wallet/qr/:qrId"},
	"getQrImage": {Method: "GET", Path: "/api/v1/wallet/qr/:qrId/image", Query: []string{"format", "scale"}, Binary: true},
	"revokeQr":   {Method: "POST", Path: "/api/v1/wallet/qr/:qrId/revoke"},
	"parseQr":    {Method: "POST", Path: "/api/v1/wallet/qr/parse", Required: []string{"payload"}},

	// Bulk payouts
	"createBulkPayout":      {Method: "POST", Path: "/api/v1/wallet/bulk-payouts", IdempotencyKey: true, Required: []string{"programId", "sourceWalletAccountId", "currency", "items"}, Optional: []string{"reason"}},
	"listBulkPayouts":       {Method: "GET", Path: "/api/v1/wallet/bulk-payouts", Query: []string{"programId", "status", "limit"}},
	"getBulkPayout":         {Method: "GET", Path: "/api/v1/wallet/bulk-payouts/:batchId"},
	"listBulkPayoutItems":   {Method: "GET", Path: "/api/v1/wallet/bulk-payouts/:batchId/items", Query: []string{"status", "limit"}},
	"submitBulkPayout":      {Method: "POST", Path: "/api/v1/wallet/bulk-payouts/:batchId/submit"},
	"approveBulkPayout":     {Method: "POST", Path: "/api/v1/wallet/bulk-payouts/:batchId/approve", Required: []string{"approve"}, Optional: []string{"reason"}},
	"rejectBulkPayout":      {Method: "POST", Path: "/api/v1/wallet/bulk-payouts/:batchId/reject", Optional: []string{"reason"}},
	"processBulkPayout":     {Method: "POST", Path: "/api/v1/wallet/bulk-payouts/:batchId/process"},
	"retryFailedBulkPayout": {Method: "POST", Path: "/api/v1/wallet/bulk-payouts/:batchId/retry-failed"},

	// Event rewards (reads and event reports).
	"listRewardEventTypes":     {Method: "GET", Path: "/api/v1/wallet/reward-event-types", Query: []string{"programId", "status"}},
	"submitRewardEvent":        {Method: "POST", Path: "/api/v1/wallet/reward-events", Required: []string{"programId", "eventTypeCode", "eventId", "endUserId", "occurredAt"}, Optional: []string{"attributes", "triggeringOperationId", "deviceRef", "attestation"}},
	"dryRunRewardEvent":        {Method: "POST", Path: "/api/v1/wallet/reward-events/dry-run", Required: []string{"programId", "eventTypeCode", "eventId", "endUserId", "occurredAt"}, Optional: []string{"attributes", "triggeringOperationId", "deviceRef", "attestation"}},
	"attestRewardEvent":        {Method: "POST", Path: "/api/v1/wallet/reward-events/:rewardEventId/attestation", Required: []string{"attestation"}},
	"listRewardEvents":         {Method: "GET", Path: "/api/v1/wallet/reward-events", Query: []string{"programId", "endUserId", "status", "eventTypeCode", "limit"}},
	"getRewardEvent":           {Method: "GET", Path: "/api/v1/wallet/reward-events/:rewardEventId"},
	"cancelRewardEvent":        {Method: "POST", Path: "/api/v1/wallet/reward-events/:rewardEventId/cancel", Optional: []string{"reason"}},
	"listRewardAwards":         {Method: "GET", Path: "/api/v1/wallet/reward-awards", Query: []string{"campaignId", "status", "endUserId", "beneficiaryRole", "limit"}},
	"listRewardGrants":         {Method: "GET", Path: "/api/v1/wallet/reward-grants", Query: []string{"campaignId", "endUserId", "status", "sourceKind", "limit"}},
	"exportRewardGrants":       {Method: "GET", Path: "/api/v1/wallet/reward-grants/export", Query: []string{"from", "to", "campaignId", "limit", "cursor"}},
	"getEarnOpportunities":     {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/earn-opportunities", Query: []string{"programId", "language", "merchantId"}, RequiredQuery: []string{"programId"}},
	"listEndUserRewardHistory": {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/reward-history", Query: []string{"language", "limit", "cursor", "kinds"}},

	// Promo credit, granted from a campaign budget.
	"grantPromoCredit":   {Method: "POST", Path: "/api/v1/wallet/promo-credits", IdempotencyKey: true, Required: []string{"programId", "campaignId", "endUserId", "amountMinor", "reasonCode", "externalRef"}, Optional: []string{"reasonText"}},
	"listPromoCredits":   {Method: "GET", Path: "/api/v1/wallet/promo-credits", Query: []string{"campaignId", "endUserId", "status", "limit"}},
	"reversePromoCredit": {Method: "POST", Path: "/api/v1/wallet/promo-credits/:promoCreditId/reverse", Optional: []string{"reason"}},

	// Unified reward ledger: every reward type in one stream; types comma-separated.
	"exportRewardLedger": {Method: "GET", Path: "/api/v1/wallet/reward-ledger/export", Query: []string{"from", "to", "campaignId", "endUserId", "types", "limit", "cursor"}},

	// Customer groups (segments): lists, members, bulk add / remove on a manual group.
	"listSegments":         {Method: "GET", Path: "/api/v1/wallet/segments", Query: []string{"programId"}},
	"listSegmentMembers":   {Method: "GET", Path: "/api/v1/wallet/segments/:segmentId/members", Query: []string{"limit", "cursor"}},
	"addSegmentMembers":    {Method: "POST", Path: "/api/v1/wallet/segments/:segmentId/members", IdempotencyKey: true, Required: []string{"endUserIds", "reason"}},
	"removeSegmentMembers": {Method: "POST", Path: "/api/v1/wallet/segments/:segmentId/members/remove", IdempotencyKey: true, Required: []string{"endUserIds", "reason"}},

	// Loyalty: summary (points, expiring points, tier, badges), points ledger, redeem.
	"getLoyaltySummary":   {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/loyalty", Query: []string{"loyaltyProgramId", "expiringWithinDays"}},
	"listLoyaltyLedger":   {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/loyalty/ledger", Query: []string{"loyaltyProgramId", "limit", "cursor"}},
	"redeemLoyaltyPoints": {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/loyalty/redeem", IdempotencyKey: true, Required: []string{"loyaltyProgramId", "walletAccountId", "points"}},

	// Referrals (invite and earn).
	"getOrCreateReferralCode": {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/referral-code"},
	"setCustomReferralCode":   {Method: "PUT", Path: "/api/v1/wallet/end-users/:endUserId/referral-code", Required: []string{"referralCode"}, Optional: []string{"campaignId"}},
	"getEndUserReferral":      {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/referral", Query: []string{"language"}},
	"createReferralInvite":    {Method: "POST", Path: "/api/v1/wallet/end-users/:endUserId/referral-invites", Required: []string{"phone"}, Optional: []string{"sendSms", "language"}},
	"listReferralInvites":     {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/referral-invites", Query: []string{"limit"}},
	"validateReferralCode":    {Method: "GET", Path: "/api/v1/wallet/referral-codes/:code", Query: []string{"programId", "language"}, RequiredQuery: []string{"programId"}},
	"attachReferral":          {Method: "POST", Path: "/api/v1/wallet/referrals/attach", Required: []string{"refereeEndUserId"}, Optional: []string{"referralCode", "referrerEndUserId", "deviceRef"}},
	"getReferralFunnel":       {Method: "GET", Path: "/api/v1/wallet/referrals/funnel", Query: []string{"programId", "campaignId", "from", "to"}},
	"listTopReferrers":        {Method: "GET", Path: "/api/v1/wallet/referrals/top-referrers", Query: []string{"programId", "campaignId", "from", "to", "limit"}, RequiredQuery: []string{"programId"}},
	"listReferrals":           {Method: "GET", Path: "/api/v1/wallet/referrals", Query: []string{"programId", "campaignId", "status", "reason", "referrerEndUserId", "refereeEndUserId", "from", "to", "cursor", "limit"}},
	"getReferral":             {Method: "GET", Path: "/api/v1/wallet/referrals/:referralId"},

	// Coupons.
	"redeemCoupon": {Method: "POST", Path: "/api/v1/wallet/coupons/redeem", IdempotencyKey: true, Required: []string{"programId", "endUserId"}, Optional: []string{"couponCode", "qrPayload", "channel", "requestRef"}},
	// "Get the code" (wallet:reward:event): the same requestRef returns the same code.
	"claimCouponCode":       {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/claim-code", Required: []string{"programId", "endUserId"}, Optional: []string{"requestRef", "language"}},
	"listEndUserCoupons":    {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/coupons", Query: []string{"programId", "language"}, RequiredQuery: []string{"programId"}},
	"createCouponCode":      {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/coupon-codes", Required: []string{"code"}, Optional: []string{"maxRedemptions", "validFrom", "validUntil"}},
	"generateCouponCodes":   {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/coupon-codes/generate", IdempotencyKey: true, Required: []string{"count"}, Optional: []string{"length", "prefix", "validFrom", "validUntil"}},
	"listCouponCodes":       {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/coupon-codes", Query: []string{"status", "batchId", "beforeId", "limit"}},
	"setCouponCodeStatus":   {Method: "POST", Path: "/api/v1/wallet/coupon-codes/:couponCodeId/status", Required: []string{"status"}},
	"getCouponCodeQr":       {Method: "GET", Path: "/api/v1/wallet/coupon-codes/:couponCodeId/qr"},
	"listCouponRedemptions": {Method: "GET", Path: "/api/v1/wallet/coupon-redemptions", Query: []string{"campaignId", "endUserId", "status", "limit", "channel"}},
	// Partner coupons (wallet:coupon:partner, a key bound to the partner in the panel).
	"verifyPartnerCoupon": {Method: "POST", Path: "/api/v1/wallet/coupons/partner/verify", Required: []string{"programId", "couponCode"}},
	"redeemPartnerCoupon": {Method: "POST", Path: "/api/v1/wallet/coupons/partner/redeem", IdempotencyKey: true, Required: []string{"programId", "couponCode"}, Optional: []string{"partnerReference"}},

	// Quests.
	"listEndUserQuests": {Method: "GET", Path: "/api/v1/wallet/end-users/:endUserId/quests", Query: []string{"programId", "language"}, RequiredQuery: []string{"programId"}},
	"listQuestProgress": {Method: "GET", Path: "/api/v1/wallet/quest-progress", Query: []string{"campaignId", "endUserId", "status", "limit"}},

	// Leaderboards.
	"getLeaderboard":           {Method: "GET", Path: "/api/v1/wallet/leaderboards/:campaignId", Query: []string{"periodId", "endUserId"}},
	"listLeaderboardPeriods":   {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/leaderboard-periods", Query: []string{"limit"}},
	"listLeaderboardStandings": {Method: "GET", Path: "/api/v1/wallet/leaderboard-periods/:periodId/standings", Query: []string{"afterRank", "limit"}},

	// Campaigns through the API (permission wallet:campaign:api). Approval
	// stays in the panel (four eyes); a business-funded budget is confirmed
	// with the business's one-time code.
	"listCampaignTemplates":               {Method: "GET", Path: "/api/v1/wallet/campaign-templates"},
	"createCampaignFromTemplate":          {Method: "POST", Path: "/api/v1/wallet/campaign-templates/campaigns", Required: []string{"templateKey", "programId", "name", "asset", "rewardQuantity"}, Optional: []string{"eventTypeCode", "minAmountMinor", "rewardType", "rewardOptions", "payerType", "payerAccountRef", "totalBudgetMinor", "startsAt", "endsAt", "displayMetadata", "refereeRewardQuantity", "bonusQuantity", "tierEveryN", "basketMatch", "rewardBasketMatch"}},
	"listCampaigns":                       {Method: "GET", Path: "/api/v1/wallet/campaigns", Query: []string{"programId", "kind", "merchantId"}},
	"createCampaign":                      {Method: "POST", Path: "/api/v1/wallet/campaigns", Required: []string{"programId", "name", "asset"}, Optional: []string{"payerType", "payerAccountRef", "accrualTiming", "accrualDelayDays", "startsAt", "endsAt", "stackable", "priority", "exclusiveGroup", "perOperationCapMinor", "minTransactionAmountMinor", "totalBudgetMinor", "perUserCapMinor", "displayMetadata", "ruleSet", "calculatorType", "calculatorParams", "kind", "rewardForm", "rewardTransferable", "rewardExpiryDays", "rewardConfig", "rewardLimits", "reviewTimeoutHours", "reviewTimeoutAction", "budgetAlertPercent", "paidRewardOnReversal", "rewardType", "rewardOptions", "variants", "ownerMerchantId", "rewardSpendScope", "applyMode", "redemptionChannel", "partnerName"}},
	"getCampaign":                         {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId"},
	"copyCampaign":                        {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/copy", Optional: []string{"name", "startsAt", "endsAt"}},
	"createCampaignVersion":               {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/versions", Optional: []string{"ruleSet", "calculatorType", "calculatorParams", "rewardConfig", "rewardSpendScope", "applyMode"}},
	"updateCampaignVersion":               {Method: "PATCH", Path: "/api/v1/wallet/campaign-versions/:versionId", Optional: []string{"ruleSet", "calculatorType", "calculatorParams", "rewardConfig", "rewardSpendScope", "applyMode"}},
	"submitCampaignVersion":               {Method: "POST", Path: "/api/v1/wallet/campaign-versions/:versionId/submit"},
	"setCampaignStatus":                   {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/status", Required: []string{"targetStatus"}},
	"resumeCampaign":                      {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/resume"},
	"updateCampaignDisplay":               {Method: "PUT", Path: "/api/v1/wallet/campaigns/:campaignId/display", Required: []string{"displayMetadata"}},
	"updateCampaignEngagementSettings":    {Method: "PUT", Path: "/api/v1/wallet/campaigns/:campaignId/engagement-settings", Optional: []string{"rewardType", "rewardOptions", "variants"}},
	"updateCampaignCouponPaymentSettings": {Method: "PUT", Path: "/api/v1/wallet/campaigns/:campaignId/coupon-payment", Required: []string{"usableAtPayment"}, Optional: []string{"minPaymentAmountMinor"}},
	"requestSponsorActivation":            {Method: "POST", Path: "/api/v1/wallet/campaign-versions/:versionId/sponsor-activation"},
	"resendSponsorCode":                   {Method: "POST", Path: "/api/v1/wallet/sponsor-requests/:requestId/resend"},
	"confirmSponsorCode":                  {Method: "POST", Path: "/api/v1/wallet/sponsor-requests/:requestId/confirm", Required: []string{"code"}},
	"cancelSponsorRequest":                {Method: "POST", Path: "/api/v1/wallet/sponsor-requests/:requestId/cancel"},
	"getSponsorBudget":                    {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/sponsor-budget"},
	"increaseSponsorBudget":               {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/sponsor-budget/increase", Required: []string{"newTotalBudgetMinor"}},
	"decreaseSponsorBudget":               {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/sponsor-budget/decrease", Required: []string{"newTotalBudgetMinor"}},
	"getCampaignEngagementReport":         {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/engagement-report", Query: []string{"from", "to"}},

	// Budget change of a live campaign you fund yourself (not business-funded);
	// another person approves it in the panel.
	"requestCampaignBudgetChange": {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/budget-changes", Required: []string{"newBudgetMinor", "reason"}},
	"listCampaignBudgetChanges":   {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/budget-changes", Query: []string{"status", "limit"}},

	// Campaign announcement: sent once when the campaign first goes live;
	// changeable only before that.
	"getCampaignAnnouncement":     {Method: "GET", Path: "/api/v1/wallet/campaigns/:campaignId/announcement"},
	"setCampaignAnnouncement":     {Method: "PUT", Path: "/api/v1/wallet/campaigns/:campaignId/announcement", Required: []string{"channels", "audience", "title", "body"}, Optional: []string{"segmentId", "sendAt"}},
	"removeCampaignAnnouncement":  {Method: "DELETE", Path: "/api/v1/wallet/campaigns/:campaignId/announcement"},
	"previewCampaignAnnouncement": {Method: "POST", Path: "/api/v1/wallet/campaigns/:campaignId/announcement/preview", Required: []string{"channels", "audience", "title", "body"}, Optional: []string{"segmentId", "sendAt"}},

	// Top-up by open banking / request-to-pay / shopping loan (method); the
	// loan steps follow the operation the method top-up returned.
	"getProgramTopupMethods":      {Method: "GET", Path: "/api/v1/wallet/programs/:programId/topup-methods"},
	"listMethodTopupBanks":        {Method: "GET", Path: "/api/v1/wallet/topups/method/banks", Query: []string{"programId", "method"}, RequiredQuery: []string{"programId", "method"}},
	"startMethodTopup":            {Method: "POST", Path: "/api/v1/wallet/topups/method", IdempotencyKey: true, Required: []string{"method", "creditWalletAccountId", "amount", "currency"}, Optional: []string{"returnUrl", "bankCode", "iban", "accountHolderName", "buyer", "billingAddress", "shippingAddress"}},
	"startLoanTopupVerification":  {Method: "POST", Path: "/api/v1/wallet/topups/:operationId/loan/verification", Required: []string{"identityNumber", "birthDate", "phone"}},
	"resendLoanTopupVerification": {Method: "POST", Path: "/api/v1/wallet/topups/:operationId/loan/verification/resend"},
	"getLoanTopupOffers":          {Method: "POST", Path: "/api/v1/wallet/topups/:operationId/loan/offers", Required: []string{"verificationId", "code"}},
	"startLoanTopupOffer":         {Method: "POST", Path: "/api/v1/wallet/topups/:operationId/loan/start", IdempotencyKey: true, Required: []string{"offerId"}, Optional: []string{"consent"}},

	// Merchant-vouched customer session (permission
	// wallet:customer-session:create). No end-user id, identity id, tenant,
	// channel or shop name in the body (400). password on start: required
	// when the customer is ACTIVE (signing in again, or an enrollment
	// answered LINKED_EXISTING); refused while PENDING_ACTIVATION.
	// newPassword on complete: required on first activation
	// (passwordSetupRequired in the start answer).
	"startCustomerSession":    {Method: "POST", Path: "/api/v1/wallet/customer-sessions", IdempotencyKey: true, Required: []string{"programId", "externalCustomerId", "clientInstanceId", "clientLabel", "locale"}, Optional: []string{"password"}},
	"resendCustomerSession":   {Method: "POST", Path: "/api/v1/wallet/customer-sessions/resend", OptionalIdempotencyKey: true, Required: []string{"programId", "externalCustomerId", "clientInstanceId", "challengeId"}, Optional: []string{"locale"}},
	"completeCustomerSession": {Method: "POST", Path: "/api/v1/wallet/customer-sessions/complete", OptionalIdempotencyKey: true, Required: []string{"programId", "externalCustomerId", "clientInstanceId", "challengeId", "code"}, Optional: []string{"newPassword", "locale"}},
	"refreshCustomerSession":  {Method: "POST", Path: "/api/v1/wallet/customer-sessions/refresh", Required: []string{"refreshToken"}},
	"revokeCustomerSession":   {Method: "DELETE", Path: "/api/v1/wallet/customer-sessions", Query: []string{"programId", "externalCustomerId", "clientInstanceId", "reason"}, RequiredQuery: []string{"programId", "externalCustomerId", "clientInstanceId"}},
}

// Reason of a customer session revoke (WalletCustomerSessions.Revoke).
const (
	WalletCustomerSessionRevokeReasonUserDeleted        = "USER_DELETED"
	WalletCustomerSessionRevokeReasonWalletDetached     = "WALLET_DETACHED"
	WalletCustomerSessionRevokeReasonCredentialsChanged = "CREDENTIALS_CHANGED"
)

// Where the customer session code was sent (deliveryChannel; information
// only, the merchant does not choose it).
const (
	WalletCustomerSessionDeliveryChannelEmail = "EMAIL"
	WalletCustomerSessionDeliveryChannelSMS   = "SMS"
)

// otpPurpose of a customer session start: MERCHANT_LOGIN is the first
// activation; LOGIN and DEVICE_VERIFY an active customer signing in again.
const (
	WalletCustomerSessionOtpPurposeMerchantLogin = "MERCHANT_LOGIN"
	WalletCustomerSessionOtpPurposeLogin         = "LOGIN"
	WalletCustomerSessionOtpPurposeDeviceVerify  = "DEVICE_VERIFY"
)

// enrollment.status of a create-end-user answer that carried
// customerContact.
const (
	WalletCustomerEnrollmentStatusCreated         = "CREATED"
	WalletCustomerEnrollmentStatusAlreadyEnrolled = "ALREADY_ENROLLED"
	WalletCustomerEnrollmentStatusLinkedExisting  = "LINKED_EXISTING"
)

// enrollment.identityStatus of a create-end-user answer.
const (
	WalletCustomerIdentityStatusPendingActivation = "PENDING_ACTIVATION"
	WalletCustomerIdentityStatusActive            = "ACTIVE"
)

// enrollment.attachStatus of a create-end-user answer.
const (
	WalletCustomerAttachStatusAttached        = "ATTACHED"
	WalletCustomerAttachStatusAlreadyAttached = "ALREADY_ATTACHED"
)

// Error codes of the customer session routes and of the portal calls made
// with its tokens: only the codes the gateway returns. A missing key
// permission is always 403 auth.permission.forbidden on these routes, never
// WALLET_INSUFFICIENT_SCOPE.
const (
	WalletCustomerSessionCodePermissionForbidden = "auth.permission.forbidden"
	WalletCustomerSessionCodeRateLimitExceeded   = "RATE_LIMIT_EXCEEDED"
	// Wallet side
	WalletCustomerSessionCodeNotFound              = "WALLET_NOT_FOUND"
	WalletCustomerSessionCodeContactPinned         = "WALLET_CUSTOMER_CONTACT_PINNED"
	WalletCustomerSessionCodeContactConflict       = "WALLET_CUSTOMER_CONTACT_CONFLICT"
	WalletCustomerSessionCodeEndUserAttachMismatch = "WALLET_ENDUSER_ATTACH_MISMATCH"
	WalletCustomerSessionCodeAttachUnconfirmed     = "WALLET_CUSTOMER_ATTACH_UNCONFIRMED"
	WalletCustomerSessionCodeNotEnrolled           = "WALLET_CUSTOMER_NOT_ENROLLED"
	WalletCustomerSessionCodeStateInvalid          = "WALLET_STATE_INVALID"
	WalletCustomerSessionCodeStoreNameUnavailable  = "WALLET_STORE_NAME_UNAVAILABLE"
	WalletCustomerSessionCodeSessionNotIssued      = "WALLET_CUSTOMER_SESSION_NOT_ISSUED"
	WalletCustomerSessionCodeRevokeIncomplete      = "WALLET_CUSTOMER_REVOKE_INCOMPLETE"
	// Session tokens (refresh and portal)
	WalletCustomerSessionCodeSessionBindingMismatch = "AUTH_SESSION_BINDING_MISMATCH"
	WalletCustomerSessionCodeSessionBindingRequired = "AUTH_SESSION_BINDING_REQUIRED"
	WalletCustomerSessionCodeRefreshReused          = "AUTH_REFRESH_REUSED"
	WalletCustomerSessionCodeRefreshInvalid         = "AUTH_REFRESH_INVALID"
	WalletCustomerSessionCodeRefreshInProgress      = "AUTH_REFRESH_IN_PROGRESS"
	WalletCustomerSessionCodeSessionExpired         = "AUTH_SESSION_EXPIRED"
	WalletCustomerSessionCodeCustomerSessionInvalid = "AUTH_CUSTOMER_SESSION_INVALID"
	WalletCustomerSessionCodeCustomerReauthRequired = "AUTH_CUSTOMER_REAUTH_REQUIRED"
	WalletCustomerSessionCodeDeviceReverifyRequired = "AUTH_DEVICE_REVERIFY_REQUIRED"
	// Customer authentication
	WalletCustomerSessionCodeMerchantSessionInputInvalid        = "AUTH_MERCHANT_SESSION_INPUT_INVALID"
	WalletCustomerSessionCodeMerchantSessionUnavailable         = "AUTH_MERCHANT_SESSION_UNAVAILABLE"
	WalletCustomerSessionCodeMerchantSessionRateLimited         = "AUTH_MERCHANT_SESSION_RATE_LIMITED"
	WalletCustomerSessionCodeMerchantSessionPasswordNotExpected = "AUTH_MERCHANT_SESSION_PASSWORD_NOT_EXPECTED"
	WalletCustomerSessionCodeMerchantRevokeReasonInvalid        = "AUTH_MERCHANT_REVOKE_REASON_INVALID"
	WalletCustomerSessionCodeCustomerPhoneInvalid               = "AUTH_CUSTOMER_PHONE_INVALID"
	WalletCustomerSessionCodeCustomerEmailRequired              = "AUTH_CUSTOMER_EMAIL_REQUIRED"
	WalletCustomerSessionCodeCustomerPasswordRequired           = "AUTH_CUSTOMER_PASSWORD_REQUIRED"
	WalletCustomerSessionCodeCustomerPasswordExpired            = "AUTH_CUSTOMER_PASSWORD_EXPIRED"
	WalletCustomerSessionCodeCustomerOtpDestinationNotVerified  = "AUTH_CUSTOMER_OTP_DESTINATION_NOT_VERIFIED"
	WalletCustomerSessionCodeInvalidCredentials                 = "AUTH_INVALID_CREDENTIALS"
	WalletCustomerSessionCodeCredentialBindingMismatch          = "AUTH_CREDENTIAL_BINDING_MISMATCH"
	WalletCustomerSessionCodeAccountNotActive                   = "AUTH_ACCOUNT_NOT_ACTIVE"
	WalletCustomerSessionCodeAccountLocked                      = "AUTH_ACCOUNT_LOCKED"
	WalletCustomerSessionCodeContactSyncPending                 = "AUTH_CONTACT_SYNC_PENDING"
	WalletCustomerSessionCodeOtpInvalid                         = "AUTH_OTP_INVALID"
	WalletCustomerSessionCodeOtpInvalidInput                    = "AUTH_OTP_INVALID_INPUT"
	WalletCustomerSessionCodeOtpVerifyFailed                    = "AUTH_OTP_VERIFY_FAILED"
	WalletCustomerSessionCodeOtpExpired                         = "AUTH_OTP_EXPIRED"
	WalletCustomerSessionCodeOtpNotPending                      = "AUTH_OTP_NOT_PENDING"
	WalletCustomerSessionCodeOtpFreshStartRequired              = "AUTH_OTP_FRESH_START_REQUIRED"
	WalletCustomerSessionCodeOtpResendThrottled                 = "AUTH_OTP_RESEND_THROTTLED"
	WalletCustomerSessionCodeOtpAccountLocked                   = "AUTH_OTP_ACCOUNT_LOCKED"
	WalletCustomerSessionCodeOtpAccountUnavailable              = "AUTH_OTP_ACCOUNT_UNAVAILABLE"
	WalletCustomerSessionCodeOtpDeviceUnavailable               = "AUTH_OTP_DEVICE_UNAVAILABLE"
	WalletCustomerSessionCodeOtpChannelUnavailable              = "AUTH_OTP_CHANNEL_UNAVAILABLE"
	WalletCustomerSessionCodeServiceUnavailable                 = "AUTH_SERVICE_UNAVAILABLE"
	WalletCustomerSessionCodeInternalError                      = "AUTH_INTERNAL_ERROR"
	// 502: the auth service answered a code outside the contract (customer
	// session routes only; no details). Not retried by the SDK; send the
	// unchanged request again later.
	WalletCustomerSessionCodeUpstreamError = "AUTH_UPSTREAM_ERROR"
	// Phone verification (portal me/phone-verification/*)
	WalletCustomerSessionCodeContactChangeInProgress         = "AUTH_CONTACT_CHANGE_IN_PROGRESS"
	WalletCustomerSessionCodeCustomerIdentityNotFound        = "AUTH_CUSTOMER_IDENTITY_NOT_FOUND"
	WalletCustomerSessionCodePhoneVerificationBindingInvalid = "AUTH_CUSTOMER_PHONE_VERIFICATION_BINDING_INVALID"
	WalletCustomerSessionCodePhoneVerificationRejected       = "AUTH_CUSTOMER_PHONE_VERIFICATION_REJECTED"
	WalletCustomerSessionCodePhoneVerificationUnavailable    = "AUTH_CUSTOMER_PHONE_VERIFICATION_UNAVAILABLE"
)

// walletCustomerPasswordPolicyCodes are the 422 password policy refusals of
// a customer session complete (newPassword). The code is not consumed: ask
// for another password and complete again with the same code.
var walletCustomerPasswordPolicyCodes = []string{
	"AUTH_CUSTOMER_PASSWORD_TOO_SHORT",
	"AUTH_CUSTOMER_PASSWORD_TOO_LONG",
	"AUTH_CUSTOMER_PASSWORD_SEQUENTIAL",
	"AUTH_CUSTOMER_PASSWORD_REPEATED",
	"AUTH_CUSTOMER_PASSWORD_DATE_PATTERN",
	"AUTH_CUSTOMER_PASSWORD_CONTAINS_PHONE",
	"AUTH_CUSTOMER_PASSWORD_TOO_COMMON",
	"AUTH_CUSTOMER_PASSWORD_INVALID",
	"AUTH_CUSTOMER_PASSWORD_REUSED",
}

// Field formats of the customer session routes, checked before sending.
const (
	// WalletClientInstanceIDPattern: the plugin installation id (one per
	// installation, stable); the customer's MERCHANT device is derived from
	// it.
	WalletClientInstanceIDPattern = `^[A-Za-z0-9][A-Za-z0-9._:-]{7,127}$`
	// WalletClientLabelPattern: the device name the customer sees ("Mağaza:
	// example.com"), 2–64 characters, starting with a letter or digit, no
	// < > { } " and no line break (trimmed before the check). It is not a
	// trust source; the shop name in the message is your registered
	// organization name.
	WalletClientLabelPattern = `^[\p{L}\p{N}][^<>{}"\r\n\x00-\x1f\x7f]{1,63}$`
	// WalletLocalePattern: the language of the code message.
	WalletLocalePattern = `^[a-z]{2,3}(-[A-Za-z]{2,4})?$`
	// WalletSessionCodePattern: the code the customer received, as text.
	WalletSessionCodePattern = `^\d{4,10}$`
	// WalletCustomerContactEmailMax is the longest customerContact.email.
	WalletCustomerContactEmailMax = 160
)

var (
	walletUUIDPattern           = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	walletClientInstanceIDRegex = regexp.MustCompile(WalletClientInstanceIDPattern)
	walletClientLabelRegex      = regexp.MustCompile(WalletClientLabelPattern)
	walletLocaleRegex           = regexp.MustCompile(WalletLocalePattern)
	walletSessionCodeRegex      = regexp.MustCompile(WalletSessionCodePattern)
	walletRefreshTokenRegex     = regexp.MustCompile(`^at_custr_`)
	walletContactEmailRegex     = regexp.MustCompile(`^[^\s\p{Z}@]+@[^\s\p{Z}@]+\.[^\s\p{Z}@]+$`)
)

// walletCustomerContactFields: customerContact of createEndUser carries the
// code address only.
var walletCustomerContactFields = []string{"email"}

// walletCustomerSessionRules are the per-field checks of the customer
// session routes (the gateway DTO rules), applied to the fields present.
var walletCustomerSessionRules = map[string]fieldRule{
	"programId":          {pattern: walletUUIDPattern},
	"externalCustomerId": {trim: true, min: 1, max: 128},
	"clientInstanceId":   {pattern: walletClientInstanceIDRegex},
	"clientLabel":        {trim: true, pattern: walletClientLabelRegex},
	"locale":             {pattern: walletLocaleRegex},
	"password":           {min: 1, max: 256},
	"challengeId":        {pattern: walletUUIDPattern},
	"code":               {pattern: walletSessionCodeRegex},
	"newPassword":        {min: 8, max: 256},
	"refreshToken":       {pattern: walletRefreshTokenRegex, max: 200},
	"reason":             {oneOf: WalletCustomerSessionRevokeReasons()},
}

// walletRouteRules: the routes whose fields carry value checks.
var walletRouteRules = map[string]map[string]fieldRule{
	"startCustomerSession":    walletCustomerSessionRules,
	"resendCustomerSession":   walletCustomerSessionRules,
	"completeCustomerSession": walletCustomerSessionRules,
	"refreshCustomerSession":  walletCustomerSessionRules,
	"revokeCustomerSession":   walletCustomerSessionRules,
}

// WalletCustomerSessionRevokeReasons lists the revoke reasons in wire order.
func WalletCustomerSessionRevokeReasons() []string {
	return []string{WalletCustomerSessionRevokeReasonUserDeleted, WalletCustomerSessionRevokeReasonWalletDetached, WalletCustomerSessionRevokeReasonCredentialsChanged}
}

// WalletCustomerSessionDeliveryChannels lists the code delivery channels.
func WalletCustomerSessionDeliveryChannels() []string {
	return []string{WalletCustomerSessionDeliveryChannelEmail, WalletCustomerSessionDeliveryChannelSMS}
}

// WalletCustomerSessionOtpPurposes lists the otpPurpose values.
func WalletCustomerSessionOtpPurposes() []string {
	return []string{WalletCustomerSessionOtpPurposeMerchantLogin, WalletCustomerSessionOtpPurposeLogin, WalletCustomerSessionOtpPurposeDeviceVerify}
}

// WalletCustomerEnrollmentStatuses lists the enrollment statuses.
func WalletCustomerEnrollmentStatuses() []string {
	return []string{WalletCustomerEnrollmentStatusCreated, WalletCustomerEnrollmentStatusAlreadyEnrolled, WalletCustomerEnrollmentStatusLinkedExisting}
}

// WalletCustomerIdentityStatuses lists the identity statuses.
func WalletCustomerIdentityStatuses() []string {
	return []string{WalletCustomerIdentityStatusPendingActivation, WalletCustomerIdentityStatusActive}
}

// WalletCustomerAttachStatuses lists the attach statuses.
func WalletCustomerAttachStatuses() []string {
	return []string{WalletCustomerAttachStatusAttached, WalletCustomerAttachStatusAlreadyAttached}
}

// WalletCustomerPasswordPolicyCodes lists the 422 password policy codes of
// a customer session complete.
func WalletCustomerPasswordPolicyCodes() []string {
	return slices.Clone(walletCustomerPasswordPolicyCodes)
}

// WalletCustomerSessionErrorCodes lists every WalletCustomerSessionCode…
// constant (the codes the gateway returns on these routes).
func WalletCustomerSessionErrorCodes() []string {
	return []string{
		WalletCustomerSessionCodePermissionForbidden, WalletCustomerSessionCodeRateLimitExceeded,
		WalletCustomerSessionCodeNotFound, WalletCustomerSessionCodeContactPinned, WalletCustomerSessionCodeContactConflict,
		WalletCustomerSessionCodeEndUserAttachMismatch, WalletCustomerSessionCodeAttachUnconfirmed, WalletCustomerSessionCodeNotEnrolled,
		WalletCustomerSessionCodeStateInvalid, WalletCustomerSessionCodeStoreNameUnavailable, WalletCustomerSessionCodeSessionNotIssued,
		WalletCustomerSessionCodeRevokeIncomplete,
		WalletCustomerSessionCodeSessionBindingMismatch, WalletCustomerSessionCodeSessionBindingRequired, WalletCustomerSessionCodeRefreshReused,
		WalletCustomerSessionCodeRefreshInvalid, WalletCustomerSessionCodeRefreshInProgress, WalletCustomerSessionCodeSessionExpired,
		WalletCustomerSessionCodeCustomerSessionInvalid, WalletCustomerSessionCodeCustomerReauthRequired, WalletCustomerSessionCodeDeviceReverifyRequired,
		WalletCustomerSessionCodeMerchantSessionInputInvalid, WalletCustomerSessionCodeMerchantSessionUnavailable,
		WalletCustomerSessionCodeMerchantSessionRateLimited, WalletCustomerSessionCodeMerchantSessionPasswordNotExpected,
		WalletCustomerSessionCodeMerchantRevokeReasonInvalid, WalletCustomerSessionCodeCustomerPhoneInvalid,
		WalletCustomerSessionCodeCustomerEmailRequired, WalletCustomerSessionCodeCustomerPasswordRequired,
		WalletCustomerSessionCodeCustomerPasswordExpired, WalletCustomerSessionCodeCustomerOtpDestinationNotVerified,
		WalletCustomerSessionCodeInvalidCredentials, WalletCustomerSessionCodeCredentialBindingMismatch, WalletCustomerSessionCodeAccountNotActive,
		WalletCustomerSessionCodeAccountLocked, WalletCustomerSessionCodeContactSyncPending, WalletCustomerSessionCodeOtpInvalid,
		WalletCustomerSessionCodeOtpInvalidInput, WalletCustomerSessionCodeOtpVerifyFailed, WalletCustomerSessionCodeOtpExpired,
		WalletCustomerSessionCodeOtpNotPending, WalletCustomerSessionCodeOtpFreshStartRequired, WalletCustomerSessionCodeOtpResendThrottled,
		WalletCustomerSessionCodeOtpAccountLocked, WalletCustomerSessionCodeOtpAccountUnavailable, WalletCustomerSessionCodeOtpDeviceUnavailable,
		WalletCustomerSessionCodeOtpChannelUnavailable, WalletCustomerSessionCodeServiceUnavailable, WalletCustomerSessionCodeInternalError,
		WalletCustomerSessionCodeUpstreamError,
		WalletCustomerSessionCodeContactChangeInProgress, WalletCustomerSessionCodeCustomerIdentityNotFound,
		WalletCustomerSessionCodePhoneVerificationBindingInvalid, WalletCustomerSessionCodePhoneVerificationRejected,
		WalletCustomerSessionCodePhoneVerificationUnavailable,
	}
}

// walletNestedFields are the fields of the rows / items the gateway
// validates element by element.
var walletNestedFields = map[string]NestedFields{
	"importCorporateEmployees":   {Required: []string{"phone"}, Optional: []string{"displayName", "externalCustomerId", "kycRef"}},
	"offboardCorporateEmployees": {Required: []string{}, Optional: []string{"endUserId", "externalCustomerId"}},
	"createBulkPayout":           {Required: []string{"targetType", "targetRef", "amount"}, Optional: []string{"beneficiaryName"}},
}

// WalletRoutes returns a copy of the wallet route table (route name →
// Route), the same table as the other Lunixi SDKs.
func WalletRoutes() map[string]Route { return cloneRoutes(walletRoutes) }

// WalletNestedFields returns a copy of the row fields of the list bodies
// (importCorporateEmployees and offboardCorporateEmployees rows,
// createBulkPayout items).
func WalletNestedFields() map[string]NestedFields { return cloneNested(walletNestedFields) }

// WalletAccountTypes lists the account types in wire order.
func WalletAccountTypes() []string {
	return []string{WalletAccountTypePersonal, WalletAccountTypeBusiness}
}

// WalletEndUserStatuses lists the end-user statuses in wire order.
func WalletEndUserStatuses() []string {
	return []string{WalletEndUserStatusActive, WalletEndUserStatusFrozen, WalletEndUserStatusClosed}
}

// WalletKycLevels lists the KYC levels in wire order.
func WalletKycLevels() []string {
	return []string{WalletKycLevelNone, WalletKycLevelLow, WalletKycLevelSubstantial, WalletKycLevelHigh}
}

// WalletOtpChannels lists the one-time code channels in wire order.
func WalletOtpChannels() []string {
	return []string{WalletOtpChannelEmail, WalletOtpChannelSMS, WalletOtpChannelPush}
}

// WalletQRTypes lists the QR code types in wire order.
func WalletQRTypes() []string {
	return []string{WalletQRTypeP2PStatic, WalletQRTypeP2PDynamic, WalletQRTypeMerchantStatic, WalletQRTypeMerchantDynamic}
}

// WalletQRImageFormats lists the QR image formats in wire order.
func WalletQRImageFormats() []string { return []string{WalletQRImageFormatSVG, WalletQRImageFormatPNG} }

// WalletBulkTargetTypes lists the bulk payout target types in wire order.
func WalletBulkTargetTypes() []string {
	return []string{WalletBulkTargetTypeWallet, WalletBulkTargetTypeIBAN}
}

// WalletCorporateAccountStatuses lists the corporate account statuses in wire order.
func WalletCorporateAccountStatuses() []string {
	return []string{WalletCorporateAccountStatusActive, WalletCorporateAccountStatusArchived}
}

// calculatorType of a campaign. nth_item_discount {nth 2..100, bps 1..10000,
// repeat?, pick? CHEAPEST|MOST_EXPENSIVE, capMinor?}, fixed_price
// {priceMinor, quantity 1..100, repeat?, capMinor?} and bundle {trigger,
// reward, rewardPriceMinor, maxPerBasket 1..100, capMinor?} read the basket
// (CASHBACK only).
const (
	WalletCampaignCalculatorTypeFixedAmount     = "fixed_amount"
	WalletCampaignCalculatorTypePercentage      = "percentage"
	WalletCampaignCalculatorTypeTiered          = "tiered"
	WalletCampaignCalculatorTypeMultiplier      = "multiplier"
	WalletCampaignCalculatorTypeFeeBased        = "fee_based"
	WalletCampaignCalculatorTypeProgressive     = "progressive"
	WalletCampaignCalculatorTypeNthItemDiscount = "nth_item_discount"
	WalletCampaignCalculatorTypeFixedPrice      = "fixed_price"
	WalletCampaignCalculatorTypeBundle          = "bundle"
)

// WalletCampaignCalculatorTypes lists the campaign calculator types in wire order.
func WalletCampaignCalculatorTypes() []string {
	return []string{
		WalletCampaignCalculatorTypeFixedAmount, WalletCampaignCalculatorTypePercentage, WalletCampaignCalculatorTypeTiered,
		WalletCampaignCalculatorTypeMultiplier, WalletCampaignCalculatorTypeFeeBased, WalletCampaignCalculatorTypeProgressive,
		WalletCampaignCalculatorTypeNthItemDiscount, WalletCampaignCalculatorTypeFixedPrice, WalletCampaignCalculatorTypeBundle,
	}
}

// applyMode of a campaign: CASHBACK (default, after the payment) or INSTANT
// (at the till, before the payment: Payments.PriceBasket → priceQuoteId; a
// CASHBACK cash campaign with an amount or basket calculator, wallet payments
// only).
const (
	WalletCampaignApplyModeCashback = "CASHBACK"
	WalletCampaignApplyModeInstant  = "INSTANT"
)

// WalletCampaignApplyModes lists the campaign apply modes in wire order.
func WalletCampaignApplyModes() []string {
	return []string{WalletCampaignApplyModeCashback, WalletCampaignApplyModeInstant}
}

// redemptionChannel of a COUPON campaign, fixed at creation: WALLET (default)
// or PARTNER (a partner redeems the code with its own key; partnerName, at
// most 80, is then required).
const (
	WalletCouponRedemptionChannelWallet  = "WALLET"
	WalletCouponRedemptionChannelPartner = "PARTNER"
)

// WalletCouponRedemptionChannels lists the coupon redemption channels in wire order.
func WalletCouponRedemptionChannels() []string {
	return []string{WalletCouponRedemptionChannelWallet, WalletCouponRedemptionChannelPartner}
}

// coupon.status of a partner coupon check or redemption.
const (
	WalletPartnerCouponStatusValid      = "VALID"
	WalletPartnerCouponStatusRedeemed   = "REDEEMED"
	WalletPartnerCouponStatusExpired    = "EXPIRED"
	WalletPartnerCouponStatusInactive   = "INACTIVE"
	WalletPartnerCouponStatusNotClaimed = "NOT_CLAIMED"
)

// WalletPartnerCouponStatuses lists the partner coupon statuses in wire order.
func WalletPartnerCouponStatuses() []string {
	return []string{
		WalletPartnerCouponStatusValid, WalletPartnerCouponStatusRedeemed, WalletPartnerCouponStatusExpired,
		WalletPartnerCouponStatusInactive, WalletPartnerCouponStatusNotClaimed,
	}
}

// status of a funding card setup.
const (
	WalletFundingCardSetupStatusPending   = "PENDING"
	WalletFundingCardSetupStatusCompleted = "COMPLETED"
	WalletFundingCardSetupStatusFailed    = "FAILED"
)

// WalletFundingCardSetupStatuses lists the funding card setup statuses in wire order.
func WalletFundingCardSetupStatuses() []string {
	return []string{WalletFundingCardSetupStatusPending, WalletFundingCardSetupStatusCompleted, WalletFundingCardSetupStatusFailed}
}

// failureReason of a FAILED funding card setup (also reason of
// wallet.funding_card.failed).
const (
	WalletFundingCardFailureReasonCardVerificationFailed = "CARD_VERIFICATION_FAILED"
	WalletFundingCardFailureReasonExpired                = "EXPIRED"
	WalletFundingCardFailureReasonCardNotSaved           = "CARD_NOT_SAVED"
	WalletFundingCardFailureReasonCardStorageDisabled    = "CARD_STORAGE_DISABLED"
)

// WalletFundingCardFailureReasons lists the funding card failure reasons in wire order.
func WalletFundingCardFailureReasons() []string {
	return []string{
		WalletFundingCardFailureReasonCardVerificationFailed, WalletFundingCardFailureReasonExpired,
		WalletFundingCardFailureReasonCardNotSaved, WalletFundingCardFailureReasonCardStorageDisabled,
	}
}

// paymentMethods of a card top-up: the methods the top-up form offers. It
// only narrows the program's form setting; a method the program does not
// offer is 400.
const (
	WalletTopupFormMethodCard         = "CARD"
	WalletTopupFormMethodBankTransfer = "BANK_TRANSFER"
	WalletTopupFormMethodOpenBanking  = "OPEN_BANKING"
	WalletTopupFormMethodShoppingLoan = "SHOPPING_LOAN"
)

// WalletTopupFormMethods lists the top-up form methods in wire order.
func WalletTopupFormMethods() []string {
	return []string{WalletTopupFormMethodCard, WalletTopupFormMethodBankTransfer, WalletTopupFormMethodOpenBanking, WalletTopupFormMethodShoppingLoan}
}

// Error codes of the shopping-loan top-up steps (loan/verification,
// loan/verification/resend, loan/offers, loan/start): 422 CodeInvalid
// (details.attemptsRemaining), 429 OtpMaxAttempts, 410 OtpExpired, 404
// OtpNotFound, 429 OtpCooldown (details.retryAfterSeconds), 429
// OtpResendLimit, 422 ApplicantInvalid (details.field), 422 NotEligible, 409
// OperationStateInvalid, 503 PaymentUnavailable.
const (
	WalletLoanTopupErrorCodeInvalid           = "WALLET_LOAN_CODE_INVALID"
	WalletLoanTopupErrorOtpMaxAttempts        = "WALLET_OTP_MAX_ATTEMPTS"
	WalletLoanTopupErrorOtpExpired            = "WALLET_OTP_EXPIRED"
	WalletLoanTopupErrorOtpNotFound           = "WALLET_OTP_NOT_FOUND"
	WalletLoanTopupErrorOtpCooldown           = "WALLET_OTP_COOLDOWN"
	WalletLoanTopupErrorOtpResendLimit        = "WALLET_OTP_RESEND_LIMIT"
	WalletLoanTopupErrorApplicantInvalid      = "WALLET_LOAN_APPLICANT_INVALID"
	WalletLoanTopupErrorNotEligible           = "WALLET_LOAN_NOT_ELIGIBLE"
	WalletLoanTopupErrorOperationStateInvalid = "WALLET_OPERATION_STATE_INVALID"
	WalletLoanTopupErrorPaymentUnavailable    = "WALLET_PAYMENT_UNAVAILABLE"
)

// WalletLoanTopupErrorCodes lists the shopping-loan top-up error codes.
func WalletLoanTopupErrorCodes() []string {
	return []string{
		WalletLoanTopupErrorCodeInvalid, WalletLoanTopupErrorOtpMaxAttempts, WalletLoanTopupErrorOtpExpired,
		WalletLoanTopupErrorOtpNotFound, WalletLoanTopupErrorOtpCooldown, WalletLoanTopupErrorOtpResendLimit,
		WalletLoanTopupErrorApplicantInvalid, WalletLoanTopupErrorNotEligible,
		WalletLoanTopupErrorOperationStateInvalid, WalletLoanTopupErrorPaymentUnavailable,
	}
}

// Refusals of a payment that carries priceQuoteId: 422 Invalid, 410 Expired
// (2 minutes), 409 Used (single use), 409 Mismatch (another customer,
// terminal, basket or amount), 404 NotFound. Price the basket again.
const (
	WalletPriceQuoteErrorInvalid  = "WALLET_PRICE_QUOTE_INVALID"
	WalletPriceQuoteErrorExpired  = "WALLET_PRICE_QUOTE_EXPIRED"
	WalletPriceQuoteErrorUsed     = "WALLET_PRICE_QUOTE_USED"
	WalletPriceQuoteErrorMismatch = "WALLET_PRICE_QUOTE_MISMATCH"
	WalletPriceQuoteErrorNotFound = "WALLET_PRICE_QUOTE_NOT_FOUND"
)

// WalletPriceQuoteErrorCodes lists the price quote error codes.
func WalletPriceQuoteErrorCodes() []string {
	return []string{
		WalletPriceQuoteErrorInvalid, WalletPriceQuoteErrorExpired, WalletPriceQuoteErrorUsed,
		WalletPriceQuoteErrorMismatch, WalletPriceQuoteErrorNotFound,
	}
}

const walletBase = "/api/v1/wallet"

func walletRoute(path string) bool {
	return path == walletBase || strings.HasPrefix(path, walletBase+"/")
}

// validWalletIdempotency: 1–128 printable ASCII characters without spaces.
func validWalletIdempotency(key string) bool { return safeHeader(key, WalletIdempotencyKeyMax) }

// IsWalletFeeRequoteError reports whether err is an Initiate… refusal because
// the fee changed since the quote (WALLET_INTEGRITY_INVALID, or
// WALLET_VALIDATION with APIError.Reason APIErrorReasonFeeRequoteRequired).
func IsWalletFeeRequoteError(err error) bool {
	var api *APIError
	if !errors.As(err, &api) {
		return false
	}
	return api.Code == WalletFeeErrorQuoteInvalid ||
		(api.Code == WalletFeeErrorValidation && api.Reason == APIErrorReasonFeeRequoteRequired)
}
