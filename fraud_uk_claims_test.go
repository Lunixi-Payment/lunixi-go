package lunixi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
)

func fraudUkClaim() map[string]any {
	return map[string]any{
		"role":             "sending",
		"reportedAt":       "2026-11-24T09:15:00Z",
		"externalClaimRef": "RCMS-2026-000123",
		"payerType":        "individual",
		"scamType":         "impersonation_bank_police",
		"payments": []any{map[string]any{
			"executedAt": "2026-11-23T16:02:00Z", "amountMinor": "250000", "scheme": "faster_payments", "receivingPspCode": "040004",
		}},
	}
}

// newActorRecordingClient records requests and the X-Actor-Id header of each.
func newActorRecordingClient(t *testing.T, data string) (*Client, func() []recordedRequest, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var actors []string
	client, requests := newRecordingClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		actors = append(actors, r.Header.Get("X-Actor-Id"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, data)
	})
	return client, requests, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(actors)
	}
}

func TestFraudUkClaimsOpenSendsActor(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":{"id":"claim_1","caseId":"case_1","regime":"UK_APP_FPS","claimState":"open","channel":"api","deadlineAlerts":[]}}`)
	response, e := client.Fraud.UkClaims.Open(context.Background(), fraudUkClaim(), "analyst.7")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(response.Data), `"id":"claim_1"`) || !strings.Contains(string(response.Data), `"channel":"api"`) {
		t.Fatalf("claim view %s", response.Data)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/fraud/uk-claims" || !sent[0].Signed {
		t.Fatalf("claim request %+v", sent)
	}
	body := decodeBody(t, sent[0].Body)
	payment := body["payments"].([]any)[0].(map[string]any)
	if payment["amountMinor"] != "250000" {
		t.Fatalf("amountMinor %v", payment["amountMinor"])
	}
	if got := actors(); len(got) != 1 || got[0] != "analyst.7" {
		t.Fatalf("X-Actor-Id %q", got)
	}
}

func TestFraudUkClaimsOpenRequiresActorBeforeRequest(t *testing.T) {
	client, requests, _ := newActorRecordingClient(t, `{"success":true,"data":{}}`)
	for _, actor := range []string{"", "   ", "a:b", "a b", strings.Repeat("x", 65)} {
		_, e := client.Fraud.UkClaims.Open(context.Background(), fraudUkClaim(), actor)
		mustReject(t, fmt.Sprintf("actor %q", actor), e)
	}
	if n := len(requests()); n != 0 {
		t.Fatalf("invalid actors reached the network: %d", n)
	}
}

