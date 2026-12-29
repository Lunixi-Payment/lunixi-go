package lunixi

import (
	"context"
	"encoding/json"
	"iter"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// WalletClient — the merchant server-to-server surface of the closed-loop
// wallet (/api/v1/wallet/*, product WALLET_SERVICE).
//
// Every call is signed; the merchant, its programs and its end users come
// from the signing key. The key also needs the wallet permission behind the
// route (otherwise 403 WALLET_INSUFFICIENT_SCOPE): wallet:*:read for reads,
// wallet:program|enduser|limit|fee:manage for set-up,
// wallet:operation:intervene for moving money inside the wallet,
// wallet:bank-payout:operate for IBAN transfers and bank withdrawals,
// wallet:qr:manage, wallet:bulk:create, wallet:bulk:approve and
// wallet:enduser:kyc-override for the KYC level.
//
// Requests and filters are maps with the gateway's field names; they are
// checked against WalletRoutes before anything is sent: an unknown field, a
// missing required field, an amount that is not minor-unit digit text, or a
// missing Idempotency-Key returns ErrConfiguration. Amounts are minor units
// as text ("12550" is 125.50 TRY). A call that moves money for an end user
// names that end user (endUserId, buyerEndUserId); the source account must
// belong to them or the answer is 404 WALLET_NOT_FOUND.
//
// Single records are returned as the envelope's data; lists as CursorPage.
//
// Customer sessions: CustomerSessions opens a merchant-vouched session for an
// end user created with customerContact (permission
// wallet:customer-session:create); Portal then calls the customer's own
// portal routes with that session.
type WalletClient struct {
	client       *Client
	tokens       *walletCustomerTokens
	Programs     *WalletPrograms
	EndUsers     *WalletEndUsers
	Wallets      *WalletAccounts
	Deposits     *WalletDeposits
	Corporate    *WalletCorporate
	Fees         *WalletFees
	Transfers    *WalletTransfers
	Withdrawals  *WalletWithdrawals
	Operations   *WalletOperations
	Topups       *WalletTopups
	Payments     *WalletPayments
	QR           *WalletQR
	BulkPayouts  *WalletBulkPayouts
	Rewards      *WalletRewards
	PromoCredits *WalletPromoCredits
	Segments     *WalletSegments
	Loyalty      *WalletLoyalty
	Referrals    *WalletReferrals
	Coupons      *WalletCoupons
	Quests       *WalletQuests
	Leaderboards *WalletLeaderboards
	Campaigns    *WalletCampaigns
	// CustomerSessions opens, refreshes and revokes merchant-vouched
	// customer sessions.
	CustomerSessions *WalletCustomerSessions
}

func newWalletClient(c *Client) *WalletClient {
	w := &WalletClient{client: c}
	w.Programs = &WalletPrograms{wallet: w}
	w.EndUsers = &WalletEndUsers{wallet: w}
	w.Wallets = &WalletAccounts{wallet: w}
	w.Deposits = &WalletDeposits{wallet: w}
	w.Corporate = &WalletCorporate{wallet: w}
	w.Fees = &WalletFees{wallet: w}
	w.Transfers = &WalletTransfers{wallet: w}
	w.Withdrawals = &WalletWithdrawals{wallet: w}
	w.Operations = &WalletOperations{wallet: w}
	w.Topups = &WalletTopups{wallet: w}
	w.Payments = &WalletPayments{wallet: w}
	w.QR = &WalletQR{wallet: w}
	w.BulkPayouts = &WalletBulkPayouts{wallet: w}
	w.Rewards = &WalletRewards{wallet: w}
	w.PromoCredits = &WalletPromoCredits{wallet: w}
	w.Segments = &WalletSegments{wallet: w}
	w.Loyalty = &WalletLoyalty{wallet: w}
	w.Referrals = &WalletReferrals{wallet: w}
	w.Coupons = &WalletCoupons{wallet: w}
	w.Quests = &WalletQuests{wallet: w}
	w.Leaderboards = &WalletLeaderboards{wallet: w}
	w.Campaigns = &WalletCampaigns{wallet: w}
	w.CustomerSessions = &WalletCustomerSessions{wallet: w}
	// One refresher per client: the single-flight lock is per customer
	// across every portal client this Client hands out.
	w.tokens = newWalletCustomerTokens(w.CustomerSessions, c.now)
	return w
}

// Ping checks that the key reaches the wallet (signature, product and a
// wallet:*:manage permission).
func (w *WalletClient) Ping(ctx context.Context) (json.RawMessage, error) {
	return w.data(ctx, "ping", nil, nil, nil, "")
}

// WalletPrograms — the wallet programs of the signing merchant.
type WalletPrograms struct{ wallet *WalletClient }

// ListMine lists the wallet programs of the signing merchant.
func (p *WalletPrograms) ListMine(ctx context.Context) (*CursorPage, error) {
	return p.wallet.page(ctx, "listMyPrograms", nil, nil)
}

// SetCollectionAnchor sets the end user whose wallet collects the program's
// merchant payments (collectionEndUserId, reason, expectedVersion). Leaving
// collectionEndUserId out clears the anchor.
func (p *WalletPrograms) SetCollectionAnchor(ctx context.Context, programID string, request map[string]any) (json.RawMessage, error) {
	return p.wallet.data(ctx, "setCollectionAnchor", map[string]string{"programId": programID}, nil, orEmpty(request), "")
}

// WalletEndUsers — end users and their wallets, balances, limits and KYC
// level.
type WalletEndUsers struct{ wallet *WalletClient }

// Create creates an end user and their default wallet (programId,
// accountType, phone, optional externalCustomerId, kycRef, kycLevelCache,
// displayName, corporateAccountId, defaultCurrency, customerContact). The key
// is required.
//
// phone is required for PERSONAL. A BUSINESS end user may be opened without
// it; then externalCustomerId is required, phoneMasked is null and the wallet
// cannot be found by phone.
//
// customerContact {email} pins the address the customer session code goes
// to (it cannot be changed through the API later; another address is 409
// WALLET_CUSTOMER_CONTACT_PINNED). It requires externalCustomerId and
// accountType PERSONAL; the answer then adds customerContact and enrollment
// (WalletCustomerEnrollmentStatus…).
func (e *WalletEndUsers) Create(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "createEndUser", nil, nil, orEmpty(request), idempotencyKey)
}

// List lists end users. Filters: programId, accountType, status,
// corporateAccountId, merchantCategoryState, limit, cursor.
func (e *WalletEndUsers) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return e.wallet.page(ctx, "listEndUsers", nil, orEmpty(filters))
}

// Iterate yields every end user matching the filters, page by page.
func (e *WalletEndUsers) Iterate(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, e.List)
}

// Get reads one end user.
func (e *WalletEndUsers) Get(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getEndUser", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// GetByExternalID finds an end user by your own customer id; programID ""
// searches every program.
func (e *WalletEndUsers) GetByExternalID(ctx context.Context, externalCustomerID, programID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getEndUserByExternalId", map[string]string{"externalCustomerId": externalCustomerID}, map[string]any{"programId": programID}, nil, "")
}

// Freeze freezes an end user; reason "" sends none. The key is required.
func (e *WalletEndUsers) Freeze(ctx context.Context, endUserID, reason, idempotencyKey string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "freezeEndUser", map[string]string{"endUserId": endUserID}, nil, optionalText(map[string]any{}, "reason", reason), idempotencyKey)
}

// Close closes an end user; reason "" sends none. Every balance must be zero
// (409 WALLET_BALANCE_NOT_ZERO) and nothing may be pending (409
// WALLET_ENDUSER_PENDING_OPERATIONS); pending rewards are taken back. The key
// is required. Answer: endUser. (POST /end-users/:endUserId/close)
func (e *WalletEndUsers) Close(ctx context.Context, endUserID, reason, idempotencyKey string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "closeEndUser", map[string]string{"endUserId": endUserID}, nil, optionalText(map[string]any{}, "reason", reason), idempotencyKey)
}

// Reopen reopens a CLOSED end user (a returning customer); reason and
// externalCustomerID "" send none (the current external id is kept). When
// another end user has externalCustomerID the gateway answers 409
// WALLET_ENDUSER_EXISTS; its APIError.Details carries endUserId, status and
// matchedBy. The key is required. Answer: endUser.
// (POST /end-users/:endUserId/reopen)
func (e *WalletEndUsers) Reopen(ctx context.Context, endUserID, reason, externalCustomerID, idempotencyKey string) (json.RawMessage, error) {
	body := optionalText(optionalText(map[string]any{}, "reason", reason), "externalCustomerId", externalCustomerID)
	return e.wallet.data(ctx, "reopenEndUser", map[string]string{"endUserId": endUserID}, nil, body, idempotencyKey)
}

// GetBalances reads the balances of an end user's accounts. Each row carries
// rewardScopes [{amountMinor, categories[], merchantIds[], storeCodes[],
// earliestExpiresAt}]: the part of rewardSpendableMinor usable only where its
// scope matches (empty: usable everywhere).
func (e *WalletEndUsers) GetBalances(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getBalances", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// GetKycLevel reads the end user's KYC level.
func (e *WalletEndUsers) GetKycLevel(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getKycLevel", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// UpdateKycLevel records the KYC level from your own verification (kycLevel,
// sourceRef = your KYC session id, optional externalCustomerId, programId,
// reason, effectiveAt, expectedCurrentLevel). The key is required.
func (e *WalletEndUsers) UpdateKycLevel(ctx context.Context, endUserID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "updateKycLevel", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), idempotencyKey)
}

// GetLimits reads limit usage per operation type; the operationType and
// currency filters narrow the answer.
func (e *WalletEndUsers) GetLimits(ctx context.Context, endUserID string, filters map[string]any) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getLimits", map[string]string{"endUserId": endUserID}, orEmpty(filters), nil, "")
}

