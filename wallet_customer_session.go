package lunixi

import (
	"context"
	"encoding/json"
	"strings"
)

// WalletCustomerSessions — the merchant-vouched customer session
// (/api/v1/wallet/customer-sessions). The end user must have been created
// with customerContact (otherwise 409 WALLET_CUSTOMER_NOT_ENROLLED). The
// code goes to that pinned contact over the channel the platform picks
// (there is no channel parameter); your signature replaces the password on
// first activation, never the code. The key needs
// wallet:customer-session:create and wallet:enduser:read; a missing one is
// always 403 auth.permission.forbidden (body required, missing).
//
//  1. Start sends the code and returns {challengeId, destinationMasked,
//     deliveryChannel, expiresAt, codeLength, resendAvailableAt,
//     passwordSetupRequired, otpPurpose}. An ACTIVE customer sends password
//     (the wallet password): signing in again, or an end user whose
//     enrollment answered LINKED_EXISTING (the code then goes to that
//     identity's own address).
//  2. Complete with the code (and newPassword when passwordSetupRequired)
//     returns the tokens; store them with WalletPortalClient.SaveSession.
//  3. Refresh rotates them; a WalletPortalClient does it for you, one at a
//     time per customer (a reused refresh token revokes the session).
//  4. Revoke ends this installation's access (user deleted, wallet
//     detached, credentials changed) — not on logout.
//
// Requests are maps with the gateway's field names, checked before sending
// (unknown fields such as otpChannel, endUserId or storeDisplayName are
// refused; programId and challengeId are UUIDs; clientInstanceId, clientLabel,
// locale, password, newPassword, code and refreshToken follow the gateway
// formats). All five calls are sent once: no automatic retry after a
// transport error or a 5xx (a code e-mail must not go out twice, a code or a
// refresh token must not be burnt), and a 401 is a verdict on the request
// (wrong password, binding), never answered by sending again. Errors are
// typed: *WalletCustomerSessionError, *WalletCustomerSessionNotIssuedError,
// *WalletCustomerRevokeIncompleteError, *WalletCustomerUpstreamError (502
// AUTH_UPSTREAM_ERROR), otherwise *APIError.
type WalletCustomerSessions struct{ wallet *WalletClient }

// WalletCustomerSessionOptions are the per-call options of the customer
// session routes. EndUserIP is sent as X-Lunixi-End-User-Ip (the end user's
// IPv4 or IPv6 address as you saw it; a signal only, not signed).
type WalletCustomerSessionOptions struct {
	EndUserIP string
}

// Start sends the code to the pinned contact (programId, externalCustomerId,
// clientInstanceId, clientLabel, locale, optional password). The
// Idempotency-Key is required.
func (s *WalletCustomerSessions) Start(ctx context.Context, request map[string]any, idempotencyKey string, options ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	return s.send(ctx, "startCustomerSession", nil, orEmpty(request), idempotencyKey, options)
}

// Resend sends the same challenge's code again (programId,
// externalCustomerId, clientInstanceId, challengeId, optional locale);
// resendAvailableAt of the start answer tells when. idempotencyKey "" sends
// none.
func (s *WalletCustomerSessions) Resend(ctx context.Context, request map[string]any, idempotencyKey string, options ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	return s.send(ctx, "resendCustomerSession", nil, orEmpty(request), idempotencyKey, options)
}

// Complete consumes the code (programId, externalCustomerId,
// clientInstanceId, challengeId, code, optional newPassword, locale) and
// returns {accessToken, refreshToken, sessionId, expiresIn,
// refreshExpiresAt, …}. The code is consumed on the first answer. *WalletCustomerSessionNotIssuedError (503)
// means no session was opened; start again. idempotencyKey "" sends none.
func (s *WalletCustomerSessions) Complete(ctx context.Context, request map[string]any, idempotencyKey string, options ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	return s.send(ctx, "completeCustomerSession", nil, orEmpty(request), idempotencyKey, options)
}

// Refresh rotates the tokens; signed with the key that opened the session.
// Sending a refresh token the gateway already rotated again revokes the
// session (ErrWalletCustomerRefreshReused). Prefer a
// WalletPortalClient, which serialises refreshes per customer.
func (s *WalletCustomerSessions) Refresh(ctx context.Context, refreshToken string, options ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	return s.send(ctx, "refreshCustomerSession", nil, map[string]any{"refreshToken": refreshToken}, "", options)
}

// Revoke ends this installation's access: target is programId,
// externalCustomerId, clientInstanceId and optional reason
// (WalletCustomerSessionRevokeReason…, default WALLET_DETACHED), sent as the
// query of a signed DELETE. Only this installation's device and its
// sessions are revoked; the wallet link stays. Answer {revoked: true}.
// Idempotent: *WalletCustomerRevokeIncompleteError (503) means send the same
// call again.
func (s *WalletCustomerSessions) Revoke(ctx context.Context, target map[string]any, options ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	return s.send(ctx, "revokeCustomerSession", orEmpty(target), nil, "", options)
}

// send sends a customer session route once (no retry after a transport
// error, 429 or 5xx: a code e-mail must not go out twice, a code or a
// refresh token must not be burnt), without 401 re-authentication, with
// typed session errors.
func (s *WalletCustomerSessions) send(ctx context.Context, name string, query, body map[string]any, key string, options []WalletCustomerSessionOptions) (json.RawMessage, error) {
	opts := sendOptions{noReauth: true, noRetry: true}
	for _, option := range options {
		if option.EndUserIP == "" {
			continue
		}
		ip, err := walletEndUserIP(option.EndUserIP)
		if err != nil {
			return nil, err
		}
		opts.endUserIP = ip
	}
	r, err := s.wallet.callWith(ctx, name, nil, query, body, key, opts)
	if err != nil {
		return nil, toCustomerSessionError(err, "", false)
	}
	return r.Data, nil
}

// walletCustomerContact checks customerContact of createEndUser: only email
// (trimmed, at most 160 characters, an e-mail address), with
// externalCustomerId and accountType PERSONAL. It pins the address the
// customer session code goes to; it cannot be changed through the API
// later.
func walletCustomerContact(name string, plain map[string]any) (map[string]any, error) {
	contact, ok := plain["customerContact"].(map[string]any)
	if !ok {
		return nil, invalid(name + ".customerContact must be an object")
	}
	fields := compactNil(contact)
	var unknown []string
	for key := range fields {
		if !containsString(walletCustomerContactFields, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		return nil, invalid(name + ".customerContact does not accept " + strings.Join(unknown, ", ") + " (only email)")
	}
	email, _ := fields["email"].(string)
	email = strings.TrimSpace(email)
	if email == "" || utf16Length(email) > WalletCustomerContactEmailMax || !walletContactEmailRegex.MatchString(email) {
		return nil, invalid(name + ".customerContact.email must be an e-mail address of at most 160 characters")
	}
	if external, _ := plain["externalCustomerId"].(string); strings.TrimSpace(external) == "" {
		return nil, invalid(name + " requires externalCustomerId with customerContact")
	}
	if plain["accountType"] != WalletAccountTypePersonal {
		return nil, invalid(name + " takes customerContact only with accountType PERSONAL")
	}
	return map[string]any{"email": email}, nil
}
