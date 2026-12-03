package lunixi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const testCredentialID = "8b1f2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

func TestRoutingPinValidation(t *testing.T) {
	for name, pin := range map[string]RoutingPin{
		"empty":        {},
		"bad uuid":     {CredentialID: "not-a-uuid"},
		"bad mode":     {ProviderCode: "test_bank", Mode: "ALWAYS"},
		"bad provider": {ProviderCode: "bad code"},
	} {
		if e := pin.validate("routing"); !errors.Is(e, ErrConfiguration) {
			t.Fatalf("%s: expected ErrConfiguration, got %v", name, e)
		}
	}
	if e := (RoutingPin{CredentialID: testCredentialID, Mode: RoutingPinModeStrict}).validate("routing"); e != nil {
		t.Fatal(e)
	}
	if _, e := routingPinOf(map[string]any{"credentialId": testCredentialID, "extra": "x"}, "routing"); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("unknown routing field must fail, got %v", e)
	}
}

func TestDirectMethodPaymentRouting(t *testing.T) {
	pin := RoutingPin{CredentialID: testCredentialID, Mode: RoutingPinModeStrict}
	body, e := NewDirectMethodPaymentRequest("1000", "TRY", "ORDER-1").WithCard(map[string]any{"cardToken": "tok"}).WithRouting(pin).Body()
	if e != nil {
		t.Fatal(e)
	}
	if body["routing"] != pin {
		t.Fatalf("routing not in body: %v", body["routing"])
	}
	_, e = NewDirectMethodPaymentRequest("1000", "TRY", "ORDER-1").
		WithMethodFields(PaymentMethodMobileBilling, "mobile_provider", map[string]any{"gsmNumber": "+905321234567"}).
		WithRouting(RoutingPin{ProviderCode: "other_provider"}).Body()
	if !errors.Is(e, ErrConfiguration) {
		t.Fatalf("block providerCode != routing.providerCode must fail, got %v", e)
	}
	_, e = NewDirectMethodPaymentRequest("1000", "TRY", "ORDER-1").
		WithMethodFields(PaymentMethodBankTransfer, "", map[string]any{"bankCode": "0062"}).
		WithRouting(RoutingPin{CredentialID: testCredentialID}).Body()
	if !errors.Is(e, ErrConfiguration) {
		t.Fatalf("BANK_TRANSFER with routing must fail, got %v", e)
	}
	raw := []byte(`{"paymentMethod":"MOBILE_BILLING","amount":"1000","currency":"TRY","orderId":"O-1","mobileBilling":{"providerCode":"a"},"routing":{"providerCode":"b"}}`)
	if e = validateDirectMethodPayment(raw); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("raw body with mismatched pin must fail, got %v", e)
	}
}

func TestIntentAndInstallmentRouting(t *testing.T) {
	intent := validIntent()
	intent.Routing = &RoutingPin{Mode: RoutingPinModePrefer}
	if e := intent.validate(); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("a pin without a target must fail, got %v", e)
	}
	intent.Routing = &RoutingPin{ProviderCode: "test_bank"}
	if e := intent.validate(); e != nil {
		t.Fatal(e)
	}
	quote := InstallmentOptionsRequest{Amount: "1000", Currency: "TRY", Routing: &RoutingPin{CredentialID: "x"}}
	if _, e := quote.body(); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("installment quote with a bad pin must fail, got %v", e)
	}
}

func TestSplitLegRouting(t *testing.T) {
	raw := []byte(`{"totalAmount":"1000","currency":"TRY","ownerRef":"o","legs":[{"amount":"1000","paymentMethod":"MOBILE_BILLING","mobileBilling":{"providerCode":"a"},"routing":{"providerCode":"b"}}]}`)
	if e := validateSplitLegs(raw); !errors.Is(e, ErrConfiguration) || !strings.Contains(e.Error(), "legs[0].routing") {
		t.Fatalf("leg pin mismatch must fail with its path, got %v", e)
	}
	ok := []byte(`{"totalAmount":"1000","currency":"TRY","ownerRef":"o","legs":[{"amount":"1000","cardToken":"t","routing":{"credentialId":"` + testCredentialID + `"}}]}`)
	if e := validateSplitLegs(ok); e != nil {
		t.Fatal(e)
	}
}

