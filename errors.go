package lunixi

import (
	"errors"
	"fmt"
)

var (
	// ErrConfiguration indicates invalid configuration or a rejected request.
	ErrConfiguration = errors.New("lunixi: invalid configuration or request")
	// ErrWebhook indicates an invalid, stale, or mismatched webhook.
	ErrWebhook = errors.New("lunixi: webhook verification failed")
)

// APIError exposes safe diagnostics without including a request body, access
// token, private key, customer information, or an upstream error message.
//
// Reason is a fixed SDK value derived from the answer, never its text (today:
// APIErrorReasonFeeRequoteRequired). Details keeps only the allow-listed
// machine fields of the answer's details whose values are short identifiers or
// digit strings (today: the WALLET_BULK_INSUFFICIENT_FUNDS amounts, see
// WalletBulkInsufficientFundsDetailFields, and the endUserId, status and
// matchedBy of the end user a 409 WALLET_ENDUSER_EXISTS found); nil otherwise.
type APIError struct {
	StatusCode int
	Code       string
	RequestID  string
	Reason     string
	Details    map[string]string
}

// APIErrorReasonFeeRequoteRequired: a wallet start was refused because the fee
// changed since the quote (WALLET_VALIDATION "quote expired: … re-quote
// required"). Quote again, show the new fee and ask the customer again.
const APIErrorReasonFeeRequoteRequired = "fee_requote_required"

func (e *APIError) Error() string {
	return fmt.Sprintf("lunixi: API request failed (HTTP %d, code %s)", e.StatusCode, e.Code)
}

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrConfiguration, field) }
