package lunixi

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"net/url"
	"strings"
	"time"
)

// DefaultWalletRefreshSkew is how long before expiry a portal access token
// is refreshed.
const DefaultWalletRefreshSkew = 30 * time.Second

const walletCustomerKeyMax = 512

// WalletPortalConfig configures WalletClient.Portal. CustomerKey names the
// customer in TokenStore (for example programID + ":" + externalCustomerID,
// at most 512 characters). RefreshSkew is how long before expiry the access
// token is refreshed: 0 means DefaultWalletRefreshSkew, at most 10 minutes.
// EndUserIP (optional) is the customer's IP as your server saw it (IPv4 or
// IPv6), sent on every portal call as X-Lunixi-End-User-Ip — a signal for
// 3-D Secure and fraud checks, never signed.
type WalletPortalConfig struct {
	CustomerKey string
	TokenStore  WalletCustomerTokenStore
	RefreshSkew time.Duration
	EndUserIP   string
}

// WalletPortalClient calls the customer's own wallet portal routes
// (/api/portal/v1/wallet/me/* and the wallet e-mail change,
// /api/portal/v1/wallet/auth/email-change*) with the merchant-vouched
// session stored under one customer key.
//
// Every call sends Authorization: Bearer <accessToken> and the Ed25519
// signature of this client's key; the merchant access token is never sent.
// The access token is refreshed when it expires within RefreshSkew or when
// the gateway answers 401 AUTH_CUSTOMER_SESSION_INVALID (the request is then
// sent once more with the new token: it was refused before any work was
// done).
//
// Errors: *WalletCustomerSessionError with ErrWalletCustomerSessionExpired
// or ErrWalletCustomerRefreshReused (SessionEnded: the stored tokens are
// deleted; start a new session), ErrWalletCustomerSessionBinding (signed
// with another key than the one that opened the session), otherwise the
// gateway's *APIError.
//
// Request bodies are taken as given and checked against WalletPortalRoutes:
// an unknown field (channel, otpChannel …) or an Idempotency-Key on a route
// that takes none is refused before sending; nothing is dropped silently.
//
// Money moves in two steps as on the merchant API: InitiateW2W and PayQR
// return {operationId, integrityHash, nonce, otpRequired, stepUpRequired,
// …}; when a step-up is required, StartOperationStepUp sends a code bound to
// the operation and VerifyOperationStepUp returns the single-use
// trustedActionToken for CompleteW2W / CompleteQRPay.
type WalletPortalClient struct {
	wallet      *WalletClient
	customerKey string
	store       WalletCustomerTokenStore
	skew        int64
	endUserIP   string
}

// WalletCustomerSessionInfo is what SaveSession stored (epoch seconds).
type WalletCustomerSessionInfo struct {
	SessionID        string
	ExpiresAt        int64
	RefreshExpiresAt int64
}

// Portal returns the portal client of one customer. The refresh lock is
// shared by every portal client of this Client.
func (w *WalletClient) Portal(config WalletPortalConfig) (*WalletPortalClient, error) {
	key := config.CustomerKey
	if strings.TrimSpace(key) == "" || len(key) > walletCustomerKeyMax {
		return nil, invalid("CustomerKey must be a non-empty string of at most 512 characters")
	}
	if config.TokenStore == nil {
		return nil, invalid("TokenStore must implement Get, Set and Delete")
	}
	skew := config.RefreshSkew
	if skew == 0 {
		skew = DefaultWalletRefreshSkew
	}
	if skew < 0 || skew > 10*time.Minute {
		return nil, invalid("RefreshSkew must be between 0 and 10 minutes")
	}
	ip := ""
	if config.EndUserIP != "" {
		checked, err := walletEndUserIP(config.EndUserIP)
		if err != nil {
			return nil, err
		}
		ip = checked
	}
	return &WalletPortalClient{wallet: w, customerKey: key, store: config.TokenStore, skew: int64(skew / time.Second), endUserIP: ip}, nil
}

// CustomerKey is the key the session is stored under.
func (p *WalletPortalClient) CustomerKey() string { return p.customerKey }

