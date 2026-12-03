package lunixi

import (
	"errors"
	"fmt"
)

// Kinds of WalletCustomerSessionError; match them with errors.Is.
var (
	// ErrWalletCustomerSessionBinding: 401 AUTH_SESSION_BINDING_MISMATCH (the
	// request was signed by another key or tenant than the one that opened
	// the session) or AUTH_SESSION_BINDING_REQUIRED. The session is not
	// burned (SessionEnded is false); the request was made with the wrong
	// key.
	ErrWalletCustomerSessionBinding = errors.New("lunixi: wallet customer session is bound to another key")
	// ErrWalletCustomerRefreshReused: 401 AUTH_REFRESH_REUSED, a refresh token
	// that was already rotated was sent again. The gateway has revoked the
	// whole session; start a new one.
	ErrWalletCustomerRefreshReused = errors.New("lunixi: wallet customer refresh token reused; the session is revoked")
	// ErrWalletCustomerSessionExpired: the session can no longer be used
	// (expired, revoked, refresh token invalid, re-authentication required,
	// or no session stored for the customer: StatusCode 0). Start a new
	// session.
	ErrWalletCustomerSessionExpired = errors.New("lunixi: wallet customer session ended")
)

// WalletCustomerSessionError is an error of the merchant-vouched wallet
// customer session (the /api/v1/wallet/customer-sessions routes and the
// portal calls made with its tokens). errors.Is tells the kind
// (ErrWalletCustomerSessionBinding, ErrWalletCustomerRefreshReused,
// ErrWalletCustomerSessionExpired); a 409 AUTH_REFRESH_IN_PROGRESS that
// another process did not finish in time matches none of them
// (SessionEnded false: retry shortly). The gateway's *APIError is
// reachable with errors.As (nil cause for a missing stored session).
//
// SessionEnded is true when the session can no longer be used and the
// customer has to start a new one (CustomerSessions.Start); through a
// WalletPortalClient the stored tokens of CustomerKey are already deleted
// then.
type WalletCustomerSessionError struct {
	StatusCode   int
	Code         string
	RequestID    string
	SessionEnded bool
	CustomerKey  string
	kind         error
	cause        error
}

func (e *WalletCustomerSessionError) Error() string {
	reason := "wallet customer session error"
	if e.kind != nil {
		reason = e.kind.Error()
	}
	return fmt.Sprintf("%s (HTTP %d, code %s)", reason, e.StatusCode, e.Code)
}

// Is reports the error's kind.
func (e *WalletCustomerSessionError) Is(target error) bool { return e.kind != nil && target == e.kind }

func (e *WalletCustomerSessionError) Unwrap() error { return e.cause }

// WalletCustomerSessionNotIssuedError: 503
// WALLET_CUSTOMER_SESSION_NOT_ISSUED. The code was accepted and consumed but
// no session was opened. Do not retry the completion; start a new session.
type WalletCustomerSessionNotIssuedError struct {
	StatusCode int
	Code       string
	RequestID  string
	cause      error
}

func (e *WalletCustomerSessionNotIssuedError) Error() string {
	return fmt.Sprintf("lunixi: wallet customer session was not issued; start a new session (HTTP %d, code %s)", e.StatusCode, e.Code)
}

func (e *WalletCustomerSessionNotIssuedError) Unwrap() error { return e.cause }

// WalletCustomerRevokeIncompleteError: 503 WALLET_CUSTOMER_REVOKE_INCOMPLETE.
// The revocation was recorded but closing the access did not finish. Send
// the same Revoke again (it is idempotent: an already revoked installation
// answers 200).
type WalletCustomerRevokeIncompleteError struct {
	StatusCode int
	Code       string
	RequestID  string
	cause      error
}

func (e *WalletCustomerRevokeIncompleteError) Error() string {
	return fmt.Sprintf("lunixi: wallet customer session revoke incomplete; send it again (HTTP %d, code %s)", e.StatusCode, e.Code)
}

func (e *WalletCustomerRevokeIncompleteError) Unwrap() error { return e.cause }