// CreateWallet adds a wallet to an end user (optional name, currencies). The
// key is required.
func (e *WalletEndUsers) CreateWallet(ctx context.Context, endUserID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "createWallet", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), idempotencyKey)
}

// StartFundingCardSetup starts saving a funding card for the end user (POST
// /end-users/:endUserId/funding-cards/setup, permission
// wallet:enduser:manage): buyer, billingAddress, optional returnUrl,
// shippingAddress. The buyer and the billing address follow the card top-up
// rule (missing paths fail with ErrConfiguration before sending; the gateway
// answers 400 payment.order.field_required with details.fields). returnUrl:
// https only, at most 2048 characters, no fragment. Answer: setupId,
// endUserId, status, url, expiresAt, cardId, card, alreadySaved,
// failureReason, createdAt, completedAt; send the customer to url (30
// minutes). The outcome also arrives as wallet.funding_card.added /
// wallet.funding_card.failed. The key is required.
func (e *WalletEndUsers) StartFundingCardSetup(ctx context.Context, endUserID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	if err := requireOrderDetailsOf(orEmpty(request), "A wallet funding card setup", OrderDetailsOptions{WithoutBasket: true}); err != nil {
		return nil, err
	}
	return e.wallet.data(ctx, "startFundingCardSetup", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), idempotencyKey)
}

// GetFundingCardSetup reads one funding card setup, same shape as
// StartFundingCardSetup (wallet:enduser:read).
func (e *WalletEndUsers) GetFundingCardSetup(ctx context.Context, endUserID, setupID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "getFundingCardSetup", map[string]string{"endUserId": endUserID, "setupId": setupID}, nil, nil, "")
}

// ListFundingCards lists the end user's saved funding cards
// (wallet:enduser:read): {items: [{id, name, maskedNumber, lastFour,
// expireMonth, expireYear, brand, bankName, createdAt}], cardStorageEnabled}.
func (e *WalletEndUsers) ListFundingCards(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "listFundingCards", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// DeleteFundingCard deletes a saved funding card (wallet:enduser:manage):
// {deleted: true}.
func (e *WalletEndUsers) DeleteFundingCard(ctx context.Context, endUserID, cardID string) (json.RawMessage, error) {
	return e.wallet.data(ctx, "deleteFundingCard", map[string]string{"endUserId": endUserID, "cardId": cardID}, nil, nil, "")
}

// WalletAccounts — wallets and their currency accounts.
type WalletAccounts struct{ wallet *WalletClient }

// CreateAccount adds a currency account to a wallet. The key is required.
func (a *WalletAccounts) CreateAccount(ctx context.Context, walletID, currency, idempotencyKey string) (json.RawMessage, error) {
	return a.wallet.data(ctx, "createWalletAccount", map[string]string{"walletId": walletID}, nil, map[string]any{"currency": currency}, idempotencyKey)
}

// Lookup resolves a wallet number or phone (programId, phone, walletNo) to
// {exists, walletNo, maskedName} before a transfer.
func (a *WalletAccounts) Lookup(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return a.wallet.data(ctx, "lookupWallet", nil, nil, orEmpty(request), "")
}

// WalletDeposits — bank transfer details the end user pays into to top up.
type WalletDeposits struct{ wallet *WalletClient }

// ListInstructions lists the end user's deposit instructions.
func (d *WalletDeposits) ListInstructions(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return d.wallet.data(ctx, "listDepositInstructions", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// CreateInstruction creates a deposit instruction (walletAccountId, optional
// currency).
func (d *WalletDeposits) CreateInstruction(ctx context.Context, endUserID string, request map[string]any) (json.RawMessage, error) {
	return d.wallet.data(ctx, "createDepositInstruction", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), "")
}

// SimulateInboundCredit books an incoming bank transfer as the bank rail
// would. Test environment only.
func (d *WalletDeposits) SimulateInboundCredit(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return d.wallet.data(ctx, "simulateInboundCredit", nil, nil, orEmpty(request), "")
}

// WalletCorporate — corporate accounts and their employees.
type WalletCorporate struct{ wallet *WalletClient }

// Create creates a corporate account (programId, code, name,
// ownerEndUserId, optional fundingCurrency). The key is required.
func (c *WalletCorporate) Create(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "createCorporateAccount", nil, nil, orEmpty(request), idempotencyKey)
}

// List lists corporate accounts. Filters: programId, status, limit, cursor.
func (c *WalletCorporate) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return c.wallet.page(ctx, "listCorporateAccounts", nil, orEmpty(filters))
}

// Iterate yields every corporate account matching the filters.
func (c *WalletCorporate) Iterate(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, c.List)
}

// ImportEmployees imports up to 1000 employees at once ({phone, displayName,
// externalCustomerId, kycRef} rows); all or nothing (a 422 writes nothing).
// The key is required.
func (c *WalletCorporate) ImportEmployees(ctx context.Context, corporateAccountID string, rows []map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "importCorporateEmployees", map[string]string{"corporateAccountId": corporateAccountID}, nil, map[string]any{"rows": rows}, idempotencyKey)
}

// OffboardEmployees offboards employees ({endUserId} or
// {externalCustomerId} rows); reason "" sends none. The key is required.
func (c *WalletCorporate) OffboardEmployees(ctx context.Context, corporateAccountID string, rows []map[string]any, reason, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "offboardCorporateEmployees", map[string]string{"corporateAccountId": corporateAccountID}, nil, optionalText(map[string]any{"rows": rows}, "reason", reason), idempotencyKey)
}

// WalletFees — fee quotes.
type WalletFees struct{ wallet *WalletClient }

// Quote returns the fee, tax and total charge an operation would cost
// (programId, operationType — WalletFeeOperationType…, currency, amount;
// optional at, endUserId, rail, recipientType, merchantEndUserId), and why:
// appliedRuleKey, appliedRuleName, resultKind (WalletFeeResultKind…),
// tariffFee, clamp and the customer's remaining free allowance (allowance).
// With endUserId the answer carries a signed feeQuoteToken to send back when
// starting the operation.
//
// Card spending (operationType CARD_AUTH): the optional merchantCode (4
// digits), spendRegion (WalletFeeSpendRegion…) and cardEntryMode
// (WalletFeeCardEntryMode…) give the fee a real card spend would be charged; a
// field left out counts as not provided with the spend. With another
// operationType the gateway refuses them (400 WALLET_VALIDATION).
//
// Card top-up (TOPUP_CARD): amountTooLow is true when fee + tax is not less
// than the amount; starting that top-up is refused (422
// WalletFeeErrorTopupAmountTooLow, the card is not charged).
func (f *WalletFees) Quote(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "quoteFees", nil, nil, orEmpty(request), "")
}

// WalletTransfers — wallet-to-wallet transfers and transfers to an IBAN.
//
// Money moves in two steps: Initiate… reserves the limit and returns
// {operationId, integrityHash, nonce, otpRequired, …}; Complete… with the
// same integrityHash and nonce (and otpCode when otpRequired) commits it.
// Quote first to show the fee; send its feeQuoteToken back to Initiate… to
// hold that fee (scheduleVersionId keeps working). If the fee changed before
// the customer confirmed, Initiate… is refused (IsWalletFeeRequoteRequired):
// quote again, show the new fee and ask again. Complete… puts operationId into
// the body itself.
type WalletTransfers struct{ wallet *WalletClient }

// QuoteW2W quotes a wallet-to-wallet transfer.
func (t *WalletTransfers) QuoteW2W(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "quoteW2W", nil, nil, orEmpty(request), "")
}

// InitiateW2W starts a wallet-to-wallet transfer. The key is required.
func (t *WalletTransfers) InitiateW2W(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "initiateW2W", nil, nil, orEmpty(request), idempotencyKey)
}

// CompleteW2W commits a wallet-to-wallet transfer (endUserId,
// integrityHash, nonce, optional otpCode, trustedActionToken). The key is
// required.
func (t *WalletTransfers) CompleteW2W(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.complete(ctx, "completeW2W", operationID, request, idempotencyKey)
}

// ResendW2WOtp sends the code of a wallet-to-wallet transfer again (endUserId,
// optional otpDestination, locale; no Idempotency-Key). Only for a transfer
// started with the merchant API that is still waiting for the code; the
// channel and the destination stay as on the first send. Refused before
// resendAvailableAt and after the most sends; the previous code stops
// working. Answer: operationId, otpChannel, destinationMasked, expiresAt,
// resendAvailableAt.
func (t *WalletTransfers) ResendW2WOtp(ctx context.Context, operationID string, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "resendW2WOtp", map[string]string{"operationId": operationID}, nil, orEmpty(request), "")
}

// CancelW2W cancels a wallet-to-wallet transfer (endUserId; no
// Idempotency-Key). Only for a transfer started with the merchant API that is
// not completed (INITIALIZED, CHALLENGED); a completed or held one is refused
// (WALLET_OPERATION_STATE_INVALID). The transfer becomes FAILED (failureCode
// WALLET_TRANSFER_CANCELLED), the reserved limit is released and
// wallet.transfer.failed is sent; no money moves. A repeat returns the same
// answer: operationId, status, failureCode.
func (t *WalletTransfers) CancelW2W(ctx context.Context, operationID string, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "cancelW2W", map[string]string{"operationId": operationID}, nil, orEmpty(request), "")
}

// QuoteW2Iban quotes a transfer to an IBAN.
func (t *WalletTransfers) QuoteW2Iban(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "quoteW2Iban", nil, nil, orEmpty(request), "")
}

// InitiateW2Iban starts a transfer to an IBAN. The key is required.
func (t *WalletTransfers) InitiateW2Iban(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "initiateW2Iban", nil, nil, orEmpty(request), idempotencyKey)
}

// CompleteW2Iban commits a transfer to an IBAN. The key is required.
func (t *WalletTransfers) CompleteW2Iban(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.complete(ctx, "completeW2Iban", operationID, request, idempotencyKey)
}