// EndUserIP is the X-Lunixi-End-User-Ip sent on every call ("" for none).
func (p *WalletPortalClient) EndUserIP() string { return p.endUserIP }

// WithEndUserIP returns the same portal client (same customer, store and
// refresh margin) that sends X-Lunixi-End-User-Ip on every call; "" sends
// none.
func (p *WalletPortalClient) WithEndUserIP(endUserIP string) (*WalletPortalClient, error) {
	copied := *p
	copied.endUserIP = ""
	if endUserIP != "" {
		checked, err := walletEndUserIP(endUserIP)
		if err != nil {
			return nil, err
		}
		copied.endUserIP = checked
	}
	return &copied, nil
}

// ── Session record ─────────────────────────────────────────────────────

// SaveSession stores the answer of CustomerSessions.Complete (or of a
// refresh you made yourself) for this customer.
func (p *WalletPortalClient) SaveSession(ctx context.Context, issued json.RawMessage) (*WalletCustomerSessionInfo, error) {
	record, err := p.wallet.tokens.save(ctx, p.customerKey, p.store, issued)
	if err != nil {
		return nil, err
	}
	return &WalletCustomerSessionInfo{SessionID: record.SessionID, ExpiresAt: record.ExpiresAt, RefreshExpiresAt: record.RefreshExpiresAt}, nil
}

// HasSession reports whether a session is stored whose refresh token has
// not expired.
func (p *WalletPortalClient) HasSession(ctx context.Context) (bool, error) {
	record, err := p.store.Get(ctx, p.customerKey)
	if err != nil {
		return false, err
	}
	return record != nil && record.RefreshExpiresAt > p.wallet.tokens.clock(), nil
}

// ForgetSession deletes the stored tokens (your logout). It does not revoke
// anything at the gateway; revoke this installation's access with
// CustomerSessions.Revoke.
func (p *WalletPortalClient) ForgetSession(ctx context.Context) error {
	return p.store.Delete(ctx, p.customerKey)
}

// ── Account ────────────────────────────────────────────────────────────

// GetMe reads the identity, program and wallet provisioning state.
func (p *WalletPortalClient) GetMe(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "getMe", nil, nil, nil, "")
}

// GetBalances reads the balances of the customer's accounts.
func (p *WalletPortalClient) GetBalances(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "getBalances", nil, nil, nil, "")
}

// ListWallets lists the customer's wallets.
func (p *WalletPortalClient) ListWallets(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "listWallets", nil, nil, nil, "")
}

// GetLimits reads limit usage; operationType and currency ("" for none)
// narrow the answer.
func (p *WalletPortalClient) GetLimits(ctx context.Context, operationType, currency string) (json.RawMessage, error) {
	return p.data(ctx, "getLimits", nil, map[string]any{"operationType": operationType, "currency": currency}, nil, "")
}

// GetKycLevel reads the current and effective KYC level and what each level
// unlocks.
func (p *WalletPortalClient) GetKycLevel(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "getKycLevel", nil, nil, nil, "")
}

// ── Operations ─────────────────────────────────────────────────────────

// ListOperations lists the customer's operations. Filters: operationType,
// createdFrom, createdTo, search, statuses (a list or comma-separated text,
// at most 12), walletAccountId, status, limit (1–100), cursor.
func (p *WalletPortalClient) ListOperations(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	r, err := p.send(ctx, "listOperations", nil, orEmpty(filters), nil, "")
	if err != nil {
		return nil, err
	}
	return dataCursorPage(r, true), nil
}

// IterateOperations yields every operation matching the filters.
func (p *WalletPortalClient) IterateOperations(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, p.ListOperations)
}

// GetOperation reads one operation.
func (p *WalletPortalClient) GetOperation(ctx context.Context, operationID string) (json.RawMessage, error) {
	return p.data(ctx, "getOperation", map[string]string{"operationId": operationID}, nil, nil, "")
}