func TestFraudUkClaimsOpenRejectsLocally(t *testing.T) {
	client, requests, _ := newActorRecordingClient(t, `{"success":true,"data":{}}`)
	ctx := context.Background()
	reject := func(name, want string, mutate func(map[string]any)) {
		t.Helper()
		claim := fraudUkClaim()
		mutate(claim)
		_, e := client.Fraud.UkClaims.Open(ctx, claim, "analyst.7")
		if !errors.Is(e, ErrConfiguration) || !strings.Contains(e.Error(), want) {
			t.Fatalf("%s: expected ErrConfiguration containing %q, got %v", name, want, e)
		}
	}
	reject("merchantId", "merchantId", func(c map[string]any) { c["merchantId"] = "other" })
	reject("tenantId", "tenantId", func(c map[string]any) { c["tenantId"] = "other" })
	reject("numeric amount", "minor-unit", func(c map[string]any) {
		c["payments"].([]any)[0].(map[string]any)["amountMinor"] = 250000
	})
	reject("numeric turnover", "minor-unit", func(c map[string]any) { c["payerTurnoverOrBalanceEurMinor"] = 100 })
	reject("numeric income", "minor-unit", func(c map[string]any) { c["payerAnnualIncomeGbpMinor"] = 2.5e6 })
	reject("non-GBP", "GBP", func(c map[string]any) { c["currency"] = "EUR" })
	reject("no payments", "1 to 200", func(c map[string]any) { c["payments"] = []any{} })
	reject("missing payments", "1 to 200", func(c map[string]any) { delete(c, "payments") })
	reject("201 payments", "1 to 200", func(c map[string]any) {
		many := make([]any, FraudUkClaimPaymentLimit+1)
		for i := range many {
			many[i] = map[string]any{"executedAt": "2026-11-23T16:02:00Z", "amountMinor": "100"}
		}
		c["payments"] = many
	})
	reject("unknown payment field", "paymentId", func(c map[string]any) {
		c["payments"].([]any)[0].(map[string]any)["paymentId"] = "pay_1"
	})
	reject("missing executedAt", "executedAt", func(c map[string]any) {
		delete(c["payments"].([]any)[0].(map[string]any), "executedAt")
	})
	reject("missing amountMinor", "amountMinor is required", func(c map[string]any) {
		delete(c["payments"].([]any)[0].(map[string]any), "amountMinor")
	})
	reject("bad role", "role", func(c map[string]any) { c["role"] = "payer" })
	reject("missing role", "role is required", func(c map[string]any) { delete(c, "role") })
	reject("missing reportedAt", "reportedAt", func(c map[string]any) { delete(c, "reportedAt") })
	reject("fractional staff count", "payerStaffCount", func(c map[string]any) { c["payerStaffCount"] = 2.5 })
	reject("text staff count", "payerStaffCount", func(c map[string]any) { c["payerStaffCount"] = "9" })
	reject("bad scheme", "scheme", func(c map[string]any) { c["payments"].([]any)[0].(map[string]any)["scheme"] = "wire" })
	if n := len(requests()); n != 0 {
		t.Fatalf("invalid claims reached the network: %d", n)
	}

	full := fraudUkClaim()
	full["currency"] = "GBP"
	full["payerStaffCount"] = 9
	full["payerTurnoverOrBalanceEurMinor"] = "0"
	full["payerAnnualIncomeGbpMinor"] = "4500000"
	payments := make([]any, FraudUkClaimPaymentLimit)
	for i := range payments {
		payments[i] = map[string]any{"executedAt": "2026-11-23T16:02:00Z", "amountMinor": "100"}
	}
	full["payments"] = payments
	if _, e := client.Fraud.UkClaims.Open(ctx, full, " analyst.7 "); e != nil {
		t.Fatalf("200 payments: %v", e)
	}
}

func TestFraudActorOnlyOnUkClaims(t *testing.T) {
	client, _, actors := newActorRecordingClient(t, `{"success":true,"data":[],"pageInfo":{}}`)
	if _, e := client.Fraud.Decisions(context.Background(), nil); e != nil {
		t.Fatal(e)
	}
	if got := actors(); len(got) != 1 || got[0] != "" {
		t.Fatalf("X-Actor-Id on another fraud call: %q", got)
	}
}

func TestFraudUkClaimValuesMatchReference(t *testing.T) {
	checks := []struct {
		name string
		got  []string
		want []string
	}{
		{"fields", FraudUkClaimFields(), []string{"role", "reportedAt", "externalClaimRef", "linkedClaimIds", "subMerchantRef", "victimRef", "payerType", "payerStaffCount", "payerTurnoverOrBalanceEurMinor", "payerAnnualIncomeGbpMinor", "reportedBy", "scamType", "currency", "counterpartyPspCode", "payments"}},
		{"payment fields", FraudUkClaimPaymentFields(), []string{"paymentRef", "fraudDecisionLogId", "traceId", "scheme", "executedAt", "amountMinor", "receivingPspCode", "payeeIban", "payeeSortCode", "payeeAccountNumber", "warningRecord", "delayRecord"}},
		{"roles", FraudUkClaimRoles(), []string{"sending", "receiving"}},
		{"payer types", FraudUkClaimPayerTypes(), []string{"individual", "micro_enterprise", "charity", "business_other"}},
		{"reported by", FraudUkClaimReportedByValues(), []string{"victim", "agent"}},
		{"scam types", FraudUkClaimScamTypes(), []string{"impersonation_bank_police", "impersonation_other", "investment", "romance", "purchase", "advance_fee", "invoice_mandate", "ceo_fraud", "other"}},
		{"schemes", FraudUkClaimSchemes(), []string{"faster_payments", "chaps", "bacs", "sepa", "swift", "on_us", "card", "other"}},
		{"deadline kinds", FraudUkClaimDeadlineKinds(), []string{"receiving_notify", "reimburse", "hard_close"}},
	}
	for _, c := range checks {
		if !slices.Equal(c.got, c.want) {
			t.Fatalf("%s: %v", c.name, c.got)
		}
	}
	if FraudEventUkClaimDeadline != "fraud.uk_claim.deadline" {
		t.Fatal(FraudEventUkClaimDeadline)
	}
}
