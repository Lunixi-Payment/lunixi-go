package lunixi

import (
	"context"
	"slices"
	"sort"
	"strings"
)

// Refund to wallet: POST /api/v1/payments/{id}/refund-to-wallet and the
// read-only POST /api/v1/payments/{id}/refund-to-wallet/eligibility
// (permission payment:refund-to-wallet, signed). Source of truth:
// nest-payment-gateway payments/controllers/refund-to-wallet.controller.ts,
// payments/dtos/refund-to-wallet.dto.ts and
// libs/proto/payment/payment-mgmt.proto.

// RefundToWalletFields are the body members of PaymentClient.RefundToWallet
// (gateway RefundToWalletDto).
func RefundToWalletFields() []string { return []string{"amount", "reason", "programId", "customerId"} }

// RefundToWalletEligibilityFields are the body members of
// PaymentClient.RefundToWalletEligibility (gateway RefundToWalletEligibilityDto).
func RefundToWalletEligibilityFields() []string { return []string{"customerId", "programId"} }

// WalletPartialRefundUnsupported: a payment paid with the wallet is refunded
// only in full; a partial Refund is answered with this code.
const WalletPartialRefundUnsupported = "payment.refund.wallet_partial_unsupported"

// matchStrength of a refund-to-wallet eligibility answer.
const (
	// RefundToWalletMatchStrong: found by your customerId inside the program.
	RefundToWalletMatchStrong = "STRONG"
	// RefundToWalletMatchWeak: found only by the phone recorded on the order.
	RefundToWalletMatchWeak = "WEAK"
	// RefundToWalletMatchNone: no candidate.
	RefundToWalletMatchNone = "NONE"
)

// matchedBy of a refund-to-wallet eligibility answer.
const (
	RefundToWalletMatchedByCustomerID = "CUSTOMER_ID"
	RefundToWalletMatchedByPhone      = "PHONE"
	RefundToWalletMatchedByNone       = "NONE"
)

// reason of a refund-to-wallet eligibility answer.
const (
	RefundToWalletReasonMatched = "MATCHED"
	// RefundToWalletReasonNoCandidate: no customerId and no phone on the order.
	RefundToWalletReasonNoCandidate = "NO_CANDIDATE"
	RefundToWalletReasonNotFound    = "NOT_FOUND"
	// RefundToWalletReasonLookupUnavailable: the wallet could not be asked;
	// the refund would go to the card.
	RefundToWalletReasonLookupUnavailable = "LOOKUP_UNAVAILABLE"
	// RefundToWalletReasonMarketplaceExcluded: marketplace / split payments
	// are refunded to the card.
	RefundToWalletReasonMarketplaceExcluded = "MARKETPLACE_EXCLUDED"
	// RefundToWalletReasonRequiresLivePayment: only a LIVE payment can be
	// refunded to a wallet.
	RefundToWalletReasonRequiresLivePayment = "WALLET_REQUIRES_LIVE_PAYMENT"
)

// RefundToWallet refunds a captured LIVE payment to the buyer's wallet in
// your wallet program instead of the card (permission
// payment:refund-to-wallet, signed; key required as for Refund).
//
// request takes only RefundToWalletFields: amount (positive minor-unit
// string; leave it out to refund the remaining refundable amount), reason,
// programId (leave it out when you run a single program) and customerId
// (your own id of the buyer — a STRONG match; without it only the phone
// recorded on the order is tried, a WEAK match). When no wallet user is
// found the refund goes to the card. Marketplace / split payments are
// refused. A payment paid WITH the wallet is refunded with Refund and only
// in full (WalletPartialRefundUnsupported). Other fields are refused before
// sending.
func (p *PaymentClient) RefundToWallet(ctx context.Context, id string, request map[string]any, key string) (*Response, error) {
	id, e := idPath(id)
	if e != nil {
		return nil, e
	}
	body, e := refundToWalletBody(request, RefundToWalletFields(), "RefundToWallet")
	if e != nil {
		return nil, e
	}
	if e = requireKey(key); e != nil {
		return nil, e
	}
	in := Request{Method: "POST", Path: "/api/v1/payments/" + id + "/refund-to-wallet", IdempotencyKey: key}
	if len(body) > 0 {
		in.Body = body
	}
	return p.client.Do(ctx, in)
}

// RefundToWalletEligibility answers, read-only, whether RefundToWallet can be
// offered for this payment, to whom (masked) and how strong the match is
// (same permission, signed, no key; a POST keeps customerId out of URLs and
// logs). request takes only RefundToWalletEligibilityFields (customerId,
// programId); nil sends {}. Answer data: eligible, matchedBy, matchStrength,
// maskedTarget, defaultDestination (always CARD), reason. Nothing moves: the
// refund goes to the card unless RefundToWallet is called.
func (p *PaymentClient) RefundToWalletEligibility(ctx context.Context, id string, request map[string]any) (*Response, error) {
	id, e := idPath(id)
	if e != nil {
		return nil, e
	}
	body, e := refundToWalletBody(request, RefundToWalletEligibilityFields(), "RefundToWalletEligibility")
	if e != nil {
		return nil, e
	}
	return p.client.Do(ctx, Request{Method: "POST", Path: "/api/v1/payments/" + id + "/refund-to-wallet/eligibility", Body: body})
}

// refundToWalletBody keeps only allowed members (nil members dropped),
// amount a positive canonical minor-unit string, every other member
// non-empty text.
func refundToWalletBody(request map[string]any, allowed []string, operation string) (map[string]any, error) {
	var unknown []string
	for key := range request {
		if !slices.Contains(allowed, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, invalid(operation + " does not accept " + strings.Join(unknown, ", ") + " (only " + strings.Join(allowed, ", ") + "; the gateway rejects unknown fields)")
	}
	body := map[string]any{}
	for _, field := range allowed {
		value, ok := request[field]
		if !ok || value == nil {
			continue
		}
		text, isText := value.(string)
		if field == "amount" {
			if !isText || !positiveMoney(text) {
				return nil, invalid(operation + ".amount must be a positive canonical minor-unit string")
			}
			body["amount"] = text
			continue
		}
		if !isText || strings.TrimSpace(text) == "" {
			return nil, invalid(operation + "." + field + " must be a non-empty string")
		}
		body[field] = text
	}
	return body, nil
}