// GetOperationReceipt reads the receipt of one operation.
func (p *WalletPortalClient) GetOperationReceipt(ctx context.Context, operationID string) (json.RawMessage, error) {
	return p.data(ctx, "getOperationReceipt", map[string]string{"operationId": operationID}, nil, nil, "")
}

// ── Top-up ─────────────────────────────────────────────────────────────

// StartCardTopup starts a card top-up into one of the customer's accounts
// (creditWalletAccountId, amount, currency, optional fundingCardId,
// returnUrl, buyer, billingAddress, shippingAddress). Render the answer's
// form or follow its 3-D Secure redirect; the wallet is credited when the
// card payment completes. The key is required.
func (p *WalletPortalClient) StartCardTopup(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "startCardTopup", nil, nil, orEmpty(request), idempotencyKey)
}

// GetTopup reads a top-up.
func (p *WalletPortalClient) GetTopup(ctx context.Context, operationID string) (json.RawMessage, error) {
	return p.data(ctx, "getTopup", map[string]string{"operationId": operationID}, nil, nil, "")
}

// ── Wallet-to-wallet transfer ──────────────────────────────────────────

// QuoteW2W quotes a transfer (sourceWalletAccountId, amount, currency,
// optional easyAddressResolutionId, destinationWalletNo, destinationPhone,
// paymentPurpose).
func (p *WalletPortalClient) QuoteW2W(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return p.data(ctx, "quoteW2W", nil, nil, orEmpty(request), "")
}

// InitiateW2W starts a transfer (the quote fields plus feeQuoteToken from the
// quote, scheduleVersionId, locale). The key is required.
func (p *WalletPortalClient) InitiateW2W(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "initiateW2W", nil, nil, orEmpty(request), idempotencyKey)
}

// CompleteW2W commits a transfer: integrityHash and nonce from InitiateW2W,
// plus otpCode and/or trustedActionToken. The key is required.
func (p *WalletPortalClient) CompleteW2W(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "completeW2W", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// ── Step-up (wallet password + operation code) ─────────────────────────

// StartOperationStepUp checks the wallet password and sends a code bound to
// this operation (its amount and beneficiary): request is {password,
// locale?}. The key (8–100 of [A-Za-z0-9_-]) is required. Answer:
// {requiresOtp, otpPurpose, otpChallengeId, otpExpiresAt, otpCodeLength,
// otpResendAvailableAt, destinationMasked}.
func (p *WalletPortalClient) StartOperationStepUp(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "startOperationStepUp", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// VerifyOperationStepUp checks the code: request is {challengeId, code (6–10
// digits)}. Returns {operationId, trustedActionToken, expiresAt}: the token
// is single-use and short-lived. The route takes no Idempotency-Key: pass ""
// (any other key is refused before sending).
func (p *WalletPortalClient) VerifyOperationStepUp(ctx context.Context, operationID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "verifyOperationStepUp", map[string]string{"operationId": operationID}, nil, orEmpty(request), idempotencyKey)
}

// ── QR payment ─────────────────────────────────────────────────────────

// PayQR pays a scanned QR (payload, sourceWalletAccountId, optional amount
// for a static QR only, locale, priceQuoteId — the quoteId of PriceQRPay, at
// most 128). The key is required.
func (p *WalletPortalClient) PayQR(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "payQr", nil, nil, orEmpty(request), idempotencyKey)
}

// PriceQRPay asks for the instant discount offer of a business dynamic QR
// before paying it (POST /me/qr/pay/price: payload, sourceWalletAccountId); a
// printed static QR is refused. The answer has the shape of the merchant
// Payments.PriceBasket (quoteId, currency, amount, discountTotal,
// payableAmount, expiresAt, discounts); send quoteId to PayQR as
// priceQuoteId. The route takes no Idempotency-Key.
func (p *WalletPortalClient) PriceQRPay(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	return p.data(ctx, "priceQrPay", nil, nil, orEmpty(request), "")
}

// CompleteQRPay commits a QR payment: operationId, integrityHash and nonce
// from PayQR, plus otpCode and/or trustedActionToken. The key is required.
func (p *WalletPortalClient) CompleteQRPay(ctx context.Context, qrID string, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "completeQrPay", map[string]string{"qrId": qrID}, nil, orEmpty(request), idempotencyKey)
}