// WalletCustomerUpstreamError: 502 AUTH_UPSTREAM_ERROR on a customer session
// route. The auth service answered a code outside the contract (no details
// are returned). A service error, not a verdict on the request and not an
// ended session: the SDK never sends it again by itself (the customer
// session calls are sent once); do not change the request, and send the same
// call again later if you want to (it may be temporary).
type WalletCustomerUpstreamError struct {
	StatusCode int
	Code       string
	RequestID  string
	cause      error
}

func (e *WalletCustomerUpstreamError) Error() string {
	return fmt.Sprintf("lunixi: wallet customer session service error (HTTP %d, code %s)", e.StatusCode, e.Code)
}

func (e *WalletCustomerUpstreamError) Unwrap() error { return e.cause }

// walletSessionEndedCodes: after these the session cannot be used any more.
var walletSessionEndedCodes = []string{
	WalletCustomerSessionCodeSessionExpired,
	WalletCustomerSessionCodeRefreshInvalid,
	WalletCustomerSessionCodeCustomerReauthRequired,
	WalletCustomerSessionCodeDeviceReverifyRequired,
}

// toCustomerSessionError turns a gateway error of a customer session route
// or portal call into the typed session error; other errors are returned
// unchanged. sessionEnded forces an ended session (a portal token refused
// right after a refresh).
func toCustomerSessionError(err error, customerKey string, sessionEnded bool) error {
	var typed *WalletCustomerSessionError
	if errors.As(err, &typed) {
		if typed.CustomerKey == "" {
			typed.CustomerKey = customerKey
		}
		return err
	}
	var notIssued *WalletCustomerSessionNotIssuedError
	var incomplete *WalletCustomerRevokeIncompleteError
	var upstream *WalletCustomerUpstreamError
	if errors.As(err, &notIssued) || errors.As(err, &incomplete) || errors.As(err, &upstream) {
		return err
	}
	var api *APIError
	if !errors.As(err, &api) {
		return err
	}
	session := func(kind error, ended bool) error {
		return &WalletCustomerSessionError{StatusCode: api.StatusCode, Code: api.Code, RequestID: api.RequestID, SessionEnded: ended, CustomerKey: customerKey, kind: kind, cause: api}
	}
	switch {
	case api.Code == WalletCustomerSessionCodeSessionNotIssued:
		return &WalletCustomerSessionNotIssuedError{StatusCode: api.StatusCode, Code: api.Code, RequestID: api.RequestID, cause: api}
	case api.Code == WalletCustomerSessionCodeRevokeIncomplete:
		return &WalletCustomerRevokeIncompleteError{StatusCode: api.StatusCode, Code: api.Code, RequestID: api.RequestID, cause: api}
	case api.Code == WalletCustomerSessionCodeUpstreamError:
		return &WalletCustomerUpstreamError{StatusCode: api.StatusCode, Code: api.Code, RequestID: api.RequestID, cause: api}
	case api.Code == WalletCustomerSessionCodeSessionBindingMismatch || api.Code == WalletCustomerSessionCodeSessionBindingRequired:
		return session(ErrWalletCustomerSessionBinding, false)
	case api.Code == WalletCustomerSessionCodeRefreshReused:
		return session(ErrWalletCustomerRefreshReused, true)
	case sessionEnded || containsString(walletSessionEndedCodes, api.Code):
		return session(ErrWalletCustomerSessionExpired, true)
	}
	return err
}

// missingCustomerSession: no usable session is stored for the customer.
func missingCustomerSession(customerKey string) *WalletCustomerSessionError {
	return &WalletCustomerSessionError{SessionEnded: true, CustomerKey: customerKey, kind: ErrWalletCustomerSessionExpired}
}

// errorCode is the gateway code of err ("" when it is not an API error).
func errorCode(err error) string {
	var api *APIError
	if errors.As(err, &api) {
		return api.Code
	}
	var typed *WalletCustomerSessionError
	if errors.As(err, &typed) {
		return typed.Code
	}
	return ""
}

func containsString(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}