// WalletWithdrawals — withdrawals to the end user's own bank account (the
// same two steps as transfers).
type WalletWithdrawals struct{ wallet *WalletClient }

// Quote quotes a bank withdrawal.
func (w *WalletWithdrawals) Quote(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return w.wallet.data(ctx, "quoteBankWithdrawal", nil, nil, orEmpty(request), "")
}

// Initiate starts a bank withdrawal. The key is required.
func (w *WalletWithdrawals) Initiate(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return w.wallet.data(ctx, "initiateBankWithdrawal", nil, nil, orEmpty(request), idempotencyKey)
}

// Complete commits a bank withdrawal. The key is required.
func (w *WalletWithdrawals) Complete(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return w.wallet.complete(ctx, "completeBankWithdrawal", operationID, request, idempotencyKey)
}

// Get reads a withdrawal: {operation, history}.
func (w *WalletWithdrawals) Get(ctx context.Context, operationID string) (json.RawMessage, error) {
	return w.wallet.data(ctx, "getWithdrawal", map[string]string{"operationId": operationID}, nil, nil, "")
}

// WalletOperations — every money movement of the wallet.
type WalletOperations struct{ wallet *WalletClient }

// List lists operations. Filters: endUserId, walletAccountId, status,
// operationType, destinationWalletAccountId, participantWalletAccountId (source OR
// destination account, one cursor), createdFrom (inclusive) / createdTo
// (exclusive) ISO 8601, orderRefPrefix (case-sensitive, at most 128),
// idempotencyKey (the exact key of the request that opened the operation; an
// empty list: none yet, the request may still be running), limit, cursor.
func (o *WalletOperations) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return o.wallet.page(ctx, "listOperations", nil, orEmpty(filters))
}

// Iterate yields every operation matching the filters.
func (o *WalletOperations) Iterate(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, o.List)
}

// Get reads an operation: {operation, history}.
func (o *WalletOperations) Get(ctx context.Context, operationID string) (json.RawMessage, error) {
	return o.wallet.data(ctx, "getOperation", map[string]string{"operationId": operationID}, nil, nil, "")
}

// GetReceipt reads the receipt of an operation.
func (o *WalletOperations) GetReceipt(ctx context.Context, operationID string) (json.RawMessage, error) {
	return o.wallet.data(ctx, "getOperationReceipt", map[string]string{"operationId": operationID}, nil, nil, "")
}

// WalletTopups — card and agent top-ups.
type WalletTopups struct{ wallet *WalletClient }

// StartCard starts a card top-up. Render checkoutFormContent (or follow
// redirectUrl / threeDsHtml); the wallet is credited when the payment
// completes (wallet.topup.completed). The key is required.
//
// The payment provider requires the buyer and the billing address (buyer
// with BuyerRequiredFields, ip being the user's browser IP; billingAddress
// with AddressRequiredFields); shippingAddress is optional. Missing paths
// fail with ErrConfiguration before sending; the gateway answers them with
// 400 OrderFieldErrorCodeFieldRequired and the paths in details.fields.
//
// paymentMethods (at most 16 of WalletTopupFormMethods) only narrows the
// program's top-up form setting; a method the program does not offer is 400.
//
// fundingCardId pays with a saved funding card of the credited account's
// owner (EndUsers.ListFundingCards): not with the saved* fields (400
// WALLET_VALIDATION), the key also needs wallet:enduser:manage (403), an
// unknown or removed card is 404 WALLET_NOT_FOUND. endUserId names the owner
// (another end user is 400). A new card always goes through 3-D Secure; a
// saved funding card may be 2D when the POS limits allow it. force3D: true
// forces 3-D Secure (false: 400). On the form path the answer also carries
// checkoutToken (the form session), checkoutTokenExpiresAt (ISO-8601; start a
// new top-up after it), threeDsRequired (true: send the card to
// payments/form/3d, false: payments/form/2d) and cvcRequired (ask for the CVC
// unless it is false).
func (t *WalletTopups) StartCard(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "startCardTopup", nil, nil, orEmpty(request), idempotencyKey)
}

// Get reads a top-up: {operation, history}. A refused top-up carries the
// bank's reason as operation.declineCode (a normalized key such as
// INSUFFICIENT_FUNDS; null otherwise); failureCode stays as it was.
func (t *WalletTopups) Get(ctx context.Context, operationID string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "getTopup", map[string]string{"operationId": operationID}, nil, nil, "")
}

// Refund refunds a card top-up to the card (reason, requesterPrincipal,
// approverPrincipal). Four eyes: approverPrincipal is required and must
// differ from requesterPrincipal; binding them to two real people is your
// approval flow's job.
func (t *WalletTopups) Refund(ctx context.Context, operationID string, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "refundTopup", map[string]string{"operationId": operationID}, nil, orEmpty(request), "")
}

// Agent books a cash top-up through an agent of the program (agentId,
// creditWalletAccountId, amount, currency). The key is required.
func (t *WalletTopups) Agent(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "agentTopup", nil, nil, orEmpty(request), idempotencyKey)
}

// GetMethods reads the top-up methods of a program: {topupMethods,
// topupFormMethods}. topupMethods are the methods StartMethod opens
// (OPEN_BANKING, REQUEST_TO_PAY, SHOPPING_LOAN; empty when none);
// topupFormMethods the methods the card top-up form opens
// (WalletTopupFormMethods; ["CARD"] without a setting). (GET
// /programs/:programId/topup-methods)
func (t *WalletTopups) GetMethods(ctx context.Context, programID string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "getProgramTopupMethods", map[string]string{"programId": programID}, nil, nil, "")
}

// ListMethodBanks lists the banks the customer can choose for a method
// top-up: {items: [{bankCode, bankName}]}, empty when the program does not
// offer the method. Filters: programId, method (both required). (GET
// /topups/method/banks)
func (t *WalletTopups) ListMethodBanks(ctx context.Context, filters map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "listMethodTopupBanks", nil, orEmpty(filters), nil, "")
}

// StartMethod — Starts a top-up by open banking, request-to-pay or shopping
// loan (method). Body: method, creditWalletAccountId, amount, currency;
// optional returnUrl, bankCode, iban, accountHolderName, buyer,
// billingAddress, shippingAddress. The key is required. (POST /topups/method)
func (t *WalletTopups) StartMethod(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "startMethodTopup", nil, nil, orEmpty(request), idempotencyKey)
}

// StartLoanVerification — Shopping-loan top-up: starts the customer's
// verification (a code is sent). Body: identityNumber, birthDate, phone. (POST
// /topups/:operationId/loan/verification)
func (t *WalletTopups) StartLoanVerification(ctx context.Context, operationID string, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "startLoanTopupVerification", map[string]string{"operationId": operationID}, nil, orEmpty(request), "")
}

// ResendLoanVerification — Shopping-loan top-up: sends the started
// verification's code again, no body: {verificationId, maskedPhone,
// expiresAt, resendAvailableAt}. Within 60 seconds 429 WALLET_OTP_COOLDOWN
// (details.retryAfterSeconds); after five codes 429 WALLET_OTP_RESEND_LIMIT.
// (POST /topups/:operationId/loan/verification/resend)
func (t *WalletTopups) ResendLoanVerification(ctx context.Context, operationID string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "resendLoanTopupVerification", map[string]string{"operationId": operationID}, nil, nil, "")
}

// GetLoanOffers — Shopping-loan top-up: the loan offers after the code. Body:
// verificationId, code. (POST /topups/:operationId/loan/offers)
func (t *WalletTopups) GetLoanOffers(ctx context.Context, operationID string, request map[string]any) (json.RawMessage, error) {
	return t.wallet.data(ctx, "getLoanTopupOffers", map[string]string{"operationId": operationID}, nil, orEmpty(request), "")
}

// StartLoan — Shopping-loan top-up: starts the chosen offer. Body: offerId;
// optional consent ({textId, version, acceptedAt}: the consent text the
// customer accepted, acceptedAt ISO-8601 with a time zone). The key is
// required. Errors of the loan steps: WalletLoanTopupErrorCodes. (POST
// /topups/:operationId/loan/start)
func (t *WalletTopups) StartLoan(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return t.wallet.data(ctx, "startLoanTopupOffer", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// WalletPayments — the end user pays the merchant. The creditor is the
// wallet terminal bound to the signing key (WALLET_TERMINAL_* 403 without
// one); a businessAccountId in the body is refused.
type WalletPayments struct{ wallet *WalletClient }

// Request asks the buyer (by wallet number or phone) to pay; approve it with
// Approve. basketItems is required: what the buyer pays for, line by line
// (1–200 items, WalletBasketItemRequired / WalletBasketItemOptional); price is
// the line total in minor units and the prices add up to amount.
// orderDescription (at most 140 characters) is the order title the buyer
// sees. Optional couponCode and pointsToUse (positive integer string) apply a
// coupon and loyalty points at payment; the answer adds discountTotal,
// customerCharge (taken from the buyer's balance: buyerTotalCharge −
// discountTotal) and discounts. The business receives the full amount.
// priceQuoteId is the quoteId of PriceBasket: the payment must carry the same
// customer, terminal, basket and amount, and the instant discount is taken
// off what the customer pays (refusals: WalletPriceQuoteError…). The key is
// required.
func (p *WalletPayments) Request(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "requestPayment", nil, nil, orEmpty(request), idempotencyKey)
}

// PlatformBuy starts a platform payment (POST /payments/platform/buy, key
// permission wallet:payment:platform): the buyer pays any business wallet of
// the program, named by the business's own customer id
// (businessExternalCustomerId, required). The buyer is buyerExternalCustomerId,
// buyerWalletNo or buyerPhone. Same body as Request (priceQuoteId included)
// without cashierRef (400); same answer. Approve with Approve; with this
// permission Refund works only on payments started here. The key is
// required.
func (p *WalletPayments) PlatformBuy(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "requestPlatformPayment", nil, nil, orEmpty(request), idempotencyKey)
}

