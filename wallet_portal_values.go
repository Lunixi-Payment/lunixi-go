package lunixi

import (
	"regexp"
	"strings"
)

// Wallet portal — the customer's own routes, /api/portal/v1/wallet/me/*,
// called by your server with a merchant-vouched customer session
// (WalletClient.Portal). Every call carries Authorization: Bearer
// <accessToken> AND the Ed25519 signature of the key that opened the
// session. The end user is the session's: no route takes an end-user id.

const walletPortalBase = "/api/portal/v1/wallet"

func walletPortalRoute(path string) bool { return strings.HasPrefix(path, walletPortalBase+"/") }

// Formats of the wallet portal routes, checked before sending.
const (
	// WalletPortalActionKeyPattern: the Idempotency-Key of a step-up start
	// (required).
	WalletPortalActionKeyPattern = `^[A-Za-z0-9_-]{8,100}$`
	// WalletPortalActionCodePattern: the step-up verification code.
	WalletPortalActionCodePattern = `^\d{6,10}$`
	// WalletPortalPhoneVerificationKeyPattern: the optional Idempotency-Key
	// of a phone verification start.
	WalletPortalPhoneVerificationKeyPattern = `^[A-Za-z0-9_-]{16,64}$`
	// WalletPortalContactChangeKeyPattern: the Idempotency-Key of an e-mail
	// change start (required).
	WalletPortalContactChangeKeyPattern = `^[A-Za-z0-9_-]{16,64}$`
	// WalletPortalContactCodePattern: the e-mail change codes (current and
	// new address).
	WalletPortalContactCodePattern = `^\d{6,10}$`
)