func TestConnectionsListAndRoutingResult(t *testing.T) {
	client, requests := newRecordingClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true,"data":{"connections":[{"credentialId":"`+testCredentialID+`","providerCode":"test_bank","status":"MAINTENANCE","supports3DS":true}]}}`)
	})
	response, e := client.Payments.Connections.List(context.Background(), "QR")
	if e != nil {
		t.Fatal(e)
	}
	got := requests()
	if len(got) != 1 || got[0].Method != "GET" || got[0].URI != "/api/v1/payments/connections?paymentMethod=QR_CODE" || !got[0].Signed {
		t.Fatalf("unexpected request: %+v", got)
	}
	connections, e := response.PaymentConnections()
	if e != nil || len(connections) != 1 || connections[0].Status != PaymentConnectionStatusMaintenance || !connections[0].Supports3DS {
		t.Fatalf("connections: %+v %v", connections, e)
	}
	result := (&Response{Data: []byte(`{"routing":{"requested":{"providerCode":"test_bank","mode":"PREFER"},"outcome":"FALLBACK","reason":"SOMETHING_NEW"}}`)}).RoutingResult()
	if result == nil || result.Outcome != RoutingPinOutcomeFallback || result.Reason != "SOMETHING_NEW" || result.Requested.ProviderCode != "test_bank" {
		t.Fatalf("routing result: %+v", result)
	}
	if (&Response{Data: []byte(`{"paymentId":"p"}`)}).RoutingResult() != nil {
		t.Fatal("a payment without a pin has no routing result")
	}
}

func TestRoutingPinValuesOfTheBackend(t *testing.T) {
	if PaymentConnectionEventStatusChanged != "payment.connection.status_changed" || PaymentConnectionStatusDeleted != "DELETED" {
		t.Fatal("connection event values")
	}
	if RoutingPinErrorPinViolation != "payment.routing.pin_violation" {
		t.Fatal("pin_violation code")
	}
	mismatch := []string{RoutingPinMismatchProviderCredential, RoutingPinMismatchBlockProvider, RoutingPinMismatchPaymentMethod, RoutingPinMismatchEnvironment}
	if strings.Join(mismatch, ",") != "PROVIDER_CREDENTIAL,BLOCK_PROVIDER,PAYMENT_METHOD,ENVIRONMENT" {
		t.Fatalf("mismatch values: %v", mismatch)
	}
	if strings.Join(PaymentConnectionStatusChangedFields(), ",") != "credentialId,merchantId,providerCode,displayName,environment,status,previousStatus" {
		t.Fatal("event fields")
	}
	if strings.Join(PaymentLinkCreateOnlyFields(), ",") != "environment" {
		t.Fatal("a link's pin is checkout.routing, not a create-only field")
	}
}

func TestPaymentConnectionStatusChangedPayload(t *testing.T) {
	event := &WebhookEvent{eventType: PaymentConnectionEventStatusChanged, data: []byte(`{"credentialId":"` + testCredentialID +
		`","merchantId":"m-1","providerCode":"test_bank","displayName":"Next day","environment":"LIVE","status":"DELETED","previousStatus":"ACTIVE"}`)}
	change, e := ParsePaymentConnectionStatusChanged(event)
	if e != nil || change.Status != PaymentConnectionStatusDeleted || change.PreviousStatus != PaymentConnectionStatusActive ||
		change.MerchantID != "m-1" || change.DisplayName != "Next day" || change.Environment != PaymentConnectionEnvironmentLive {
		t.Fatalf("change: %+v %v", change, e)
	}
	if _, e = ParsePaymentConnectionStatusChanged(&WebhookEvent{eventType: "connection.status_changed"}); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("the old event name is not this event, got %v", e)
	}
}

