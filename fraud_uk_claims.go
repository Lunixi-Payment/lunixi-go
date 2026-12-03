package lunixi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// FraudUkClaimsClient records UK APP reimbursement claims. Opening a claim is
// the only claim action available with an API key; the assessment, approval,
// milestones and clock stops are done in the panel.
type FraudUkClaimsClient struct{ client *Client }

// Open records a UK APP reimbursement claim (POST /api/v1/fraud/uk-claims)
// and returns the claim view (id, caseId, regime, claimState, amounts,
// deadlines, deadlineAlerts, channel "api").
//
// actorID is sent as X-Actor-Id: the analyst recording the claim (1–64
// characters of letters, digits and . _ @ + -). It is required with an API
// key and is stored as your declaration. Sending the same externalClaimRef
// again returns the existing claim.
//
// The claim is checked before sending: known fields only (merchantId and
// tenantId are never accepted; the tenant comes from the credential), role
// and reportedAt required, GBP only, amounts as canonical minor-unit strings
// (amountMinor, payerTurnoverOrBalanceEurMinor, payerAnnualIncomeGbpMinor),
// payerStaffCount a non-negative integer, 1–200 payments each with executedAt
// and amountMinor.
func (u *FraudUkClaimsClient) Open(ctx context.Context, claim map[string]any, actorID string) (*Response, error) {
	actorID = strings.TrimSpace(actorID)
	if !actorIDPattern.MatchString(actorID) {
		return nil, invalid("actorID (X-Actor-Id) is required: the analyst recording the claim, 1–64 characters of letters, digits and . _ @ + -")
	}
	if e := validateFraudUkClaim(claim); e != nil {
		return nil, e
	}
	return u.client.Do(ctx, Request{Method: "POST", Path: "/api/v1/fraud/uk-claims", Body: claim, ActorID: actorID})
}

func validateFraudUkClaim(claim map[string]any) error {
	if claim == nil {
		return invalid("UK claim must be an object")
	}
	if e := rejectUnknownUkClaimFields(claim, fraudUkClaimFields, "UK claim"); e != nil {
		return e
	}
	if _, ok := claim["role"]; !ok {
		return invalid("role is required (sending | receiving)")
	}
	for _, check := range []struct {
		field  string
		values []string
	}{{"role", fraudUkClaimRoles}, {"payerType", fraudUkClaimPayerTypes}, {"reportedBy", fraudUkClaimReportedBy}, {"scamType", fraudUkClaimScamTypes}} {
		if e := requireUkClaimOneOf(claim, check.field, check.values, check.field); e != nil {
			return e
		}
	}
	if e := requireUkClaimTime(claim["reportedAt"], "reportedAt"); e != nil {
		return e
	}
	if currency, ok := claim["currency"]; ok && currency != "GBP" {
		return invalid("UK reimbursement claims are GBP only")
	}
	if count, ok := claim["payerStaffCount"]; ok && !nonNegativeInteger(count) {
		return invalid("payerStaffCount must be a non-negative integer")
	}
	for _, field := range []string{"payerTurnoverOrBalanceEurMinor", "payerAnnualIncomeGbpMinor"} {
		if e := requireUkClaimMinor(claim, field, false, field); e != nil {
			return e
		}
	}
	if linked, ok := claim["linkedClaimIds"]; ok {
		if n, isList := listLength(linked); !isList || n > 20 {
			return invalid("linkedClaimIds must be an array of at most 20 ids")
		}
	}
	payments, ok := ukClaimPayments(claim["payments"])
	if !ok || len(payments) < 1 || len(payments) > FraudUkClaimPaymentLimit {
		return invalid("payments must be an array of 1 to 200 payments")
	}
	for i, entry := range payments {
		where := fmt.Sprintf("payments[%d]", i)
		payment, isObject := entry.(map[string]any)
		if !isObject || payment == nil {
			return invalid(where + " must be an object")
		}
		if e := rejectUnknownUkClaimFields(payment, fraudUkClaimPaymentFields, where); e != nil {
			return e
		}
		if e := requireUkClaimTime(payment["executedAt"], where+".executedAt"); e != nil {
			return e
		}
		if _, has := payment["amountMinor"]; !has {
			return invalid(where + ".amountMinor is required")
		}
		if e := requireUkClaimMinor(payment, "amountMinor", true, where+".amountMinor"); e != nil {
			return e
		}
		if e := requireUkClaimOneOf(payment, "scheme", fraudUkClaimSchemes, where+".scheme"); e != nil {
			return e
		}
	}
	return nil
}

func rejectUnknownUkClaimFields(object map[string]any, allowed []string, where string) error {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !slices.Contains(allowed, key) {
			return invalid(fmt.Sprintf("unknown %s field %q; the gateway rejects it with 400", where, key))
		}
	}
	return nil
}

func requireUkClaimOneOf(object map[string]any, key string, values []string, field string) error {
	value, ok := object[key]
	if !ok {
		return nil
	}
	if text, isText := value.(string); !isText || !slices.Contains(values, text) {
		return invalid(field + " must be one of: " + strings.Join(values, ", "))
	}
	return nil
}

func requireUkClaimTime(value any, field string) error {
	text, ok := value.(string)
	if ok {
		if _, e := time.Parse(time.RFC3339, text); e == nil {
			return nil
		}
		if _, e := time.Parse(time.DateOnly, text); e == nil {
			return nil
		}
	}
	return invalid(field + " must be an ISO 8601 date-time string")
}

func requireUkClaimMinor(object map[string]any, key string, positive bool, field string) error {
	value, ok := object[key]
	if !ok {
		return nil
	}
	if text, isText := value.(string); !isText || !validMinor(text, positive, false) {
		return invalid(field + ` must be a minor-unit integer string (e.g. "250000"), not a number`)
	}
	return nil
}

func nonNegativeInteger(value any) bool {
	switch v := value.(type) {
	case int:
		return v >= 0
	case int8:
		return v >= 0
	case int16:
		return v >= 0
	case int32:
		return v >= 0
	case int64:
		return v >= 0
	case uint, uint8, uint16, uint32, uint64:
		return true
	case float32:
		f := float64(v)
		return f >= 0 && f == math.Trunc(f) && !math.IsInf(f, 0)
	case float64:
		return v >= 0 && v == math.Trunc(v) && !math.IsInf(v, 0)
	case json.Number:
		n, e := v.Int64()
		return e == nil && n >= 0
	}
	return false
}

func listLength(value any) (int, bool) {
	switch v := value.(type) {
	case []any:
		return len(v), true
	case []string:
		return len(v), true
	}
	return 0, false
}

func ukClaimPayments(value any) ([]any, bool) {
	switch v := value.(type) {
	case []any:
		return v, true
	case []map[string]any:
		payments := make([]any, len(v))
		for i, payment := range v {
			payments[i] = payment
		}
		return payments, true
	}
	return nil, false
}