// Quote — Coupon / points preview at payment: coupon discount, points used and
// their value, remaining amount and the most points usable. Body: amount,
// currency; optional buyerWalletNo, buyerPhone, couponCode, pointsToUse (omit
// it to read only maxUsablePoints). Reserves nothing; fees and tax are not part
// of it. (POST /payments/quote)
func (p *WalletPayments) Quote(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return p.wallet.data(ctx, "quotePaymentDiscount", nil, nil, orEmpty(request), "")
}

// PriceBasket prices a basket at the till before the payment (POST
// /baskets/price, INSTANT campaigns): amount, currency, basketItems, optional
// buyerWalletNo, buyerPhone, paymentCode, orderDescription, with the basket
// rules of Request (no businessAccountId; a payment code is only read, not
// used up). No Idempotency-Key. Answer: quoteId, currency, amount,
// discountTotal, payableAmount, expiresAt, discounts [{campaignId, amount,
// lines [{lineNo, amount}]}]; quoteId is null when no campaign applies. Send
// it as priceQuoteId to Request, PlatformBuy or Collect within 2 minutes
// (single use).
func (p *WalletPayments) PriceBasket(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return p.wallet.data(ctx, "priceBasket", nil, nil, orEmpty(request), "")
}

// Approve approves a payment request (buyerEndUserId, integrityHash, nonce,
// optional otpCode, trustedActionToken). The key is required.
func (p *WalletPayments) Approve(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "approvePayment", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// Collect collects with the payment code the buyer shows (code, amount,
// currency, basketItems, optional orderRef, paymentPurpose, locale,
// orderDescription, couponCode, priceQuoteId — see PriceBasket). Points are chosen by the customer when
// creating the code; pointsToUse here is refused (400
// WALLET_POINTS_NOT_ACCEPTED). The answer carries discountTotal,
// customerCharge and discounts. The key is required.
func (p *WalletPayments) Collect(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "collectByCode", nil, nil, orEmpty(request), idempotencyKey)
}

// Get reads a payment: {operation, history}; operation carries the basket
// (basketItems with lineNo, orderDescription, basketItemCount, basketDigest)
// and the coupon / points discount (discountAmount, discounts).
func (p *WalletPayments) Get(ctx context.Context, operationID string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "getPayment", map[string]string{"operationId": operationID}, nil, nil, "")
}

// Refund refunds a completed payment in full or in part (optional: amount,
// items, reason; checks: currency, orderRef). Without amount and items the
// remaining amount is refunded; items ({lineNo, amount?, quantity?}) names the
// returned basket lines. The payer's fee, tax and the commission go back in
// proportion; the payment becomes REVERSED with the last refund. The key is
// required and is the refund's identity: retry a timeout or 5xx with the same
// key; a new key is a new refund.
//
// refundedAmount is the refund's principal (discount included); the answer
// adds customerRefundAmount (back to the customer: customerCashAmount to the
// main balance + customerRewardAmount to the reward balance),
// discountRefundAmount (the discount share back to its payer) and
// totalCustomerRefunded, minor-unit text or null (an older refund that cannot
// be split).
func (p *WalletPayments) Refund(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "refundPayment", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// GetCommission reads the commission of a business account.
func (p *WalletPayments) GetCommission(ctx context.Context, businessAccountID string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "getBusinessCommission", map[string]string{"businessAccountId": businessAccountID}, nil, nil, "")
}

// WalletQR — wallet QR codes.
type WalletQR struct{ wallet *WalletClient }

// Create creates a QR code (qrType, currency, optional targetEndUserId,
// targetExternalCustomerId, programId, amount, expiresInSeconds, metadata).
// Static codes carry no amount; dynamic ones require it. A MERCHANT_DYNAMIC
// code requires basketItems (and takes orderDescription); the other types
// refuse a basket. The key is required.
func (q *WalletQR) Create(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return q.wallet.data(ctx, "createQr", nil, nil, orEmpty(request), idempotencyKey)
}

// List lists QR codes. Filters: programId, qrType, status, targetEndUserId,
// limit, cursor.
func (q *WalletQR) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return q.wallet.page(ctx, "listQr", nil, orEmpty(filters))
}

// Iterate yields every QR code matching the filters.
func (q *WalletQR) Iterate(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, q.List)
}

// Get reads one QR code.
func (q *WalletQR) Get(ctx context.Context, qrID string) (json.RawMessage, error) {
	return q.wallet.data(ctx, "getQr", map[string]string{"qrId": qrID}, nil, nil, "")
}

// Image returns the QR code as an image in Response.Bytes
// (Response.ContentType says which). format is WalletQRImageFormatSVG (the
// gateway's default) or WalletQRImageFormatPNG, "" for the default; scale is
// 1–20, 0 for the default. Error answers are still read as the JSON envelope.
func (q *WalletQR) Image(ctx context.Context, qrID, format string, scale int) (*Response, error) {
	query := map[string]any{}
	if format != "" {
		if err := oneOf(format, WalletQRImageFormats(), "QR image format"); err != nil {
			return nil, err
		}
		query["format"] = format
	}
	if scale != 0 {
		if scale < 1 || scale > 20 {
			return nil, invalid("QR image scale must be an integer 1-20")
		}
		query["scale"] = strconv.Itoa(scale)
	}
	return q.wallet.call(ctx, "getQrImage", map[string]string{"qrId": qrID}, query, nil, "")
}

// Revoke revokes a QR code.
func (q *WalletQR) Revoke(ctx context.Context, qrID string) (json.RawMessage, error) {
	return q.wallet.data(ctx, "revokeQr", map[string]string{"qrId": qrID}, nil, nil, "")
}

// Parse decodes a scanned QR payload.
func (q *WalletQR) Parse(ctx context.Context, payload string) (json.RawMessage, error) {
	return q.wallet.data(ctx, "parseQr", nil, nil, map[string]any{"payload": payload}, "")
}

// WalletBulkPayouts — bulk payouts, maker-checker: the approver must be a
// DIFFERENT key than the creator (the principal is the signing key id).
// Creating needs wallet:bulk:create; submit, approve, process and
// retry-failed need wallet:bulk:approve — so the maker key holds both, the
// checker key holds wallet:bulk:approve.
type WalletBulkPayouts struct{ wallet *WalletClient }

// Create creates a bulk payout (programId, sourceWalletAccountId, currency,
// items [{targetType, targetRef, amount, beneficiaryName?}], optional
// reason). The key is required.
func (b *WalletBulkPayouts) Create(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "createBulkPayout", nil, nil, orEmpty(request), idempotencyKey)
}

// List lists bulk payouts. Filters: programId, status, limit.
func (b *WalletBulkPayouts) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return b.wallet.page(ctx, "listBulkPayouts", nil, orEmpty(filters))
}

// Get reads one bulk payout.
func (b *WalletBulkPayouts) Get(ctx context.Context, batchID string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "getBulkPayout", map[string]string{"batchId": batchID}, nil, nil, "")
}

// ListItems lists the items of a bulk payout. Filters: status, limit.
func (b *WalletBulkPayouts) ListItems(ctx context.Context, batchID string, filters map[string]any) (*CursorPage, error) {
	return b.wallet.page(ctx, "listBulkPayoutItems", map[string]string{"batchId": batchID}, orEmpty(filters))
}

// Submit submits a bulk payout for approval.
func (b *WalletBulkPayouts) Submit(ctx context.Context, batchID string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "submitBulkPayout", map[string]string{"batchId": batchID}, nil, nil, "")
}

// Approve approves a bulk payout; approve false declines it with reason.
// reason "" sends none.
func (b *WalletBulkPayouts) Approve(ctx context.Context, batchID string, approve bool, reason string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "approveBulkPayout", map[string]string{"batchId": batchID}, nil, optionalText(map[string]any{"approve": approve}, "reason", reason), "")
}

// Reject rejects a bulk payout; reason "" sends none.
func (b *WalletBulkPayouts) Reject(ctx context.Context, batchID, reason string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "rejectBulkPayout", map[string]string{"batchId": batchID}, nil, optionalText(map[string]any{}, "reason", reason), "")
}

// Process starts paying out an approved bulk payout.
func (b *WalletBulkPayouts) Process(ctx context.Context, batchID string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "processBulkPayout", map[string]string{"batchId": batchID}, nil, nil, "")
}

// RetryFailed retries the failed items of a bulk payout.
func (b *WalletBulkPayouts) RetryFailed(ctx context.Context, batchID string) (json.RawMessage, error) {
	return b.wallet.data(ctx, "retryFailedBulkPayout", map[string]string{"batchId": batchID}, nil, nil, "")
}

// WalletRewards — Event rewards: report customer events, read the rewards they
// earned, export grants.
type WalletRewards struct{ wallet *WalletClient }

// ListEventTypes — Reward event types defined for your program. Filters:
// programId, status (ACTIVE, DISABLED, ARCHIVED; all, archived included, when
// omitted). (GET /reward-event-types)
func (r *WalletRewards) ListEventTypes(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return r.wallet.page(ctx, "listRewardEventTypes", nil, orEmpty(filters))
}

// SubmitEvent — Reports a customer event that may earn a reward. The same
// eventId again earns nothing new (replayed: true). Body: programId,
// eventTypeCode, eventId, endUserId, occurredAt; optional attributes,
// triggeringOperationId, deviceRef, attestation. (POST /reward-events)
func (r *WalletRewards) SubmitEvent(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "submitRewardEvent", nil, nil, orEmpty(request), "")
}

// DryRunEvent — Previews which rewards an event would earn; nothing is
// written. Body: programId, eventTypeCode, eventId, endUserId, occurredAt;
// optional attributes, triggeringOperationId, deviceRef, attestation. (POST
// /reward-events/dry-run)
func (r *WalletRewards) DryRunEvent(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "dryRunRewardEvent", nil, nil, orEmpty(request), "")
}