// ── Payment code (shown at the till) ───────────────────────────────────

// MintPaymentCode mints a payment code; the plain code is only in this
// answer and a new code revokes the previous one.
func (p *WalletPortalClient) MintPaymentCode(ctx context.Context, currency string) (json.RawMessage, error) {
	return p.data(ctx, "mintPaymentCode", nil, nil, map[string]any{"currency": currency}, "")
}

// RevokePaymentCode revokes the current payment code.
func (p *WalletPortalClient) RevokePaymentCode(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "revokePaymentCode", nil, nil, nil, "")
}

// ── Loyalty, cashback, tier ────────────────────────────────────────────

// ListLoyaltyPrograms lists the loyalty programs.
func (p *WalletPortalClient) ListLoyaltyPrograms(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "listLoyaltyPrograms", nil, nil, nil, "")
}

// GetLoyaltyBalance reads the points balance of a program; lotLimit (1–500,
// 0 for the default) limits the lots listed.
func (p *WalletPortalClient) GetLoyaltyBalance(ctx context.Context, loyaltyProgramID string, lotLimit int) (json.RawMessage, error) {
	return p.data(ctx, "getLoyaltyBalance", nil, map[string]any{"loyaltyProgramId": loyaltyProgramID, "lotLimit": optionalInt(lotLimit)}, nil, "")
}

// GetLoyaltyHistory reads the points history of a program; limit (1–200, 0
// for the default).
func (p *WalletPortalClient) GetLoyaltyHistory(ctx context.Context, loyaltyProgramID string, limit int) (json.RawMessage, error) {
	return p.data(ctx, "getLoyaltyHistory", nil, map[string]any{"loyaltyProgramId": loyaltyProgramID, "limit": optionalInt(limit)}, nil, "")
}

// RedeemLoyaltyPoints redeems points (digit text) into a wallet account; the
// key (8–128 characters) is sent in the body as idempotencyKey.
func (p *WalletPortalClient) RedeemLoyaltyPoints(ctx context.Context, loyaltyProgramID, walletAccountID, points, idempotencyKey string) (json.RawMessage, error) {
	if idempotencyKey == "" {
		return nil, invalid("a stable Idempotency-Key is required for redeemLoyaltyPoints. Reuse the same key when retrying the same operation")
	}
	return p.data(ctx, "redeemLoyaltyPoints", nil, nil, map[string]any{"loyaltyProgramId": loyaltyProgramID, "walletAccountId": walletAccountID, "points": points, "idempotencyKey": idempotencyKey}, "")
}

// GetCashback reads the cashback history; limit 0 for the default.
func (p *WalletPortalClient) GetCashback(ctx context.Context, limit int) (json.RawMessage, error) {
	return p.data(ctx, "getCashback", nil, map[string]any{"limit": optionalInt(limit)}, nil, "")
}

// GetTier reads the customer's tier.
func (p *WalletPortalClient) GetTier(ctx context.Context) (json.RawMessage, error) {
	return p.data(ctx, "getTier", nil, nil, nil, "")
}

// ── Phone verification (SMS) ───────────────────────────────────────────

// StartPhoneVerification sends a code by SMS to the identity's phone: request
// is {locale?} (nil sends {}, signed). Answer: {phoneVerified:
// false, challengeId, destinationMasked, deliveryChannel: "SMS", expiresAt,
// codeLength, resendAvailableAt}, or {phoneVerified: true, phoneVerifiedAt}
// when it is already verified (no code is sent). 503
// AUTH_OTP_CHANNEL_UNAVAILABLE while the SMS channel is off. idempotencyKey
// is optional ("" sends none): 16–64 of [A-Za-z0-9_-].
func (p *WalletPortalClient) StartPhoneVerification(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "startPhoneVerification", nil, nil, orEmpty(request), idempotencyKey)
}