var (
	walletPortalActionKeyRegex       = regexp.MustCompile(WalletPortalActionKeyPattern)
	walletPortalActionCodeRegex      = regexp.MustCompile(WalletPortalActionCodePattern)
	walletPortalPhoneKeyRegex        = regexp.MustCompile(WalletPortalPhoneVerificationKeyPattern)
	walletPortalContactKeyRegex      = regexp.MustCompile(WalletPortalContactChangeKeyPattern)
	walletPortalContactCodeRegex     = regexp.MustCompile(WalletPortalContactCodePattern)
	walletPortalEmailRegex           = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	walletPortalCurrencyRegex        = regexp.MustCompile(`^[A-Za-z]{3,8}$`)
	walletPortalDatePattern          = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(T[\d:.]+(Z|[+-]\d{2}:\d{2})?)?$`)
	walletPortalStatusPattern        = regexp.MustCompile(`^[A-Z_]{3,24}$`)
	walletPortalLimitOperationType   = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)
	walletPortalOperationTypePattern = regexp.MustCompile(`^[A-Z0-9_]{3,64}$`)
)

// walletPortalRoutes is the single description of the portal routes the SDK
// calls (the same shape as WalletRoutes). IdempotencyKey here means the SDK
// requires one: the gateway passes it through on these money routes and the
// step-up start refuses to run without it. The OTP channel is never sent
// (the platform policy decides it).
var walletPortalRoutes = map[string]Route{
	"getMe":               {Method: "GET", Path: walletPortalBase + "/me"},
	"getBalances":         {Method: "GET", Path: walletPortalBase + "/me/balances"},
	"listWallets":         {Method: "GET", Path: walletPortalBase + "/me/wallets"},
	"getLimits":           {Method: "GET", Path: walletPortalBase + "/me/limits", Query: []string{"operationType", "currency"}},
	"getKycLevel":         {Method: "GET", Path: walletPortalBase + "/me/kyc-level"},
	"listOperations":      {Method: "GET", Path: walletPortalBase + "/me/operations", Query: []string{"operationType", "createdFrom", "createdTo", "search", "statuses", "walletAccountId", "status", "limit", "cursor"}},
	"getOperation":        {Method: "GET", Path: walletPortalBase + "/me/operations/:operationId"},
	"getOperationReceipt": {Method: "GET", Path: walletPortalBase + "/me/operations/:operationId/receipt"},

	// Card top-up into the customer's own wallet (3-D Secure)
	"startCardTopup": {Method: "POST", Path: walletPortalBase + "/me/topups/card", IdempotencyKey: true, Required: []string{"creditWalletAccountId", "amount", "currency"}, Optional: []string{"fundingCardId", "returnUrl", "buyer", "billingAddress", "shippingAddress"}},
	"getTopup":       {Method: "GET", Path: walletPortalBase + "/me/topups/:operationId"},

	// Wallet-to-wallet transfer
	"quoteW2W":    {Method: "POST", Path: walletPortalBase + "/me/transfers/w2w/quote", Required: []string{"sourceWalletAccountId", "amount", "currency"}, Optional: []string{"easyAddressResolutionId", "destinationWalletNo", "destinationPhone", "paymentPurpose"}},
	"initiateW2W": {Method: "POST", Path: walletPortalBase + "/me/transfers/w2w", IdempotencyKey: true, Required: []string{"sourceWalletAccountId", "amount", "currency"}, Optional: []string{"easyAddressResolutionId", "destinationWalletNo", "destinationPhone", "paymentPurpose", "scheduleVersionId", "feeQuoteToken", "locale"}},
	"completeW2W": {Method: "POST", Path: walletPortalBase + "/me/transfers/w2w/:operationId/complete", IdempotencyKey: true, Required: []string{"integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},

	// Step-up of a money operation: wallet password + a code bound to the
	// operation (PASSWORD_AND_ACTION_OTP) → a single-use trustedActionToken.
	"startOperationStepUp":  {Method: "POST", Path: walletPortalBase + "/me/operations/:operationId/step-up", IdempotencyKey: true, Required: []string{"password"}, Optional: []string{"locale"}},
	"verifyOperationStepUp": {Method: "POST", Path: walletPortalBase + "/me/operations/:operationId/step-up/verify", Required: []string{"challengeId", "code"}},

	// Pay a scanned QR (amount only for a static QR; priceQuoteId: the
	// quoteId of priceQrPay)
	"payQr": {Method: "POST", Path: walletPortalBase + "/me/qr/pay", IdempotencyKey: true, Required: []string{"payload", "sourceWalletAccountId"}, Optional: []string{"amount", "locale", "priceQuoteId"}},
	// Instant discount offer for a business dynamic QR (a printed static QR is
	// refused); no key.
	"priceQrPay":    {Method: "POST", Path: walletPortalBase + "/me/qr/pay/price", Required: []string{"payload", "sourceWalletAccountId"}},
	"completeQrPay": {Method: "POST", Path: walletPortalBase + "/me/qr/pay/:qrId/complete", IdempotencyKey: true, Required: []string{"operationId", "integrityHash", "nonce"}, Optional: []string{"otpCode", "trustedActionToken"}},

	// Payment code shown at the till
	"mintPaymentCode":   {Method: "POST", Path: walletPortalBase + "/me/payment-code", Required: []string{"currency"}},
	"revokePaymentCode": {Method: "DELETE", Path: walletPortalBase + "/me/payment-code"},

	// Loyalty, cashback, tier
	"listLoyaltyPrograms": {Method: "GET", Path: walletPortalBase + "/me/loyalty/programs"},
	"getLoyaltyBalance":   {Method: "GET", Path: walletPortalBase + "/me/loyalty/balance", Query: []string{"loyaltyProgramId", "lotLimit"}, RequiredQuery: []string{"loyaltyProgramId"}},
	"getLoyaltyHistory":   {Method: "GET", Path: walletPortalBase + "/me/loyalty/history", Query: []string{"loyaltyProgramId", "limit"}, RequiredQuery: []string{"loyaltyProgramId"}},
	// The idempotency key travels in the body (idempotencyKey), not as a header.
	"redeemLoyaltyPoints": {Method: "POST", Path: walletPortalBase + "/me/loyalty/redeem", Required: []string{"loyaltyProgramId", "walletAccountId", "points", "idempotencyKey"}},
	"getCashback":         {Method: "GET", Path: walletPortalBase + "/me/cashback", Query: []string{"limit"}},
	"getTier":             {Method: "GET", Path: walletPortalBase + "/me/tier"},

	// Phone verification of the session's identity (always by SMS).
	"startPhoneVerification":    {Method: "POST", Path: walletPortalBase + "/me/phone-verification/start", OptionalIdempotencyKey: true, Optional: []string{"locale"}},
	"completePhoneVerification": {Method: "POST", Path: walletPortalBase + "/me/phone-verification/complete", Required: []string{"challengeId", "code"}},

	// Wallet e-mail change (the address codes go to): wallet password + a
	// code to the current address, then a code to the new address.
	// Completion answers reauthRequired: true (the platform ends the
	// customer's sessions).
	"startEmailChange":         {Method: "POST", Path: walletPortalBase + "/auth/email-change", IdempotencyKey: true, Required: []string{"newEmail", "password"}, Optional: []string{"locale"}},
	"getEmailChange":           {Method: "GET", Path: walletPortalBase + "/auth/email-change/:changeId"},
	"resendEmailChange":        {Method: "POST", Path: walletPortalBase + "/auth/email-change/:changeId/resend", Optional: []string{"locale"}},
	"verifyCurrentEmailChange": {Method: "POST", Path: walletPortalBase + "/auth/email-change/:changeId/current", Required: []string{"code"}, Optional: []string{"locale"}},
	"completeEmailChange":      {Method: "POST", Path: walletPortalBase + "/auth/email-change/:changeId/complete", Required: []string{"code"}, Optional: []string{"locale"}},
}

// walletPortalKeyPatterns: the routes whose Idempotency-Key has its own
// format (otherwise 1–128 printable ASCII characters without spaces).
var walletPortalKeyPatterns = map[string]*regexp.Regexp{
	"startOperationStepUp":   walletPortalActionKeyRegex,
	"startPhoneVerification": walletPortalPhoneKeyRegex,
	"startEmailChange":       walletPortalContactKeyRegex,
}

// walletPortalPassThrough: body objects the gateway validates (sent as
// given; each must be an object).
var walletPortalPassThrough = map[string][]string{
	"startCardTopup": {"buyer", "billingAddress", "shippingAddress"},
}

var (
	walletPortalUUID     = fieldRule{pattern: walletUUIDPattern}
	walletPortalCurrency = fieldRule{pattern: walletPortalCurrencyRegex}
)

func walletPortalText(max int) fieldRule { return fieldRule{max: max} }

var walletPortalTransferRules = map[string]fieldRule{
	"easyAddressResolutionId": walletPortalUUID,
	"sourceWalletAccountId":   walletPortalUUID,
	"destinationWalletNo":     {pattern: regexp.MustCompile(`^\d{10}$`)},
	"destinationPhone":        {pattern: regexp.MustCompile(`^[+0-9 ()-]{8,20}$`)},
	"currency":                walletPortalCurrency,
	"paymentPurpose":          walletPortalText(64),
	"scheduleVersionId":       walletPortalText(64),
	"feeQuoteToken":           walletPortalText(2048),
	"locale":                  walletPortalText(8),
}

// walletPortalRules are the per-field checks of the portal routes (body and
// query).
var walletPortalRules = map[string]map[string]fieldRule{
	"getLimits": {"operationType": {pattern: walletPortalLimitOperationType}, "currency": walletPortalCurrency},
	"listOperations": {
		"operationType":   {pattern: walletPortalOperationTypePattern},
		"createdFrom":     {pattern: walletPortalDatePattern},
		"createdTo":       {pattern: walletPortalDatePattern},
		"search":          walletPortalText(140),
		"statuses":        {list: &listRule{max: 12, pattern: walletPortalStatusPattern}},
		"walletAccountId": walletPortalUUID,
		"status":          {pattern: walletPortalStatusPattern},
		"limit":           {integer: &integerRule{min: 1, max: 100}},
		"cursor":          walletPortalText(512),
	},
	"startCardTopup":        {"creditWalletAccountId": walletPortalUUID, "currency": walletPortalCurrency, "fundingCardId": walletPortalUUID, "returnUrl": walletPortalText(2048)},
	"quoteW2W":              walletPortalTransferRules,
	"initiateW2W":           walletPortalTransferRules,
	"completeW2W":           {"integrityHash": walletPortalText(128), "nonce": walletPortalText(64), "otpCode": walletPortalText(16), "trustedActionToken": walletPortalText(2048)},
	"startOperationStepUp":  {"password": {min: 1, max: 256}, "locale": walletPortalText(8)},
	"verifyOperationStepUp": {"challengeId": walletPortalUUID, "code": {pattern: walletPortalActionCodeRegex}},
	"payQr":                 {"payload": walletPortalText(2048), "sourceWalletAccountId": walletPortalUUID, "locale": walletPortalText(8), "priceQuoteId": walletPortalText(128)},
	"priceQrPay":            {"payload": walletPortalText(2048), "sourceWalletAccountId": walletPortalUUID},
	"completeQrPay":         {"operationId": walletPortalUUID, "integrityHash": walletPortalText(256), "nonce": walletPortalText(128), "otpCode": walletPortalText(16), "trustedActionToken": walletPortalText(2048)},
	"mintPaymentCode":       {"currency": walletPortalCurrency},
	"getLoyaltyBalance":     {"loyaltyProgramId": walletPortalUUID, "lotLimit": {integer: &integerRule{min: 1, max: 500}}},
	"getLoyaltyHistory":     {"loyaltyProgramId": walletPortalUUID, "limit": {integer: &integerRule{min: 1, max: 200}}},
	"redeemLoyaltyPoints": {
		"loyaltyProgramId": walletPortalUUID,
		"walletAccountId":  walletPortalUUID,
		"points":           {pattern: regexp.MustCompile(`^\d{1,19}$`)},
		"idempotencyKey":   {min: 8, max: 128},
	},
	"getCashback":               {"limit": {integer: &integerRule{min: 1}}},
	"startPhoneVerification":    {"locale": {pattern: walletLocaleRegex}},
	"completePhoneVerification": {"challengeId": walletPortalUUID, "code": {pattern: walletSessionCodeRegex}},
	"startEmailChange":          {"newEmail": {pattern: walletPortalEmailRegex, max: 160}, "password": {min: 1, max: 256}, "locale": walletPortalText(8)},
	"resendEmailChange":         {"locale": walletPortalText(8)},
	"verifyCurrentEmailChange":  {"code": {pattern: walletPortalContactCodeRegex}, "locale": walletPortalText(8)},
	"completeEmailChange":       {"code": {pattern: walletPortalContactCodeRegex}, "locale": walletPortalText(8)},
}

// WalletPortalRoutes returns a copy of the wallet portal route table (route
// name → Route), the same table as the other Lunixi SDKs.
func WalletPortalRoutes() map[string]Route { return cloneRoutes(walletPortalRoutes) }