// AttestEvent — Sends the verifier attestation of an event whose type is
// verified by a signed attestation (written once). Body: attestation. (POST
// /reward-events/:rewardEventId/attestation)
func (r *WalletRewards) AttestEvent(ctx context.Context, rewardEventID string, request map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "attestRewardEvent", map[string]string{"rewardEventId": rewardEventID}, nil, orEmpty(request), "")
}

// ListEvents — Reported reward events. Filters: programId, endUserId, status,
// eventTypeCode, limit. (GET /reward-events)
func (r *WalletRewards) ListEvents(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return r.wallet.page(ctx, "listRewardEvents", nil, orEmpty(filters))
}

// GetEvent — One reward event. (GET /reward-events/:rewardEventId)
func (r *WalletRewards) GetEvent(ctx context.Context, rewardEventID string) (json.RawMessage, error) {
	return r.wallet.data(ctx, "getRewardEvent", map[string]string{"rewardEventId": rewardEventID}, nil, nil, "")
}

// CancelEvent — Cancels a reward event (its pending rewards are not paid).
// Optional: reason; nil sends {}. (POST /reward-events/:rewardEventId/cancel)
func (r *WalletRewards) CancelEvent(ctx context.Context, rewardEventID string, request map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "cancelRewardEvent", map[string]string{"rewardEventId": rewardEventID}, nil, orEmpty(request), "")
}

// ListAwards — Rewards earned from events. Filters: campaignId, status,
// endUserId, beneficiaryRole, limit. (GET /reward-awards)
func (r *WalletRewards) ListAwards(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return r.wallet.page(ctx, "listRewardAwards", nil, orEmpty(filters))
}

// ListGrants — Rewards granted to end users (every source). Filters:
// campaignId, endUserId, status, sourceKind, limit. (GET /reward-grants)
func (r *WalletRewards) ListGrants(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return r.wallet.page(ctx, "listRewardGrants", nil, orEmpty(filters))
}

// ExportGrants — Granted rewards as export rows (rows, nextCursor). Filters:
// from, to, campaignId, limit, cursor. (GET /reward-grants/export)
func (r *WalletRewards) ExportGrants(ctx context.Context, filters map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "exportRewardGrants", nil, orEmpty(filters), nil, "")
}

// ExportLedger — The unified reward ledger: every reward type (cashback,
// event, referral, promo credit, coupon, quest, leaderboard, badge) in one
// stream, oldest first, as rows and nextCursor; amounts are minor-unit
// strings. Filters: from, to (window at most 366 days), campaignId,
// endUserId, types (comma-separated, e.g. "CASHBACK,BADGE"), limit (1-1000),
// cursor. Permission wallet:report:read. (GET /reward-ledger/export)
func (r *WalletRewards) ExportLedger(ctx context.Context, filters map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "exportRewardLedger", nil, orEmpty(filters), nil, "")
}

// GetEarnOpportunities — What the end user can earn now (campaigns open to
// them). Filters: programId, language (programId required). (GET
// /end-users/:endUserId/earn-opportunities)
func (r *WalletRewards) GetEarnOpportunities(ctx context.Context, endUserID string, filters map[string]any) (json.RawMessage, error) {
	return r.wallet.data(ctx, "getEarnOpportunities", map[string]string{"endUserId": endUserID}, orEmpty(filters), nil, "")
}

// ListHistory — The end user's reward movements (cashback, event reward,
// referral, promo credit, coupon, quest, leaderboard), newest first. Filters:
// language, limit (1-100), cursor, kinds (comma-separated, e.g.
// CASHBACK,EVENT,REFERRAL; at most 10). Items carry rewardKind, amountMinor,
// asset, status, campaignId, campaignName, title, description. Permission
// wallet:enduser:read. (GET /end-users/:endUserId/reward-history)
func (r *WalletRewards) ListHistory(ctx context.Context, endUserID string, filters map[string]any) (*CursorPage, error) {
	return r.wallet.page(ctx, "listEndUserRewardHistory", map[string]string{"endUserId": endUserID}, orEmpty(filters))
}

// WalletPromoCredits — Promo credit: grant a campaign credit to an end user,
// list and reverse it.
type WalletPromoCredits struct{ wallet *WalletClient }

// Grant — Grants promo credit to an end user from a campaign budget. The same
// externalRef never grants twice. Body: programId, campaignId, endUserId,
// amountMinor, reasonCode, externalRef; optional reasonText. The key is
// required. (POST /promo-credits)
func (p *WalletPromoCredits) Grant(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.wallet.data(ctx, "grantPromoCredit", nil, nil, orEmpty(request), idempotencyKey)
}

// List — Promo credits. Filters: campaignId, endUserId, status, limit. (GET
// /promo-credits)
func (p *WalletPromoCredits) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return p.wallet.page(ctx, "listPromoCredits", nil, orEmpty(filters))
}

// Reverse — Reverses a promo credit. Optional: reason; nil sends {}. (POST
// /promo-credits/:promoCreditId/reverse)
func (p *WalletPromoCredits) Reverse(ctx context.Context, promoCreditID string, request map[string]any) (json.RawMessage, error) {
	return p.wallet.data(ctx, "reversePromoCredit", map[string]string{"promoCreditId": promoCreditID}, nil, orEmpty(request), "")
}

// WalletSegments — Customer groups (segments): list groups and members, add
// or remove up to 1000 customers per request on a manually managed group.
// Permissions wallet:segment:read / wallet:segment:write.
type WalletSegments struct{ wallet *WalletClient }

// List — Customer groups. Filter: programId. (GET /segments)
func (s *WalletSegments) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return s.wallet.page(ctx, "listSegments", nil, orEmpty(filters))
}

// ListMembers — Members of a group, cursor paged. Filters: limit (1-200),
// cursor. (GET /segments/:segmentId/members)
func (s *WalletSegments) ListMembers(ctx context.Context, segmentID string, filters map[string]any) (*CursorPage, error) {
	return s.wallet.page(ctx, "listSegmentMembers", map[string]string{"segmentId": segmentID}, orEmpty(filters))
}

// AddMembers — Adds customers to a manually managed group. Body: endUserIds
// (1-1000), reason (3-400 characters). Row results ADDED, ALREADY_MEMBER,
// NOT_FOUND. The key is required. (POST /segments/:segmentId/members)
func (s *WalletSegments) AddMembers(ctx context.Context, segmentID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return s.wallet.data(ctx, "addSegmentMembers", map[string]string{"segmentId": segmentID}, nil, orEmpty(request), idempotencyKey)
}

// RemoveMembers — Removes customers from a manually managed group. Body:
// endUserIds (1-1000), reason. Row results REMOVED, NOT_MEMBER. The key is
// required. (POST /segments/:segmentId/members/remove)
func (s *WalletSegments) RemoveMembers(ctx context.Context, segmentID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return s.wallet.data(ctx, "removeSegmentMembers", map[string]string{"segmentId": segmentID}, nil, orEmpty(request), idempotencyKey)
}

// WalletLoyalty — Loyalty of an end user: points, points about to expire,
// tier and distance to the next tier, badges, the points ledger, and
// converting points into balance on the customer's own wallet account.
// Permissions wallet:loyalty:read / wallet:loyalty:redeem.
type WalletLoyalty struct{ wallet *WalletClient }

// GetSummary — Points balance per loyalty program with the points expiring
// soon, tier with nextTier, and badges. Filters: loyaltyProgramId,
// expiringWithinDays (1-366, default 30). (GET /end-users/:endUserId/loyalty)
func (l *WalletLoyalty) GetSummary(ctx context.Context, endUserID string, filters map[string]any) (json.RawMessage, error) {
	return l.wallet.data(ctx, "getLoyaltySummary", map[string]string{"endUserId": endUserID}, orEmpty(filters), nil, "")
}

// ListLedger — Points movements, newest first. Filters: loyaltyProgramId
// (required when there are several loyalty programs), limit (1-200), cursor.
// (GET /end-users/:endUserId/loyalty/ledger)
func (l *WalletLoyalty) ListLedger(ctx context.Context, endUserID string, filters map[string]any) (*CursorPage, error) {
	return l.wallet.page(ctx, "listLoyaltyLedger", map[string]string{"endUserId": endUserID}, orEmpty(filters))
}

// Redeem — Converts points into balance on the customer's own wallet account,
// at the program's rate. Body: loyaltyProgramId, walletAccountId, points
// (positive integer string). The key is required. (POST
// /end-users/:endUserId/loyalty/redeem)
func (l *WalletLoyalty) Redeem(ctx context.Context, endUserID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return l.wallet.data(ctx, "redeemLoyaltyPoints", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), idempotencyKey)
}

// WalletReferrals — Referrals (invite and earn): referral codes, invites,
// attaching a referee, funnel and lists.
type WalletReferrals struct{ wallet *WalletClient }

// GetOrCreateCode — The end user's referral code; created on first call. (POST
// /end-users/:endUserId/referral-code)
func (f *WalletReferrals) GetOrCreateCode(ctx context.Context, endUserID string) (json.RawMessage, error) {
	return f.wallet.data(ctx, "getOrCreateReferralCode", map[string]string{"endUserId": endUserID}, nil, nil, "")
}

// SetCustomCode — Sets a custom referral code for the end user. Body:
// referralCode; optional campaignId. (PUT /end-users/:endUserId/referral-code)
func (f *WalletReferrals) SetCustomCode(ctx context.Context, endUserID string, request map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "setCustomReferralCode", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), "")
}

// GetSummary — The end user's referral summary (code, invites, rewards).
// rewardAvailable: the referral campaign is live and its budget is not used
// up. Filters: language. (GET /end-users/:endUserId/referral)
func (f *WalletReferrals) GetSummary(ctx context.Context, endUserID string, filters map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "getEndUserReferral", map[string]string{"endUserId": endUserID}, orEmpty(filters), nil, "")
}