// CompletePhoneVerification checks the code: request is {challengeId, code
// (4–10 digits)}. Returns {phoneVerified: true, phoneVerifiedAt}. Only the
// session that started it can complete it. The route takes no
// Idempotency-Key: pass "" (any other key is refused before sending).
func (p *WalletPortalClient) CompletePhoneVerification(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "completePhoneVerification", nil, nil, orEmpty(request), idempotencyKey)
}

// ── Wallet e-mail change ─────────────────────────────────────────────────

// StartEmailChange starts changing the wallet's e-mail address (the address
// codes go to): request is {newEmail, password, locale?} — the wallet
// password is checked and a code goes to the CURRENT address. The key (16-64
// of [A-Za-z0-9_-]) is required: a repeated start with the same key is the
// same request. Answer: {changeId, phase: "CURRENT", targetMasked,
// destinationMasked, otpChallengeId, otpExpiresAt, otpCodeLength,
// otpResendAvailableAt, expiresAt, reauthRequired}.
func (p *WalletPortalClient) StartEmailChange(ctx context.Context, request map[string]any, idempotencyKey string) (json.RawMessage, error) {
	return p.data(ctx, "startEmailChange", nil, nil, orEmpty(request), idempotencyKey)
}

// GetEmailChange reads a change request: changeId, phase (CURRENT, NEW,
// COMPLETED, CANCELLED, EXPIRED) and the masked addresses.
func (p *WalletPortalClient) GetEmailChange(ctx context.Context, changeID string) (json.RawMessage, error) {
	return p.data(ctx, "getEmailChange", map[string]string{"changeId": changeID}, nil, nil, "")
}

// ResendEmailChange sends the code of the current phase again: request is
// {locale?} (nil sends {}, signed).
func (p *WalletPortalClient) ResendEmailChange(ctx context.Context, changeID string, request map[string]any) (json.RawMessage, error) {
	return p.data(ctx, "resendEmailChange", map[string]string{"changeId": changeID}, nil, orEmpty(request), "")
}

// VerifyCurrentEmailChange checks the code sent to the current address:
// request is {code, locale?} (6-10 digits); then a code goes to the new
// address (phase: NEW).
func (p *WalletPortalClient) VerifyCurrentEmailChange(ctx context.Context, changeID string, request map[string]any) (json.RawMessage, error) {
	return p.data(ctx, "verifyCurrentEmailChange", map[string]string{"changeId": changeID}, nil, orEmpty(request), "")
}

// CompleteEmailChange checks the code sent to the new address: request is
// {code, locale?}. On success the answer carries reauthRequired: true: the
// platform ends the customer's sessions, so the stored tokens are deleted
// here and the customer signs in again (codes now go to the new address).
func (p *WalletPortalClient) CompleteEmailChange(ctx context.Context, changeID string, request map[string]any) (json.RawMessage, error) {
	answer, err := p.data(ctx, "completeEmailChange", map[string]string{"changeId": changeID}, nil, orEmpty(request), "")
	if err != nil {
		return nil, err
	}
	var result struct {
		ReauthRequired bool `json:"reauthRequired"`
	}
	if json.Unmarshal(answer, &result) == nil && result.ReauthRequired {
		if err := p.store.Delete(ctx, p.customerKey); err != nil {
			return answer, err
		}
	}
	return answer, nil
}

// ── Route invoker ────────────────────────────────────────────────────────