func TestPaymentLinkRoutingIsInCheckout(t *testing.T) {
	request := PaymentLinkRequest{Usage: PaymentLinkUsageSingleUse, AmountMode: PaymentLinkAmountModeFixed, Currency: "TRY", Title: "Order", AmountMinor: "1000",
		Checkout: &PaymentLinkCheckout{Routing: &RoutingPin{CredentialID: testCredentialID}}}
	body, e := request.body()
	if e != nil || body.Checkout.Routing.CredentialID != testCredentialID {
		t.Fatalf("body: %+v %v", body.Checkout, e)
	}
	request.Checkout.Routing = &RoutingPin{Mode: RoutingPinModeStrict}
	if _, e = request.body(); !errors.Is(e, ErrConfiguration) || !strings.Contains(e.Error(), "checkout.routing") {
		t.Fatalf("a pin without a target must fail, got %v", e)
	}
	update, e := paymentLinkUpdateBody(1, map[string]any{"checkout": map[string]any{"routing": map[string]any{"credentialId": testCredentialID}}})
	if e != nil || len(update) != 2 {
		t.Fatalf("update: %v %v", update, e)
	}
	if _, e = paymentLinkUpdateBody(1, map[string]any{"checkout": map[string]any{"routing": map[string]any{"credentialId": "x"}}}); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("a bad pin in the update must fail, got %v", e)
	}
	if _, e = paymentLinkUpdateBody(1, map[string]any{"routing": map[string]any{"credentialId": testCredentialID}}); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("routing is not a top-level link field, got %v", e)
	}
}

func TestInstallmentQuoteRoutingResultWithoutOutcome(t *testing.T) {
	result := (&Response{Data: []byte(`{"binding":false,"routing":{"requested":{"providerCode":null,"credentialId":"` + testCredentialID +
		`","mode":"STRICT"},"outcome":null,"reason":"MAINTENANCE"}}`)}).RoutingResult()
	if result == nil || result.Outcome != "" || result.Reason != RoutingPinReasonMaintenance || result.Requested.CredentialID != testCredentialID {
		t.Fatalf("routing result: %+v", result)
	}
}

func TestSubscriptionUpdateRouting(t *testing.T) {
	answer := `{"success":true,"data":{"id":"sub_1","status":"PAST_DUE","routing":{"requested":{"providerCode":null,"credentialId":"` + testCredentialID +
		`","mode":"STRICT"},"blocked":{"code":"payment.routing.pin_not_eligible","reason":"TWO_D_NOT_SUPPORTED","at":"2026-11-25T10:00:00.000Z"}}}}`
	client, requests := newRecordingClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, answer)
	})
	data, e := client.Subscriptions.UpdateRouting(context.Background(), "sub_1", &RoutingPin{CredentialID: testCredentialID, Mode: RoutingPinModeStrict}, "new account")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.Subscriptions.UpdateRouting(context.Background(), "sub_1", nil, ""); e != nil {
		t.Fatal(e)
	}
	got := requests()
	if len(got) != 2 || got[0].Method != "POST" || got[0].URI != "/api/v1/subscriptions/subscriptions/sub_1/routing" {
		t.Fatalf("unexpected requests: %+v", got)
	}
	if string(got[0].Body) != `{"routing":{"credentialId":"`+testCredentialID+`","mode":"STRICT"},"reason":"new account"}` || string(got[1].Body) != `{"routing":null}` {
		t.Fatalf("bodies: %s | %s", got[0].Body, got[1].Body)
	}
	routing, e := SubscriptionRoutingOf(data)
	if e != nil || routing == nil || routing.Blocked == nil || routing.Blocked.Code != RoutingPinErrorPinNotEligible || routing.Requested.CredentialID != testCredentialID {
		t.Fatalf("routing: %+v %v", routing, e)
	}
	if _, e = client.Subscriptions.UpdateRouting(context.Background(), "sub_1", &RoutingPin{Mode: RoutingPinModeStrict}, ""); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("a pin without a target must fail, got %v", e)
	}
	if _, e = client.Subscriptions.UpdateRouting(context.Background(), "sub_1", nil, strings.Repeat("x", 501)); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("a long reason must fail, got %v", e)
	}
	blocked, e := ParseSubscriptionRoutingPinBlocked(&WebhookEvent{eventType: SubscriptionEventRoutingPinBlocked, data: []byte(`{"subscriptionId":"sub_1","invoiceId":"inv_1","routing":{"providerCode":null,"credentialId":"` +
		testCredentialID + `","mode":"STRICT"},"code":"payment.routing.pin_not_eligible","reason":"TWO_D_NOT_SUPPORTED","blockedAt":"2026-11-25T10:00:00.000Z"}`)})
	if e != nil || blocked.InvoiceID != "inv_1" || blocked.Routing == nil || blocked.Routing.Mode != RoutingPinModeStrict {
		t.Fatalf("blocked: %+v %v", blocked, e)
	}
}