// CreateInvite — Invites a phone number on behalf of the end user. Body:
// phone; optional sendSms (true: Lunixi sends the invite SMS with the SMS
// provider your business set up in the panel; without one, 422 and no invite
// is recorded) and language (of the SMS text). Answer: invite and smsStatus
// (null without sendSms, else QUEUED; the outcome arrives as
// wallet.referral.invite_sms_sent / wallet.referral.invite_sms_failed).
// (POST /end-users/:endUserId/referral-invites)
func (f *WalletReferrals) CreateInvite(ctx context.Context, endUserID string, request map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "createReferralInvite", map[string]string{"endUserId": endUserID}, nil, orEmpty(request), "")
}

// ListInvites — The end user's invites. Filters: limit. (GET
// /end-users/:endUserId/referral-invites)
func (f *WalletReferrals) ListInvites(ctx context.Context, endUserID string, filters map[string]any) (*CursorPage, error) {
	return f.wallet.page(ctx, "listReferralInvites", map[string]string{"endUserId": endUserID}, orEmpty(filters))
}

// ValidateCode — Checks a referral code before sign-up (an invalid code says
// only valid: false). Filters: programId, language (programId required). (GET
// /referral-codes/:code)
func (f *WalletReferrals) ValidateCode(ctx context.Context, code string, filters map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "validateReferralCode", map[string]string{"code": code}, orEmpty(filters), nil, "")
}

// Attach — Attaches a new end user (referee) to the referrer, by code or by
// referrer id. Body: refereeEndUserId; optional referralCode,
// referrerEndUserId, deviceRef. (POST /referrals/attach)
func (f *WalletReferrals) Attach(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "attachReferral", nil, nil, orEmpty(request), "")
}

// GetFunnel — Referral funnel counts. Filters: programId, campaignId, from,
// to. (GET /referrals/funnel)
func (f *WalletReferrals) GetFunnel(ctx context.Context, filters map[string]any) (json.RawMessage, error) {
	return f.wallet.data(ctx, "getReferralFunnel", nil, orEmpty(filters), nil, "")
}

// ListTopReferrers — Referrers ranked by referral count. Filters: programId,
// campaignId, from, to, limit (programId required). (GET
// /referrals/top-referrers)
func (f *WalletReferrals) ListTopReferrers(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return f.wallet.page(ctx, "listTopReferrers", nil, orEmpty(filters))
}

// List — Referrals. Filters: programId, campaignId, status, reason,
// referrerEndUserId, refereeEndUserId, from, to, cursor, limit. (GET
// /referrals)
func (f *WalletReferrals) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return f.wallet.page(ctx, "listReferrals", nil, orEmpty(filters))
}

// Get — One referral. (GET /referrals/:referralId)
func (f *WalletReferrals) Get(ctx context.Context, referralID string) (json.RawMessage, error) {
	return f.wallet.data(ctx, "getReferral", map[string]string{"referralId": referralID}, nil, nil, "")
}

// WalletCoupons — Coupons: redeem, the end user's coupons, campaign coupon
// codes and redemptions.
type WalletCoupons struct{ wallet *WalletClient }

// Redeem — Redeems a coupon code (or coupon QR) for an end user. Body:
// programId, endUserId; optional couponCode, qrPayload, channel, requestRef.
// The key is required. (POST /coupons/redeem)
func (c *WalletCoupons) Redeem(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "redeemCoupon", nil, nil, orEmpty(request), idempotencyKey)
}

// ListForEndUser — The end user's coupons. Filters: programId, language
// (programId required). Each coupon carries redemptionChannel
// (WalletCouponRedemptionChannels) and partnerName. (GET
// /end-users/:endUserId/coupons)
func (c *WalletCoupons) ListForEndUser(ctx context.Context, endUserID string, filters map[string]any) (*CursorPage, error) {
	return c.wallet.page(ctx, "listEndUserCoupons", map[string]string{"endUserId": endUserID}, orEmpty(filters))
}

// CreateCode — Adds a coupon code to a coupon campaign. Body: code; optional
// maxRedemptions, validFrom, validUntil. (POST
// /campaigns/:campaignId/coupon-codes)
func (c *WalletCoupons) CreateCode(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "createCouponCode", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// GenerateCodes — Generates a batch of coupon codes. The same key never
// generates a second batch. Body: count; optional length, prefix, validFrom,
// validUntil. The key is required. (POST
// /campaigns/:campaignId/coupon-codes/generate)
func (c *WalletCoupons) GenerateCodes(ctx context.Context, campaignID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "generateCouponCodes", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), idempotencyKey)
}

// ListCodes — The coupon codes of a campaign. Filters: status, batchId,
// beforeId, limit. (GET /campaigns/:campaignId/coupon-codes)
func (c *WalletCoupons) ListCodes(ctx context.Context, campaignID string, filters map[string]any) (*CursorPage, error) {
	return c.wallet.page(ctx, "listCouponCodes", map[string]string{"campaignId": campaignID}, orEmpty(filters))
}

// SetCodeStatus — Activates or deactivates a coupon code. Body: status. (POST
// /coupon-codes/:couponCodeId/status)
func (c *WalletCoupons) SetCodeStatus(ctx context.Context, couponCodeID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "setCouponCodeStatus", map[string]string{"couponCodeId": couponCodeID}, nil, orEmpty(request), "")
}

// GetCodeQr — The QR payload of a coupon code. (GET
// /coupon-codes/:couponCodeId/qr)
func (c *WalletCoupons) GetCodeQr(ctx context.Context, couponCodeID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "getCouponCodeQr", map[string]string{"couponCodeId": couponCodeID}, nil, nil, "")
}

// ListRedemptions — Coupon redemptions. Filters: campaignId, endUserId,
// status, limit, channel (APP, QR, API, PANEL, PAYMENT, PARTNER). (GET
// /coupon-redemptions)
func (c *WalletCoupons) ListRedemptions(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return c.wallet.page(ctx, "listCouponRedemptions", nil, orEmpty(filters))
}

// ClaimCode — "Get the code" of a coupon campaign for an end user (permission
// wallet:reward:event). Body: programId, endUserId; optional requestRef (at
// most 128 printable ASCII characters without spaces; the same value returns
// the same code), language (at most 16). No Idempotency-Key. Answer: {coupon:
// {code, campaignId, title, description, imageUrl, validUntil,
// redemptionChannel, partnerName} | null, alreadyClaimed}; 409
// WALLET_COUPON_OUT_OF_STOCK when no code is left. Sends
// wallet.coupon.claimed (without the code). (POST
// /campaigns/:campaignId/claim-code)
func (c *WalletCoupons) ClaimCode(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "claimCouponCode", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// VerifyPartner — Checks a partner coupon with the partner's key (permission
// wallet:coupon:partner; the key is bound to the partner in the panel).
// Body: programId, couponCode (4-40 of letters, digits, space and hyphen;
// spaces and hyphens are removed). No Idempotency-Key. Answer: {coupon:
// {couponCode, campaignId, campaignName, partnerName, status, validUntil,
// claimedAt, redemptionId, redeemedAt, partnerReference} | null}
// (WalletPartnerCouponStatuses). (POST /coupons/partner/verify)
func (c *WalletCoupons) VerifyPartner(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "verifyPartnerCoupon", nil, nil, orEmpty(request), "")
}

// RedeemPartner — Redeems a partner coupon with the partner's key
// (permission wallet:coupon:partner). Body: programId, couponCode; optional
// partnerReference (at most 128). Same answer as VerifyPartner plus replayed:
// the same partnerReference again returns the same redemption with replayed
// true; another reference is 409 WALLET_COUPON_ALREADY_REDEEMED. The key is
// required. (POST /coupons/partner/redeem)
func (c *WalletCoupons) RedeemPartner(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "redeemPartnerCoupon", nil, nil, orEmpty(request), idempotencyKey)
}

// WalletQuests — Quests: an end user's quests and quest progress.
type WalletQuests struct{ wallet *WalletClient }

// ListForEndUser — The end user's quests and their progress. Filters:
// programId, language (programId required). (GET /end-users/:endUserId/quests)
func (q *WalletQuests) ListForEndUser(ctx context.Context, endUserID string, filters map[string]any) (*CursorPage, error) {
	return q.wallet.page(ctx, "listEndUserQuests", map[string]string{"endUserId": endUserID}, orEmpty(filters))
}

// ListProgress — Quest progress across end users. Filters: campaignId,
// endUserId, status, limit. (GET /quest-progress)
func (q *WalletQuests) ListProgress(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return q.wallet.page(ctx, "listQuestProgress", nil, orEmpty(filters))
}

// WalletLeaderboards — Leaderboards: standings, periods and period standings
// of a campaign.
type WalletLeaderboards struct{ wallet *WalletClient }

// Get — The leaderboard of a campaign (current period unless periodId).
// Filters: periodId, endUserId. (GET /leaderboards/:campaignId)
func (l *WalletLeaderboards) Get(ctx context.Context, campaignID string, filters map[string]any) (json.RawMessage, error) {
	return l.wallet.data(ctx, "getLeaderboard", map[string]string{"campaignId": campaignID}, orEmpty(filters), nil, "")
}

// ListPeriods — The leaderboard periods of a campaign. Filters: limit. (GET
// /campaigns/:campaignId/leaderboard-periods)
func (l *WalletLeaderboards) ListPeriods(ctx context.Context, campaignID string, filters map[string]any) (*CursorPage, error) {
	return l.wallet.page(ctx, "listLeaderboardPeriods", map[string]string{"campaignId": campaignID}, orEmpty(filters))
}