// data sends a route and returns the envelope's data.
func (p *WalletPortalClient) data(ctx context.Context, name string, params map[string]string, query, body map[string]any, key string) (json.RawMessage, error) {
	r, err := p.send(ctx, name, params, query, body, key)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

// send sends one route of WalletPortalRoutes with the customer's bearer
// token and the client's signature, checked before sending. A 401
// AUTH_CUSTOMER_SESSION_INVALID (access token expired or rotated elsewhere)
// refreshes once and sends again; if the fresh token is refused too, the
// session was revoked: the record is deleted.
func (p *WalletPortalClient) send(ctx context.Context, name string, params map[string]string, query, body map[string]any, key string) (*Response, error) {
	request, err := walletPortalRequest(name, params, query, body, key)
	if err != nil {
		return nil, err
	}
	tokens := p.wallet.tokens
	token, err := tokens.accessToken(ctx, p.customerKey, p.store, p.skew)
	if err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		r, err := p.wallet.client.send(ctx, request, sendOptions{bearer: token, endUserIP: p.endUserIP})
		if err == nil {
			return r, nil
		}
		var api *APIError
		expired := errors.As(err, &api) && api.StatusCode == 401 && api.Code == WalletCustomerSessionCodeCustomerSessionInvalid
		if expired && attempt == 0 {
			record, refreshErr := tokens.refresh(ctx, p.customerKey, p.store, token)
			if refreshErr != nil {
				return nil, refreshErr
			}
			token = record.AccessToken
			continue
		}
		typed := toCustomerSessionError(err, p.customerKey, expired)
		var session *WalletCustomerSessionError
		if errors.As(typed, &session) && session.SessionEnded {
			if deleteErr := p.store.Delete(ctx, p.customerKey); deleteErr != nil {
				return nil, errors.Join(typed, deleteErr)
			}
		}
		return nil, typed
	}
}

// walletPortalRequest builds the checked request of a portal route.
func walletPortalRequest(name string, params map[string]string, query, body map[string]any, key string) (Request, error) {
	route := walletPortalRoutes[name]
	path, err := fillRoutePath(route.Path, params)
	if err != nil {
		return Request{}, err
	}
	request := Request{Method: route.Method, Path: path}
	if query != nil {
		filters, err := checkedQuery(name, route, walletPortalRules[name], query)
		if err != nil {
			return Request{}, err
		}
		var values url.Values
		if values, err = routeQuery(name, route.Query, filters); err != nil {
			return Request{}, err
		}
		request.Query = values
	}
	if route.Method == "POST" && (len(route.Required) > 0 || len(route.Optional) > 0) {
		payload, err := walletPortalBody(name, route, body)
		if err != nil {
			return Request{}, err
		}
		request.Body = payload
	} else if body != nil {
		return Request{}, invalid(name + " takes no body")
	}
	switch {
	case route.IdempotencyKey:
		if key == "" {
			return Request{}, invalid("a stable Idempotency-Key is required for " + name + ". Reuse the same key when retrying the same operation")
		}
		if request.IdempotencyKey, err = walletKey(name, key, walletPortalKeyPatterns[name]); err != nil {
			return Request{}, err
		}
	case key != "" && route.OptionalIdempotencyKey:
		if request.IdempotencyKey, err = walletKey(name, key, walletPortalKeyPatterns[name]); err != nil {
			return Request{}, err
		}
	case key != "":
		return Request{}, invalid(name + " does not take an Idempotency-Key")
	}
	return request, nil
}

// walletPortalBody checks a body against its portal route: nil members are
// dropped; unknown fields, missing required fields, the field rules, the
// pass-through objects and minor-unit amounts are checked. The body is sent
// in the route's field order ({} when nothing is set).
func walletPortalBody(name string, route Route, body map[string]any) (orderedObject, error) {
	object, err := plainObject(body, name+" body")
	if err != nil {
		return nil, err
	}
	plain := compactNil(object)
	if err = checkFieldNames(name, plain, route.Required, route.Optional, presentValue); err != nil {
		return nil, err
	}
	if rules, ok := walletPortalRules[name]; ok {
		if plain, err = applyFieldRules(name, rules, plain); err != nil {
			return nil, err
		}
	}
	for _, field := range walletPortalPassThrough[name] {
		if value, ok := plain[field]; ok {
			if _, isObject := value.(map[string]any); !isObject {
				return nil, invalid(name + "." + field + " must be an object")
			}
		}
	}
	for _, field := range walletAmountFields {
		if value, ok := plain[field]; ok {
			if plain[field], err = walletAmount(name+"."+field, value); err != nil {
				return nil, err
			}
		}
	}
	return orderedFields(plain, route.Fields()), nil
}

// optionalInt: 0 is "not given" (nil, left out of the query).
func optionalInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}
