package lunixi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Refund to wallet and its read-only eligibility check. Mirrors
// node/test/refund-to-wallet.test.js.

const (
	rtwIntent = "pi_01HZX"
	rtwKey    = "refund-to-wallet:order-1"
)

func TestRefundToWalletFieldListsAndValuesMatchTheGateway(t *testing.T) {
	if !slices.Equal(RefundToWalletFields(), []string{"amount", "reason", "programId", "customerId"}) ||
		!slices.Equal(RefundToWalletEligibilityFields(), []string{"customerId", "programId"}) {
		t.Fatal("field lists")
	}
	if WalletPartialRefundUnsupported != "payment.refund.wallet_partial_unsupported" ||
		RefundToWalletReasonRequiresLivePayment != "WALLET_REQUIRES_LIVE_PAYMENT" || RefundToWalletMatchStrong != "STRONG" {
		t.Fatal("values")
	}
}

func TestRefundToWalletIsSignedWithTheKeyAndTheGivenFields(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	ctx := context.Background()
	request := map[string]any{"amount": "1500", "reason": "store credit", "programId": "wp_1", "customerId": "cust_10241"}
	if _, err := client.Payments.RefundToWallet(ctx, rtwIntent, request, rtwKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Payments.RefundToWallet(ctx, rtwIntent, nil, rtwKey+"-2"); err != nil {
		t.Fatal(err)
	}
	sent := calls()
	if len(sent) != 2 {
		t.Fatalf("%d calls", len(sent))
	}
	if sent[0].Method != "POST" || sent[0].Path != "/api/v1/payments/"+rtwIntent+"/refund-to-wallet" || sent[0].Key != rtwKey {
		t.Fatalf("refund %+v", sent[0])
	}
	if string(sent[0].Body) != `{"amount":"1500","customerId":"cust_10241","programId":"wp_1","reason":"store credit"}` {
		t.Fatalf("body %s", sent[0].Body)
	}
	if len(sent[1].Body) != 0 || sent[1].Key != rtwKey+"-2" {
		t.Fatalf("no amount: no body, got %s", sent[1].Body)
	}
	for _, call := range sent {
		if !call.SignatureOK || call.Auth != "Bearer at_live_merchant" {
			t.Fatalf("signature %v auth %q", call.SignatureOK, call.Auth)
		}
	}
}

func TestRefundToWalletEligibilityPostsTheCustomerIDWithoutAKey(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, func(w http.ResponseWriter, _ csCall, _ int) {
		fmt.Fprint(w, csEnvelope(`{"eligible":true,"matchedBy":"CUSTOMER_ID","matchStrength":"STRONG","maskedTarget":"A*** L***","defaultDestination":"CARD","reason":"MATCHED"}`))
	})
	ctx := context.Background()
	answer, err := client.Payments.RefundToWalletEligibility(ctx, rtwIntent, map[string]any{"customerId": "cust_10241"})
	if err != nil || !strings.Contains(string(answer.Data), `"defaultDestination":"CARD"`) {
		t.Fatalf("answer %v %v", answer, err)
	}
	if _, err := client.Payments.RefundToWalletEligibility(ctx, rtwIntent, nil); err != nil {
		t.Fatal(err)
	}
	sent := calls()
	if sent[0].Path != "/api/v1/payments/"+rtwIntent+"/refund-to-wallet/eligibility" || string(sent[0].Body) != `{"customerId":"cust_10241"}` || sent[0].Key != "" {
		t.Fatalf("eligibility %+v", sent[0])
	}
	if string(sent[1].Body) != "{}" {
		t.Fatalf("empty body %s", sent[1].Body)
	}
	for _, call := range sent {
		if !call.SignatureOK {
			t.Fatal("unsigned")
		}
	}
}

func TestRefundToWalletChecksBeforeSending(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	ctx := context.Background()
	p := client.Payments
	do := func(_ *Response, err error) error { return err }
	cases := []struct {
		err     error
		message string
	}{
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"amount": "1500"}, "")), "IdempotencyKey required"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"amount": 1500}, rtwKey)), "positive canonical minor-unit"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"amount": "0"}, rtwKey)), "positive canonical minor-unit"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"amount": "15.00"}, rtwKey)), "positive canonical minor-unit"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"phone": "+905551112233"}, rtwKey)), "does not accept phone"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"paymentIntentId": rtwIntent}, rtwKey)), "does not accept paymentIntentId"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"customerId": " "}, rtwKey)), "customerId must be a non-empty string"},
		{do(p.RefundToWallet(ctx, rtwIntent, map[string]any{"programId": 7}, rtwKey)), "programId must be a non-empty string"},
		{do(p.RefundToWallet(ctx, "", nil, rtwKey)), "resource id"},
		{do(p.RefundToWalletEligibility(ctx, rtwIntent, map[string]any{"amount": "1500"})), "does not accept amount"},
		{do(p.RefundToWalletEligibility(ctx, rtwIntent, map[string]any{"customerId": ""})), "customerId must be a non-empty string"},
	}
	for _, c := range cases {
		if !errors.Is(c.err, ErrConfiguration) || !strings.Contains(c.err.Error(), c.message) {
			t.Fatalf("want %q, got %v", c.message, c.err)
		}
	}
	if len(calls()) != 0 {
		t.Fatal("nothing may be sent")
	}
}