// ListStandings — The standings of a leaderboard period (afterRank pages).
// Filters: afterRank, limit. (GET /leaderboard-periods/:periodId/standings)
func (l *WalletLeaderboards) ListStandings(ctx context.Context, periodID string, filters map[string]any) (*CursorPage, error) {
	return l.wallet.page(ctx, "listLeaderboardStandings", map[string]string{"periodId": periodID}, orEmpty(filters))
}

// WalletCampaigns — Campaigns (wallet:campaign:api): templates, versions,
// status, display, business-funded budget and reports.
type WalletCampaigns struct{ wallet *WalletClient }

// ListTemplates — Ready campaign templates. (GET /campaign-templates)
func (c *WalletCampaigns) ListTemplates(ctx context.Context) (*CursorPage, error) {
	return c.wallet.page(ctx, "listCampaignTemplates", nil, nil)
}

// CreateFromTemplate — Creates a campaign (and its first DRAFT version) from a
// template. Body: templateKey, programId, name, asset, rewardQuantity;
// optional eventTypeCode, minAmountMinor, rewardType, rewardOptions,
// payerType, payerAccountRef, totalBudgetMinor, startsAt, endsAt,
// displayMetadata, refereeRewardQuantity, bonusQuantity, tierEveryN,
// basketMatch, rewardBasketMatch. basketMatch {anyOf: {productCategory?,
// category1?, sku?, barcode?}, minLineAmount?, minQuantity?} is the product
// of the NTH_ITEM_DISCOUNT, FIXED_PRICE and BUNDLE templates;
// rewardBasketMatch the BUNDLE reward product. rewardQuantity is the bps for
// NTH_ITEM_DISCOUNT, the price of a group of 2 for FIXED_PRICE and the reward
// product's price for BUNDLE ("0" only there: the reward product is free).
// (POST /campaign-templates/campaigns)
func (c *WalletCampaigns) CreateFromTemplate(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "createCampaignFromTemplate", nil, nil, orEmpty(request), "")
}

// List — Campaigns. Filters: programId, kind. (GET /campaigns)
func (c *WalletCampaigns) List(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return c.wallet.page(ctx, "listCampaigns", nil, orEmpty(filters))
}

// Create — Creates a campaign with its first DRAFT version. Body: programId,
// name, asset; optional payerType, payerAccountRef, accrualTiming,
// accrualDelayDays, startsAt, endsAt, stackable, priority, exclusiveGroup,
// perOperationCapMinor, minTransactionAmountMinor, totalBudgetMinor,
// perUserCapMinor, displayMetadata, ruleSet, calculatorType, calculatorParams,
// kind, rewardForm, rewardTransferable, rewardExpiryDays, rewardConfig,
// rewardLimits, reviewTimeoutHours, reviewTimeoutAction, budgetAlertPercent,
// paidRewardOnReversal, rewardType, rewardOptions, variants, ownerMerchantId,
// rewardSpendScope, applyMode, redemptionChannel, partnerName.
// rewardSpendScope {categories?, merchants?, storeCodes?} limits where a
// SPENDABLE reward can be spent (lists AND, values in a list OR). applyMode:
// WalletCampaignApplyModes. redemptionChannel (COUPON only, fixed at
// creation): WalletCouponRedemptionChannels; PARTNER requires partnerName (at
// most 80). calculatorType: WalletCampaignCalculatorTypes. Campaign reads
// carry redemptionChannel and partnerName. (POST /campaigns)
func (c *WalletCampaigns) Create(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "createCampaign", nil, nil, orEmpty(request), "")
}

// Get — One campaign with its versions. (GET /campaigns/:campaignId)
func (c *WalletCampaigns) Get(ctx context.Context, campaignID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "getCampaign", map[string]string{"campaignId": campaignID}, nil, nil, "")
}

// Copy — Copies a campaign as a new DRAFT. Optional: name, startsAt, endsAt;
// nil sends {}. (POST /campaigns/:campaignId/copy)
func (c *WalletCampaigns) Copy(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "copyCampaign", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// CreateVersion — Adds a DRAFT version to a campaign. Optional: ruleSet,
// calculatorType, calculatorParams, rewardConfig, rewardSpendScope, applyMode
// (nothing is taken over from the previous version); nil sends {}. (POST
// /campaigns/:campaignId/versions)
func (c *WalletCampaigns) CreateVersion(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "createCampaignVersion", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// UpdateVersion — Changes a DRAFT version. Optional: ruleSet, calculatorType,
// calculatorParams, rewardConfig, rewardSpendScope (omitted: the draft's
// scope stays; {}: removed), applyMode; nil sends {}. (PATCH
// /campaign-versions/:versionId)
func (c *WalletCampaigns) UpdateVersion(ctx context.Context, versionID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "updateCampaignVersion", map[string]string{"versionId": versionID}, nil, orEmpty(request), "")
}

// SubmitVersion — Submits a DRAFT version for approval (a different person
// approves it in the panel). (POST /campaign-versions/:versionId/submit)
func (c *WalletCampaigns) SubmitVersion(ctx context.Context, versionID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "submitCampaignVersion", map[string]string{"versionId": versionID}, nil, nil, "")
}

// SetStatus — Pauses or ends a campaign (targetStatus PAUSED or ENDED). Body:
// targetStatus. (POST /campaigns/:campaignId/status)
func (c *WalletCampaigns) SetStatus(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "setCampaignStatus", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// Resume — Resumes a paused campaign on its approved version (PAUSED to
// ACTIVE); not a new go-live, which stays four-eyes. Refused when the end date
// has passed (409 WALLET_CAMPAIGN_ENDS_AT_PASSED) or the budget is used up
// (409 WALLET_CAMPAIGN_BUDGET_EXHAUSTED). (POST /campaigns/:campaignId/resume)
func (c *WalletCampaigns) Resume(ctx context.Context, campaignID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "resumeCampaign", map[string]string{"campaignId": campaignID}, nil, nil, "")
}

// UpdateDisplay — Replaces what the customer sees (displayMetadata). Body:
// displayMetadata (also i18n.<language>.terms[] up to 20 × 200, banner
// {enabled, order, imageUrl?}, actions [{type, label?, url?}], locations
// [{name, address?}]; at most 16 KB in all). (PUT
// /campaigns/:campaignId/display)
func (c *WalletCampaigns) UpdateDisplay(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "updateCampaignDisplay", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// UpdateEngagementSettings — Changes the reward type, reward options and
// variants. Optional: rewardType, rewardOptions, variants; nil sends {}. (PUT
// /campaigns/:campaignId/engagement-settings)
func (c *WalletCampaigns) UpdateEngagementSettings(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "updateCampaignEngagementSettings", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// UpdateCouponPaymentSettings — Turns payment-time use of a coupon campaign's
// coupons on or off, also on a live campaign. Body: usableAtPayment (bool);
// optional minPaymentAmountMinor (positive integer string, only when on;
// omitted = no minimum). Turning it on needs a cash reward and a named payer
// account. Answer: campaign, couponPayment. (PUT
// /campaigns/:campaignId/coupon-payment)
func (c *WalletCampaigns) UpdateCouponPaymentSettings(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "updateCampaignCouponPaymentSettings", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// RequestSponsorActivation — Asks the funding business to approve a
// business-funded campaign with a one-time code (answer: masked target). (POST
// /campaign-versions/:versionId/sponsor-activation)
func (c *WalletCampaigns) RequestSponsorActivation(ctx context.Context, versionID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "requestSponsorActivation", map[string]string{"versionId": versionID}, nil, nil, "")
}

// ResendSponsorCode — Resends the business approval code. (POST
// /sponsor-requests/:requestId/resend)
func (c *WalletCampaigns) ResendSponsorCode(ctx context.Context, requestID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "resendSponsorCode", map[string]string{"requestId": requestID}, nil, nil, "")
}

// ConfirmSponsorCode — Confirms with the code the business received; the
// budget is held and the campaign goes live. Body: code. (POST
// /sponsor-requests/:requestId/confirm)
func (c *WalletCampaigns) ConfirmSponsorCode(ctx context.Context, requestID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "confirmSponsorCode", map[string]string{"requestId": requestID}, nil, orEmpty(request), "")
}

// CancelSponsorRequest — Cancels a pending business approval. (POST
// /sponsor-requests/:requestId/cancel)
func (c *WalletCampaigns) CancelSponsorRequest(ctx context.Context, requestID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "cancelSponsorRequest", map[string]string{"requestId": requestID}, nil, nil, "")
}

// GetSponsorBudget — The budget held from the business wallet and its usage.
// (GET /campaigns/:campaignId/sponsor-budget)
func (c *WalletCampaigns) GetSponsorBudget(ctx context.Context, campaignID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "getSponsorBudget", map[string]string{"campaignId": campaignID}, nil, nil, "")
}

// IncreaseSponsorBudget — Raises the business-funded budget to
// newTotalBudgetMinor. Body: newTotalBudgetMinor. (POST
// /campaigns/:campaignId/sponsor-budget/increase)
func (c *WalletCampaigns) IncreaseSponsorBudget(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "increaseSponsorBudget", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// DecreaseSponsorBudget — Lowers the business-funded budget to
// newTotalBudgetMinor. Body: newTotalBudgetMinor. (POST
// /campaigns/:campaignId/sponsor-budget/decrease)
func (c *WalletCampaigns) DecreaseSponsorBudget(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "decreaseSponsorBudget", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// GetEngagementReport — Engagement report of a campaign. Filters: from, to.
// (GET /campaigns/:campaignId/engagement-report)
func (c *WalletCampaigns) GetEngagementReport(ctx context.Context, campaignID string, filters map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "getCampaignEngagementReport", map[string]string{"campaignId": campaignID}, orEmpty(filters), nil, "")
}

// RequestBudgetChange — Requests a new total budget for a live campaign you
// fund yourself (not business-funded); another authorised person approves it
// in the panel. Body: newBudgetMinor (positive integer string, not below spent
// + reserved), reason (3-400 characters). Returns change. (POST
// /campaigns/:campaignId/budget-changes)
func (c *WalletCampaigns) RequestBudgetChange(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "requestCampaignBudgetChange", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// ListBudgetChanges — Budget change requests of a campaign and their
// decisions, newest first, as changes. Filters: status (PENDING, APPLIED,
// REJECTED, CANCELLED), limit (1-100, default 20). (GET
// /campaigns/:campaignId/budget-changes)
func (c *WalletCampaigns) ListBudgetChanges(ctx context.Context, campaignID string, filters map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "listCampaignBudgetChanges", map[string]string{"campaignId": campaignID}, orEmpty(filters), nil, "")
}

// GetAnnouncement — The campaign announcement as announcement (null without
// one) and editable. (GET /campaigns/:campaignId/announcement)
func (c *WalletCampaigns) GetAnnouncement(ctx context.Context, campaignID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "getCampaignAnnouncement", map[string]string{"campaignId": campaignID}, nil, nil, "")
}

// SetAnnouncement — Saves the announcement sent once when the campaign first
// goes live (only before that). Body: channels (1-3 of IN_APP, EMAIL, SMS),
// audience (CAMPAIGN_ELIGIBLE or SEGMENT), segmentId (required with SEGMENT),
// title (1-160, one line), body (1-4000; at most 320 with SMS), optional sendAt
// (ISO 8601 with a time zone; sent at the later of first go-live and sendAt).
// (PUT /campaigns/:campaignId/announcement)
func (c *WalletCampaigns) SetAnnouncement(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "setCampaignAnnouncement", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// RemoveAnnouncement — Removes the announcement (only before the campaign
// first goes live). (DELETE /campaigns/:campaignId/announcement)
func (c *WalletCampaigns) RemoveAnnouncement(ctx context.Context, campaignID string) (json.RawMessage, error) {
	return c.wallet.data(ctx, "removeCampaignAnnouncement", map[string]string{"campaignId": campaignID}, nil, nil, "")
}

// PreviewAnnouncement — How many consenting customers the announcement would
// reach now: recipients, byChannel, scanned, capped. Same body as
// SetAnnouncement; saves nothing. (POST
// /campaigns/:campaignId/announcement/preview)
func (c *WalletCampaigns) PreviewAnnouncement(ctx context.Context, campaignID string, request map[string]any) (json.RawMessage, error) {
	return c.wallet.data(ctx, "previewCampaignAnnouncement", map[string]string{"campaignId": campaignID}, nil, orEmpty(request), "")
}

// ── Route invoker ────────────────────────────────────────────────────────

func (w *WalletClient) data(ctx context.Context, name string, params map[string]string, query, body map[string]any, key string) (json.RawMessage, error) {
	r, err := w.call(ctx, name, params, query, body, key)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

func (w *WalletClient) page(ctx context.Context, name string, params map[string]string, query map[string]any) (*CursorPage, error) {
	r, err := w.call(ctx, name, params, query, nil, "")
	if err != nil {
		return nil, err
	}
	return dataCursorPage(r, true), nil
}

// complete sends a Complete… route: the gateway's complete DTO requires
// operationId in the body as well (the path wins on the server), so it is
// added here; a different operationId in the body is refused.
func (w *WalletClient) complete(ctx context.Context, name, operationID string, request map[string]any, key string) (json.RawMessage, error) {
	body := maps.Clone(orEmpty(request))
	if given, ok := body["operationId"]; ok && given != nil && given != operationID {
		return nil, invalid("operationId in the body must match the operation being completed")
	}
	body["operationId"] = operationID
	return w.data(ctx, name, map[string]string{"operationId": operationID}, nil, body, key)
}

// call sends one route of WalletRoutes. The body and query are checked
// against the route before anything leaves the process.
func (w *WalletClient) call(ctx context.Context, name string, params map[string]string, query, body map[string]any, key string) (*Response, error) {
	return w.callWith(ctx, name, params, query, body, key, sendOptions{})
}

// callWith is call with transport options (the customer session routes:
// no 401 re-authentication, single send, X-Lunixi-End-User-Ip).
func (w *WalletClient) callWith(ctx context.Context, name string, params map[string]string, query, body map[string]any, key string, opts sendOptions) (*Response, error) {
	route := walletRoutes[name]
	path, err := fillRoutePath(route.Path, params)
	if err != nil {
		return nil, err
	}
	var values url.Values
	if query != nil {
		filters := query
		if rules, ok := walletRouteRules[name]; ok || len(route.RequiredQuery) > 0 {
			if filters, err = checkedQuery(name, route, rules, query); err != nil {
				return nil, err
			}
		}
		if values, err = routeQuery(name, route.Query, filters); err != nil {
			return nil, err
		}
	}
	request := Request{Method: route.Method, Path: path, Query: values}
	if route.Method != "GET" && route.Method != "DELETE" && (len(route.Required) > 0 || len(route.Optional) > 0) {
		payload, err := walletBody(name, route, body)
		if err != nil {
			return nil, err
		}
		request.Body = payload
	}
	switch {
	case route.IdempotencyKey:
		if key == "" {
			return nil, invalid("a stable Idempotency-Key is required for " + name + ". Reuse the same key when retrying the same operation")
		}
		if !validWalletIdempotency(key) {
			return nil, invalid("the wallet Idempotency-Key must be 1–128 printable ASCII characters without spaces")
		}
		request.IdempotencyKey = key
	case key != "" && route.OptionalIdempotencyKey:
		if !validWalletIdempotency(key) {
			return nil, invalid("the wallet Idempotency-Key must be 1–128 printable ASCII characters without spaces")
		}
		request.IdempotencyKey = key
	case key != "":
		return nil, invalid(name + " does not take an Idempotency-Key")
	}
	if route.Binary {
		opts.accept = walletQRImageAccept
	}
	return w.client.send(ctx, request, opts)
}

// walletBody checks a body against its route: nil members are dropped; an
// unknown field, a missing required field (nil or ""), an amount that is not
// minor-unit digit text and the row rules of the list bodies fail. The body
// is sent in the route's field order.
func walletBody(name string, route Route, body map[string]any) (orderedObject, error) {
	object, err := plainObject(body, name+" body")
	if err != nil {
		return nil, err
	}
	plain := compactNil(object)
	if err = checkFieldNames(name, plain, route.Required, route.Optional, presentValue); err != nil {
		return nil, err
	}
	if rules, ok := walletRouteRules[name]; ok {
		if plain, err = applyFieldRules(name, rules, plain); err != nil {
			return nil, err
		}
	}
	for _, field := range walletAmountFields {
		if value, ok := plain[field]; ok {
			if plain[field], err = walletAmount(name+"."+field, value); err != nil {
				return nil, err
			}
		}
	}
	if spec, ok := walletNestedFields[name]; ok {
		field := "rows"
		if name == "createBulkPayout" {
			field = "items"
		}
		if plain[field], err = walletRows(name+"."+field, spec, plain[field]); err != nil {
			return nil, err
		}
	}
	if _, ok := plain["customerContact"]; ok {
		if plain["customerContact"], err = walletCustomerContact(name, plain); err != nil {
			return nil, err
		}
	}
	if name == "createEndUser" {
		if err = walletEndUserPhone(name, plain); err != nil {
			return nil, err
		}
	}
	if slices.Contains(route.Fields(), "basketItems") {
		if err = walletBasket(name, plain); err != nil {
			return nil, err
		}
	}
	return orderedFields(plain, route.Fields()), nil
}

// walletEndUserPhone: phone is required for PERSONAL. A BUSINESS end user may
// be opened without it; then externalCustomerId is required (the wallet
// cannot be found by phone).
func walletEndUserPhone(name string, plain map[string]any) error {
	if phone, _ := plain["phone"].(string); strings.TrimSpace(phone) != "" {
		return nil
	}
	accountType, _ := plain["accountType"].(string)
	if accountType != WalletAccountTypeBusiness {
		return invalid(name + " requires phone for accountType " + accountType)
	}
	if external, _ := plain["externalCustomerId"].(string); strings.TrimSpace(external) == "" {
		return invalid(name + " requires externalCustomerId for a BUSINESS end user without phone")
	}
	return nil
}

func walletRows(label string, spec NestedFields, value any) ([]any, error) {
	rows, ok := value.([]any)
	if !ok || len(rows) == 0 {
		return nil, invalid(label + " must be a non-empty array")
	}
	fields := append(slices.Clone(spec.Required), spec.Optional...)
	out := make([]any, 0, len(rows))
	for i, entry := range rows {
		rowLabel := label + "[" + strconv.Itoa(i) + "]"
		row, ok := entry.(map[string]any)
		if !ok {
			return nil, invalid(rowLabel + " must be an object")
		}
		plain := compactNil(row)
		if err := checkFieldNames(rowLabel, plain, spec.Required, spec.Optional, presentValue); err != nil {
			return nil, err
		}
		if amount, ok := plain["amount"]; ok {
			text, err := walletAmount(rowLabel+".amount", amount)
			if err != nil {
				return nil, err
			}
			plain["amount"] = text
		}
		out = append(out, orderedFields(plain, fields))
	}
	return out, nil
}

// walletAmount: canonical positive minor units as digit text (at most 18
// digits); a number is refused rather than rounded.
func walletAmount(label string, value any) (string, error) {
	text, ok := value.(string)
	if !ok || !validMinor(text, true, false) || !walletAmountPattern.MatchString(text) {
		return "", invalid(label + ` must be minor units as digit text (e.g. "12550" for 125.50)`)
	}
	return text, nil
}

func orEmpty(object map[string]any) map[string]any {
	if object == nil {
		return map[string]any{}
	}
	return object
}

// optionalText sets field to value when value is not "".
func optionalText(object map[string]any, field, value string) map[string]any {
	if value != "" {
		object[field] = value
	}
	return object
}
