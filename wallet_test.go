package lunixi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

const testWalletKey = "wallet-key-0001"

func TestWalletCreateEndUserSendsRouteFieldsInOrder(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 201, `{"success":true,"data":{"endUserId":"eu-1"}}`)
	})
	data, err := client.Wallet.EndUsers.Create(context.Background(), map[string]any{
		"displayName": "Ada",
		"phone":       "+905551112233",
		"accountType": WalletAccountTypePersonal,
		"programId":   "prg-1",
		"kycRef":      nil,
	}, testWalletKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"endUserId":"eu-1"}` {
		t.Fatalf("data %s", data)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/wallet/end-users" || sent[0].Key != testWalletKey {
		t.Fatalf("request %+v", sent)
	}
	if want := `{"programId":"prg-1","accountType":"PERSONAL","phone":"+905551112233","displayName":"Ada"}`; string(sent[0].Body) != want {
		t.Fatalf("body %s", sent[0].Body)
	}
}

func TestWalletBusinessEndUserWithoutPhoneCancelAndOperationLookup(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"operationId":"op-1","status":"FAILED","failureCode":"WALLET_TRANSFER_CANCELLED"}}`)
	})
	ctx := context.Background()
	if _, err := client.Wallet.EndUsers.Create(ctx, map[string]any{"programId": "prg-1", "accountType": WalletAccountTypeBusiness, "externalCustomerId": "biz-1"}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	data, err := client.Wallet.Transfers.CancelW2W(ctx, "op-1", map[string]any{"endUserId": "eu-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"failureCode":"WALLET_TRANSFER_CANCELLED"`) {
		t.Fatalf("data %s", data)
	}
	if _, err := client.Wallet.Operations.List(ctx, map[string]any{"createdFrom": "2026-12-22T00:00:00Z", "orderRefPrefix": "TABLE-12-", "idempotencyKey": "ord-1"}); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []map[string]any{
		{"programId": "prg-1", "accountType": WalletAccountTypePersonal, "externalCustomerId": "cust-1"},
		{"programId": "prg-1", "accountType": WalletAccountTypeBusiness},
	} {
		if _, err := client.Wallet.EndUsers.Create(ctx, refused, testWalletKey); err == nil {
			t.Fatalf("%v must be refused", refused)
		}
	}
	sent := requests()
	if len(sent) != 3 {
		t.Fatalf("requests %+v", sent)
	}
	if want := `{"programId":"prg-1","accountType":"BUSINESS","externalCustomerId":"biz-1"}`; string(sent[0].Body) != want {
		t.Fatalf("body %s", sent[0].Body)
	}
	if sent[1].Method != "POST" || sent[1].URI != "/api/v1/wallet/transfers/w2w/op-1/cancel" || sent[1].Key != "" || string(sent[1].Body) != `{"endUserId":"eu-1"}` {
		t.Fatalf("cancel %+v", sent[1])
	}
	query, err := url.ParseQuery(strings.SplitN(sent[2].URI, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	if query.Get("createdFrom") != "2026-12-22T00:00:00Z" || query.Get("orderRefPrefix") != "TABLE-12-" || query.Get("idempotencyKey") != "ord-1" {
		t.Fatalf("query %s", sent[2].URI)
	}
}

func TestWalletBasketIsPricedWithoutAKeyAndThePaymentCarriesTheQuote(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"quoteId":"q-1"}}`)
	})
	ctx := context.Background()
	data, err := client.Wallet.Payments.PriceBasket(ctx, map[string]any{"amount": "4990", "currency": "TRY", "basketItems": walletTestBasket(), "buyerWalletNo": "5001234567"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"quoteId":"q-1"}` {
		t.Fatalf("data %s", data)
	}
	if _, err := client.Wallet.Payments.Request(ctx, map[string]any{"amount": "4990", "currency": "TRY", "paymentPurpose": "ORDER", "basketItems": walletTestBasket(), "buyerWalletNo": "5001234567", "priceQuoteId": "q-1"}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.Payments.Collect(ctx, map[string]any{"code": "123456789012", "amount": "4990", "currency": "TRY", "basketItems": walletTestBasket(), "priceQuoteId": "q-1"}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]map[string]any{
		"no basket":           {"amount": "4990", "currency": "TRY"},
		"total mismatch":      {"amount": "4991", "currency": "TRY", "basketItems": walletTestBasket()},
		"business account id": {"amount": "4990", "currency": "TRY", "basketItems": walletTestBasket(), "businessAccountId": "ba-1"},
	} {
		if _, err := client.Wallet.Payments.PriceBasket(ctx, body); !errors.Is(err, ErrConfiguration) {
			t.Fatalf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
	sent := requests()
	if len(sent) != 3 {
		t.Fatalf("requests %+v", sent)
	}
	if sent[0].Method != "POST" || sent[0].URI != "/api/v1/wallet/baskets/price" || sent[0].Key != "" {
		t.Fatalf("price %+v", sent[0])
	}
	if want := `{"amount":"4990","currency":"TRY","basketItems":` + walletTestBasketJSON + `,"buyerWalletNo":"5001234567"}`; string(sent[0].Body) != want {
		t.Fatalf("price body %s", sent[0].Body)
	}
	for _, paid := range sent[1:] {
		if !strings.HasSuffix(string(paid.Body), `,"priceQuoteId":"q-1"}`) {
			t.Fatalf("payment body %s", paid.Body)
		}
	}
	if !slices.Equal(WalletPriceQuoteErrorCodes(), []string{"WALLET_PRICE_QUOTE_INVALID", "WALLET_PRICE_QUOTE_EXPIRED", "WALLET_PRICE_QUOTE_USED", "WALLET_PRICE_QUOTE_MISMATCH", "WALLET_PRICE_QUOTE_NOT_FOUND"}) {
		t.Fatal("price quote error codes")
	}
}

func TestWalletFundingCardsAreSetUpListedAndDeleted(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"setupId":"fcs-1","status":"PENDING"}}`)
	})
	ctx := context.Background()
	endUsers := client.Wallet.EndUsers
	if _, err := endUsers.StartFundingCardSetup(ctx, "eu-1", map[string]any{"buyer": testBuyer(), "billingAddress": testAddress(), "returnUrl": "https://shop.example/cards"}, "fc-setup-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := endUsers.GetFundingCardSetup(ctx, "eu-1", "fcs-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := endUsers.ListFundingCards(ctx, "eu-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := endUsers.DeleteFundingCard(ctx, "eu-1", "card-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := endUsers.StartFundingCardSetup(ctx, "eu-1", map[string]any{"buyer": testBuyer()}, "fc-setup-2"); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("missing billing address: %v", err)
	}
	if _, err := endUsers.StartFundingCardSetup(ctx, "eu-1", map[string]any{"buyer": testBuyer(), "billingAddress": testAddress()}, ""); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("missing key: %v", err)
	}
	sent := requests()
	got := make([]string, 0, len(sent))
	for _, r := range sent {
		got = append(got, r.Method+" "+r.URI)
	}
	want := []string{
		"POST /api/v1/wallet/end-users/eu-1/funding-cards/setup",
		"GET /api/v1/wallet/end-users/eu-1/funding-cards/setups/fcs-1",
		"GET /api/v1/wallet/end-users/eu-1/funding-cards",
		"DELETE /api/v1/wallet/end-users/eu-1/funding-cards/card-1",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("requests %v", got)
	}
	if sent[0].Key != "fc-setup-1" || !strings.Contains(string(sent[0].Body), `"returnUrl":"https://shop.example/cards"`) {
		t.Fatalf("setup %+v", sent[0])
	}
	for _, r := range sent[1:] {
		if r.Key != "" || len(r.Body) != 0 {
			t.Fatalf("%s %s: key %q body %s", r.Method, r.URI, r.Key, r.Body)
		}
	}
	if !slices.Equal(WalletFundingCardFailureReasons(), []string{"CARD_VERIFICATION_FAILED", "EXPIRED", "CARD_NOT_SAVED", "CARD_STORAGE_DISABLED"}) ||
		!slices.Equal(WalletFundingCardSetupStatuses(), []string{"PENDING", "COMPLETED", "FAILED"}) {
		t.Fatal("funding card values")
	}
}

func TestWalletCouponCodesAreClaimedAndPartnerCouponsCheckedAndRedeemed(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"coupon":null}}`)
	})
	ctx := context.Background()
	coupons := client.Wallet.Coupons
	if _, err := coupons.ClaimCode(ctx, "cmp-1", map[string]any{"programId": "prg-1", "endUserId": "eu-1", "requestRef": "claim-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := coupons.VerifyPartner(ctx, map[string]any{"programId": "prg-1", "couponCode": "AB12-CD34"}); err != nil {
		t.Fatal(err)
	}
	if _, err := coupons.RedeemPartner(ctx, map[string]any{"programId": "prg-1", "couponCode": "AB12-CD34", "partnerReference": "order-1"}, "partner-redeem-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := coupons.ListRedemptions(ctx, map[string]any{"channel": "PARTNER"}); err != nil {
		t.Fatal(err)
	}
	if _, err := coupons.RedeemPartner(ctx, map[string]any{"programId": "prg-1", "couponCode": "AB12-CD34"}, ""); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("missing key: %v", err)
	}
	sent := requests()
	if len(sent) != 4 {
		t.Fatalf("requests %+v", sent)
	}
	if sent[0].Method != "POST" || sent[0].URI != "/api/v1/wallet/campaigns/cmp-1/claim-code" || sent[0].Key != "" ||
		string(sent[0].Body) != `{"programId":"prg-1","endUserId":"eu-1","requestRef":"claim-1"}` {
		t.Fatalf("claim %+v", sent[0])
	}
	if sent[1].URI != "/api/v1/wallet/coupons/partner/verify" || sent[1].Key != "" {
		t.Fatalf("verify %+v", sent[1])
	}
	if sent[2].URI != "/api/v1/wallet/coupons/partner/redeem" || sent[2].Key != "partner-redeem-1" ||
		string(sent[2].Body) != `{"programId":"prg-1","couponCode":"AB12-CD34","partnerReference":"order-1"}` {
		t.Fatalf("redeem %+v", sent[2])
	}
	if sent[3].Method != "GET" || sent[3].URI != "/api/v1/wallet/coupon-redemptions?channel=PARTNER" {
		t.Fatalf("redemptions %+v", sent[3])
	}
	if !slices.Equal(WalletPartnerCouponStatuses(), []string{"VALID", "REDEEMED", "EXPIRED", "INACTIVE", "NOT_CLAIMED"}) {
		t.Fatal("partner coupon statuses")
	}
}

func TestWalletTopupFormMethodsAndCampaignApplyModeScopeAndChannelAreSent(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{}}`)
	})
	ctx := context.Background()
	if _, err := client.Wallet.Topups.StartCard(ctx, map[string]any{
		"creditWalletAccountId": "wa-1", "amount": "25000", "currency": "TRY", "buyer": testBuyer(), "billingAddress": testAddress(),
		"paymentMethods": []string{WalletTopupFormMethodCard, WalletTopupFormMethodBankTransfer},
	}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.Campaigns.Create(ctx, map[string]any{
		"programId": "prg-1", "name": "Till discount", "asset": "TRY", "calculatorType": WalletCampaignCalculatorTypeNthItemDiscount,
		"rewardSpendScope": map[string]any{"categories": []string{"Food"}}, "applyMode": WalletCampaignApplyModeInstant,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.Campaigns.Create(ctx, map[string]any{
		"programId": "prg-1", "name": "Partner coupon", "asset": "TRY", "kind": "COUPON",
		"redemptionChannel": WalletCouponRedemptionChannelPartner, "partnerName": "Partner Cafe",
	}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if len(sent) != 3 {
		t.Fatalf("requests %+v", sent)
	}
	if !strings.HasSuffix(string(sent[0].Body), `,"paymentMethods":["CARD","BANK_TRANSFER"]}`) {
		t.Fatalf("top-up body %s", sent[0].Body)
	}
	for _, part := range []string{`"calculatorType":"nth_item_discount"`, `"rewardSpendScope":{"categories":["Food"]}`, `"applyMode":"INSTANT"`} {
		if !strings.Contains(string(sent[1].Body), part) {
			t.Fatalf("campaign body %s lacks %s", sent[1].Body, part)
		}
	}
	if !strings.Contains(string(sent[2].Body), `"redemptionChannel":"PARTNER"`) || !strings.Contains(string(sent[2].Body), `"partnerName":"Partner Cafe"`) {
		t.Fatalf("coupon campaign body %s", sent[2].Body)
	}
	if !slices.Equal(WalletCampaignCalculatorTypes(), []string{"fixed_amount", "percentage", "tiered", "multiplier", "fee_based", "progressive", "nth_item_discount", "fixed_price", "bundle"}) ||
		!slices.Equal(WalletCampaignApplyModes(), []string{"CASHBACK", "INSTANT"}) ||
		!slices.Equal(WalletCouponRedemptionChannels(), []string{"WALLET", "PARTNER"}) ||
		!slices.Equal(WalletTopupFormMethods(), []string{"CARD", "BANK_TRANSFER", "OPEN_BANKING", "SHOPPING_LOAN"}) {
		t.Fatal("campaign and top-up values")
	}
}

func TestWalletTopupMethodsBanksLoanResendAndConsent(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{}}`)
	})
	ctx := context.Background()
	topups := client.Wallet.Topups
	if _, err := topups.GetMethods(ctx, "prg-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := topups.ListMethodBanks(ctx, map[string]any{"programId": "prg-1", "method": "OPEN_BANKING"}); err != nil {
		t.Fatal(err)
	}
	if _, err := topups.ResendLoanVerification(ctx, "op-1"); err != nil {
		t.Fatal(err)
	}
	consent := map[string]any{"textId": "loan-consent-tr", "version": "2026-12-01", "acceptedAt": "2026-12-27T10:15:00Z"}
	if _, err := topups.StartLoan(ctx, "op-1", map[string]any{"offerId": "offer-1", "consent": consent}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := topups.StartCard(ctx, map[string]any{
		"creditWalletAccountId": "wa-1", "amount": "25000", "currency": "TRY", "buyer": testBuyer(), "billingAddress": testAddress(),
		"fundingCardId": "fc-1", "endUserId": "eu-1",
	}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := topups.ListMethodBanks(ctx, map[string]any{"programId": "prg-1"}); err == nil {
		t.Fatal("method banks without method was sent")
	}
	sent := requests()
	if len(sent) != 5 {
		t.Fatalf("requests %+v", sent)
	}
	if sent[0].Method != "GET" || sent[0].URI != "/api/v1/wallet/programs/prg-1/topup-methods" {
		t.Fatalf("topup methods %+v", sent[0])
	}
	if sent[1].Method != "GET" || !strings.HasPrefix(sent[1].URI, "/api/v1/wallet/topups/method/banks?") ||
		!strings.Contains(sent[1].URI, "method=OPEN_BANKING") || !strings.Contains(sent[1].URI, "programId=prg-1") {
		t.Fatalf("method banks %+v", sent[1])
	}
	if sent[2].Method != "POST" || sent[2].URI != "/api/v1/wallet/topups/op-1/loan/verification/resend" || sent[2].Key != "" {
		t.Fatalf("loan resend %+v", sent[2])
	}
	if string(sent[3].Body) != `{"offerId":"offer-1","consent":{"acceptedAt":"2026-12-27T10:15:00Z","textId":"loan-consent-tr","version":"2026-12-01"}}` || sent[3].Key != testWalletKey {
		t.Fatalf("loan start %s", sent[3].Body)
	}
	if !strings.Contains(string(sent[4].Body), `"fundingCardId":"fc-1"`) || !strings.Contains(string(sent[4].Body), `"endUserId":"eu-1"`) {
		t.Fatalf("card top-up body %s", sent[4].Body)
	}
	if !slices.Equal(WalletLoanTopupErrorCodes(), []string{"WALLET_LOAN_CODE_INVALID", "WALLET_OTP_MAX_ATTEMPTS", "WALLET_OTP_EXPIRED", "WALLET_OTP_NOT_FOUND", "WALLET_OTP_COOLDOWN", "WALLET_OTP_RESEND_LIMIT", "WALLET_LOAN_APPLICANT_INVALID", "WALLET_LOAN_NOT_ELIGIBLE", "WALLET_OPERATION_STATE_INVALID", "WALLET_PAYMENT_UNAVAILABLE"}) {
		t.Fatal("loan top-up error codes")
	}
}

func TestWalletRefusesBeforeSending(t *testing.T) {
	transfer := func() map[string]any {
		return map[string]any{"endUserId": "eu-1", "sourceWalletAccountId": "wa-1", "amount": "12550", "currency": "TRY"}
	}
	cases := map[string]func(*Client) error{
		"unknown field": func(c *Client) error {
			request := transfer()
			request["businessAccountId"] = "ba-1"
			_, err := c.Wallet.Transfers.InitiateW2W(context.Background(), request, testWalletKey)
			return err
		},
		"missing required": func(c *Client) error {
			request := transfer()
			delete(request, "currency")
			_, err := c.Wallet.Transfers.InitiateW2W(context.Background(), request, testWalletKey)
			return err
		},
		"blank required": func(c *Client) error {
			request := transfer()
			request["endUserId"] = ""
			_, err := c.Wallet.Transfers.QuoteW2W(context.Background(), request)
			return err
		},
		"numeric amount": func(c *Client) error {
			request := transfer()
			request["amount"] = 12550
			_, err := c.Wallet.Transfers.QuoteW2W(context.Background(), request)
			return err
		},
		"decimal amount": func(c *Client) error {
			request := transfer()
			request["amount"] = "125.50"
			_, err := c.Wallet.Transfers.QuoteW2W(context.Background(), request)
			return err
		},
		"zero amount": func(c *Client) error {
			request := transfer()
			request["amount"] = "0"
			_, err := c.Wallet.Transfers.QuoteW2W(context.Background(), request)
			return err
		},
		"missing key": func(c *Client) error {
			_, err := c.Wallet.Transfers.InitiateW2W(context.Background(), transfer(), "")
			return err
		},
		"key with space": func(c *Client) error {
			_, err := c.Wallet.Transfers.InitiateW2W(context.Background(), transfer(), "wallet key")
			return err
		},
		"key too long": func(c *Client) error {
			_, err := c.Wallet.Transfers.InitiateW2W(context.Background(), transfer(), strings.Repeat("k", 129))
			return err
		},
		"unknown filter": func(c *Client) error {
			_, err := c.Wallet.Operations.List(context.Background(), map[string]any{"merchantId": "m-1"})
			return err
		},
		"bad path id": func(c *Client) error {
			_, err := c.Wallet.EndUsers.Get(context.Background(), "../ping")
			return err
		},
		"empty payout items": func(c *Client) error {
			_, err := c.Wallet.BulkPayouts.Create(context.Background(), map[string]any{"programId": "p", "sourceWalletAccountId": "wa", "currency": "TRY", "items": []any{}}, testWalletKey)
			return err
		},
		"payout item amount": func(c *Client) error {
			items := []map[string]any{{"targetType": WalletBulkTargetTypeIBAN, "targetRef": "TR00", "amount": 100}}
			_, err := c.Wallet.BulkPayouts.Create(context.Background(), map[string]any{"programId": "p", "sourceWalletAccountId": "wa", "currency": "TRY", "items": items}, testWalletKey)
			return err
		},
		"employee row field": func(c *Client) error {
			_, err := c.Wallet.Corporate.ImportEmployees(context.Background(), "ca-1", []map[string]any{{"phone": "+90555", "salary": "1"}}, testWalletKey)
			return err
		},
		"QR image scale": func(c *Client) error {
			_, err := c.Wallet.QR.Image(context.Background(), "qr-1", WalletQRImageFormatPNG, 21)
			return err
		},
		"QR image format": func(c *Client) error {
			_, err := c.Wallet.QR.Image(context.Background(), "qr-1", "gif", 0)
			return err
		},
	}
	for name, call := range cases {
		client, requests := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), requests())
	}
}

func TestWalletCompletePutsOperationIDInTheBody(t *testing.T) {
	client, requests := newProductClient(t, 0, nil)
	_, err := client.Wallet.Transfers.CompleteW2Iban(context.Background(), "op-1", map[string]any{"endUserId": "eu-1", "integrityHash": "h", "nonce": "n", "otpCode": "123456"}, testWalletKey)
	if err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if sent[0].URI != "/api/v1/wallet/transfers/w2iban/op-1/complete" || sent[0].Key != testWalletKey {
		t.Fatalf("request %+v", sent[0])
	}
	if want := `{"endUserId":"eu-1","operationId":"op-1","integrityHash":"h","nonce":"n","otpCode":"123456"}`; string(sent[0].Body) != want {
		t.Fatalf("body %s", sent[0].Body)
	}
	client, requests = newProductClient(t, 0, nil)
	_, err = client.Wallet.Withdrawals.Complete(context.Background(), "op-1", map[string]any{"endUserId": "eu-1", "operationId": "op-2", "integrityHash": "h", "nonce": "n"}, testWalletKey)
	expectLocalError(t, "operation mismatch", err, requests())
}

func TestWalletRoutesWithoutKeyOrBody(t *testing.T) {
	client, requests := newProductClient(t, 0, nil)
	ctx := context.Background()
	if _, err := client.Wallet.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.BulkPayouts.Submit(ctx, "batch-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.BulkPayouts.Approve(ctx, "batch-1", false, "duplicate"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.EndUsers.GetByExternalID(ctx, "cust-42", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.EndUsers.GetLimits(ctx, "eu-1", map[string]any{"operationType": "W2W", "currency": "TRY"}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	want := []productRecorded{
		{Method: "GET", URI: "/api/v1/wallet/ping"},
		{Method: "POST", URI: "/api/v1/wallet/bulk-payouts/batch-1/submit"},
		{Method: "POST", URI: "/api/v1/wallet/bulk-payouts/batch-1/approve", Body: []byte(`{"approve":false,"reason":"duplicate"}`)},
		{Method: "GET", URI: "/api/v1/wallet/end-users/by-external/cust-42"},
		{Method: "GET", URI: "/api/v1/wallet/end-users/eu-1/limits?currency=TRY&operationType=W2W"},
	}
	for i, request := range sent {
		if request.Method != want[i].Method || request.URI != want[i].URI || request.Key != "" || string(request.Body) != string(want[i].Body) {
			t.Fatalf("request %d %+v, want %+v", i, request, want[i])
		}
	}
}

func TestWalletOperationsPageAndIterate(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 0 {
			productJSON(w, 200, `{"success":true,"data":{"operations":[{"operationId":"op-1","amount":"100"}],"nextCursor":"c2"}}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":{"operations":[{"operationId":"op-2","amount":"200"}],"nextCursor":null}}`)
	})
	var ids []string
	for item, err := range client.Wallet.Operations.Iterate(context.Background(), map[string]any{"endUserId": "eu-1", "limit": 1}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, decodeBody(t, item)["operationId"].(string))
	}
	if !slices.Equal(ids, []string{"op-1", "op-2"}) {
		t.Fatalf("ids %v", ids)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].URI != "/api/v1/wallet/operations?endUserId=eu-1&limit=1" || sent[1].URI != "/api/v1/wallet/operations?cursor=c2&endUserId=eu-1&limit=1" {
		t.Fatalf("requests %+v", sent)
	}
}

func TestWalletQRImageIsBytes(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	r, err := client.Wallet.QR.Image(context.Background(), "qr-1", WalletQRImageFormatPNG, 4)
	if err != nil {
		t.Fatal(err)
	}
	if r.ContentType != "image/png" || string(r.Bytes) != "\x89PNG" {
		t.Fatalf("response %+v", r)
	}
	sent := requests()
	if sent[0].URI != "/api/v1/wallet/qr/qr-1/image?format=png&scale=4" || !strings.Contains(sent[0].Accept, "image/png") {
		t.Fatalf("request %+v", sent[0])
	}
}

func TestWalletRawDoAcceptsShortKeys(t *testing.T) {
	client, requests := newProductClient(t, 0, nil)
	_, err := client.Do(context.Background(), Request{Method: "POST", Path: "/api/v1/wallet/end-users/eu-1/freeze", Body: map[string]any{}, IdempotencyKey: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	if sent := requests(); len(sent) != 1 || sent[0].Key != "k1" {
		t.Fatalf("requests %+v", sent)
	}
}

func TestWalletFeeQuoteAndInitiateCarryTheFeeRuleFields(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"feeAmount":"250","resultKind":"ALLOWANCE","appliedRuleName":"First 3 free","feeQuoteToken":"signed.quote","allowance":{"unit":"COUNT","period":"MONTH","limit":"3","remaining":"2","partial":false}}}`)
	})
	ctx := context.Background()
	if _, err := client.Wallet.Fees.Quote(ctx, map[string]any{
		"programId": "prg-1", "operationType": WalletFeeOperationTypeW2IBANWithdraw, "currency": "TRY", "amount": "50000",
		"endUserId": "eu-1", "rail": WalletFeeRailFast, "recipientType": WalletFeeRecipientTypePersonal, "merchantEndUserId": "biz-1",
	}); err != nil {
		t.Fatal(err)
	}
	iban := map[string]any{"endUserId": "eu-1", "sourceWalletAccountId": "acc-1", "beneficiaryName": "Ada", "iban": "TR330006100519786457841326", "amount": "50000", "currency": "TRY", "feeQuoteToken": "signed.quote"}
	if _, err := client.Wallet.Transfers.InitiateW2Iban(ctx, iban, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.Withdrawals.Initiate(ctx, iban, testWalletKey); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if want := `{"programId":"prg-1","operationType":"W2IBAN_WITHDRAW","currency":"TRY","amount":"50000","endUserId":"eu-1","rail":"FAST","recipientType":"PERSONAL","merchantEndUserId":"biz-1"}`; string(sent[0].Body) != want {
		t.Fatalf("quote body %s", sent[0].Body)
	}
	for _, request := range sent[1:] {
		if !strings.Contains(string(request.Body), `"feeQuoteToken":"signed.quote"`) {
			t.Fatalf("initiate body %s", request.Body)
		}
	}
}

func TestWalletCardSpendingFeeQuoteCarriesTheCardFields(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"feeAmount":"150","taxTotal":"0","totalCharge":"150"}}`)
	})
	if _, err := client.Wallet.Fees.Quote(context.Background(), map[string]any{
		"programId": "prg-1", "operationType": WalletFeeOperationTypeCardAuth, "currency": "TRY", "amount": "50000",
		"merchantCode": "5411", "spendRegion": WalletFeeSpendRegionInternational, "cardEntryMode": WalletFeeCardEntryModeContactless,
	}); err != nil {
		t.Fatal(err)
	}
	body := string(requests()[0].Body)
	for _, field := range []string{`"operationType":"CARD_AUTH"`, `"merchantCode":"5411"`, `"spendRegion":"INTERNATIONAL"`, `"cardEntryMode":"CONTACTLESS"`} {
		if !strings.Contains(body, field) {
			t.Fatalf("quote body %s lacks %s", body, field)
		}
	}
	if got := WalletFeeSpendRegions(); !slices.Equal(got, []string{"DOMESTIC", "INTERNATIONAL"}) {
		t.Fatalf("spend regions %v", got)
	}
	if got := WalletFeeCardEntryModes(); !slices.Equal(got, []string{"CONTACTLESS", "CHIP", "ECOMMERCE", "OTHER"}) {
		t.Fatalf("card entry modes %v", got)
	}
}

func TestWalletCardTopupQuoteFlagsAnAmountTheFeeWouldConsume(t *testing.T) {
	client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"feeAmount":"500","taxTotal":"0","totalCharge":"500","amountTooLow":true}}`)
	})
	data, err := client.Wallet.Fees.Quote(context.Background(), map[string]any{
		"programId": "prg-1", "operationType": WalletFeeOperationTypeTopupCard, "currency": "TRY", "amount": "300",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"amountTooLow":true`) {
		t.Fatalf("quote %s", data)
	}
}

func TestWalletFeeValuesFollowTheGateway(t *testing.T) {
	if got := WalletFeeOperationTypes(); len(got) != 15 || !slices.Contains(got, "CARD_AUTH") || !slices.Contains(got, "CASHOUT_ATM") || !slices.Contains(got, "CRYPTO_TRANSFER") || !slices.Contains(got, "BULK_PAYOUT_IBAN") {
		t.Fatalf("fee operation types %v", got)
	}
	if !slices.Contains(WalletOperationTypes(), WalletOperationTypeFeeGoodwillCredit) {
		t.Fatal("FEE_GOODWILL_CREDIT missing")
	}
	if got := WalletFeeResultKinds(); !slices.Equal(got, []string{"NO_TARIFF", "TARIFF", "OWN_FEE", "DISCOUNT", "FREE", "ALLOWANCE"}) {
		t.Fatalf("result kinds %v", got)
	}
	if got := WalletFeeReasons(); !slices.Equal(got, []string{"NO_FEE", "TARIFF", "OWN_FEE", "DISCOUNT", "FREE", "ALLOWANCE"}) {
		t.Fatalf("fee reasons %v", got)
	}
	if len(WalletInitiationChannels()) != 14 {
		t.Fatal("initiation channels")
	}
}

func TestWalletFeeRequoteIsRecognised(t *testing.T) {
	for _, message := range []string{
		"quote expired: fee changed since quote — re-quote required",
		"quote expired: fee quote is no longer valid — re-quote required",
		"quote expired: fee schedule version changed since quote — re-quote required",
	} {
		if !IsWalletFeeRequoteRequired(WalletFeeErrorValidation, message) {
			t.Fatalf("not recognised: %s", message)
		}
	}
	if !IsWalletFeeRequoteRequired(WalletFeeErrorQuoteInvalid, "") {
		t.Fatal("altered token not recognised")
	}
	if IsWalletFeeRequoteRequired(WalletFeeErrorValidation, "amount must be positive") || IsWalletFeeRequoteRequired("WALLET_LIMIT_EXCEEDED", "quote expired: re-quote required") {
		t.Fatal("false positive")
	}
}

func TestWalletFeeRequoteAndBulkShortfallAreReadFromTheAnswer(t *testing.T) {
	client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 400, `{"success":false,"code":"WALLET_VALIDATION","message":"quote expired: fee changed since quote — re-quote required"}`)
	})
	_, err := client.Wallet.Transfers.InitiateW2Iban(context.Background(), map[string]any{"endUserId": "eu-1", "sourceWalletAccountId": "acc-1", "beneficiaryName": "Ada", "iban": "TR330006100519786457841326", "amount": "50000", "currency": "TRY", "feeQuoteToken": "signed.quote"}, testWalletKey)
	if !IsWalletFeeRequoteError(err) {
		t.Fatalf("requote not recognised: %v", err)
	}
	if strings.Contains(err.Error(), "quote expired") {
		t.Fatal("the gateway message must not be kept")
	}

	client, _ = newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 400, `{"success":false,"code":"WALLET_VALIDATION","message":"amount must be positive"}`)
	})
	_, err = client.Wallet.Transfers.InitiateW2Iban(context.Background(), map[string]any{"endUserId": "eu-1", "sourceWalletAccountId": "acc-1", "beneficiaryName": "Ada", "iban": "TR330006100519786457841326", "amount": "50000", "currency": "TRY"}, testWalletKey)
	if IsWalletFeeRequoteError(err) {
		t.Fatal("false positive")
	}

	client, _ = newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 422, `{"success":false,"code":"WALLET_BULK_INSUFFICIENT_FUNDS","message":"short","details":{"requiredMinor":"150310","availableMinor":"150000","shortfallMinor":"310","amountMinor":"150000","feeTotalMinor":"300","taxTotalMinor":"10","currency":"TRY","note":"x"}}`)
	})
	_, err = client.Wallet.BulkPayouts.Approve(context.Background(), "batch-1", true, "")
	var api *APIError
	if !errors.As(err, &api) || api.Details["shortfallMinor"] != "310" || api.Details["currency"] != "TRY" || len(api.Details) != 7 {
		t.Fatalf("details %+v", api)
	}
}

func TestWalletCardFeeStatusAndFeeRefundPurpose(t *testing.T) {
	if !slices.Equal(WalletCardFeeStatuses(), []string{"NONE", "RESERVED", "CHARGED", "RETURNED"}) {
		t.Fatal("card fee statuses")
	}
	if movement, ok := WalletFeeRefundMovement("FEE_REFUND:CASHOUT_ATM"); !ok || movement != "CASHOUT_ATM" {
		t.Fatal("refund movement")
	}
	for _, purpose := range []string{"", "ORDER", "FEE_REFUND:", "FEE_REFUND:x y"} {
		if _, ok := WalletFeeRefundMovement(purpose); ok {
			t.Fatalf("not a refund: %q", purpose)
		}
	}
}

func walletTestBasket() []any {
	return []any{
		map[string]any{"id": "COFFEE-250", "name": "Coffee", "price": "3990", "category1": "Food", "itemType": "PHYSICAL", "quantity": "2", "unitPrice": "1995"},
		map[string]any{"id": "SHIPPING", "name": "Shipping", "price": "1000", "category1": "Shipping", "itemType": "VIRTUAL", "unit": WalletBasketUnitService},
	}
}

const walletTestBasketJSON = `[{"id":"COFFEE-250","name":"Coffee","price":"3990","category1":"Food","itemType":"PHYSICAL","quantity":"2","unitPrice":"1995"},{"id":"SHIPPING","name":"Shipping","price":"1000","category1":"Shipping","itemType":"VIRTUAL","unit":"SERVICE"}]`

func TestWalletBasketIsSentWithPaymentsCollectionsAndMerchantDynamicQR(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{}}`)
	})
	ctx := context.Background()
	if _, err := client.Wallet.Payments.Request(ctx, map[string]any{"amount": "4990", "currency": "TRY", "paymentPurpose": "ORDER", "buyerWalletNo": "5001234567", "orderDescription": "2 items", "basketItems": walletTestBasket()}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.Payments.Collect(ctx, map[string]any{"code": "123456789012", "amount": "4990", "currency": "TRY", "basketItems": walletTestBasket()}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wallet.QR.Create(ctx, map[string]any{"qrType": WalletQRTypeMerchantDynamic, "currency": "TRY", "amount": "4990", "basketItems": walletTestBasket()}, testWalletKey); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if want := `{"amount":"4990","currency":"TRY","paymentPurpose":"ORDER","basketItems":` + walletTestBasketJSON + `,"buyerWalletNo":"5001234567","orderDescription":"2 items"}`; string(sent[0].Body) != want {
		t.Fatalf("payment body %s", sent[0].Body)
	}
	if want := `{"code":"123456789012","amount":"4990","currency":"TRY","basketItems":` + walletTestBasketJSON + `}`; string(sent[1].Body) != want {
		t.Fatalf("collect body %s", sent[1].Body)
	}
	if want := `{"qrType":"MERCHANT_DYNAMIC","currency":"TRY","amount":"4990","basketItems":` + walletTestBasketJSON + `}`; string(sent[2].Body) != want {
		t.Fatalf("QR body %s", sent[2].Body)
	}
}

func TestWalletBadBasketIsRefusedBeforeSending(t *testing.T) {
	payment := func(change func(body map[string]any, item map[string]any)) func(*Client) error {
		return func(c *Client) error {
			basket := walletTestBasket()
			body := map[string]any{"amount": "4990", "currency": "TRY", "paymentPurpose": "ORDER", "basketItems": basket}
			change(body, basket[1].(map[string]any))
			_, err := c.Wallet.Payments.Request(context.Background(), body, testWalletKey)
			return err
		}
	}
	cases := map[string]func(*Client) error{
		"no basket":          payment(func(body, _ map[string]any) { delete(body, "basketItems") }),
		"empty basket":       payment(func(body, _ map[string]any) { body["basketItems"] = []any{} }),
		"too many items":     payment(func(body, item map[string]any) { body["basketItems"] = slices.Repeat([]any{item}, 201) }),
		"total mismatch":     payment(func(body, _ map[string]any) { body["amount"] = "4991" }),
		"insurance field":    payment(func(_, item map[string]any) { item["insuranceCategory"] = "TRAVEL" }),
		"blank category1":    payment(func(_, item map[string]any) { item["category1"] = "" }),
		"numeric price":      payment(func(_, item map[string]any) { item["price"] = 1000 }),
		"unknown item type":  payment(func(_, item map[string]any) { item["itemType"] = "SERVICE" }),
		"unknown unit":       payment(func(_, item map[string]any) { item["unit"] = "BOX" }),
		"zero quantity":      payment(func(_, item map[string]any) { item["quantity"] = "0.000" }),
		"quantity digits":    payment(func(_, item map[string]any) { item["quantity"] = "1.2345" }),
		"VAT rate above 100": payment(func(_, item map[string]any) { item["vatRate"] = "100.5" }),
		"decimal VAT amount": payment(func(_, item map[string]any) { item["vatAmount"] = "1.5" }),
		"long description":   payment(func(body, _ map[string]any) { body["orderDescription"] = strings.Repeat("x", 141) }),
		"merchant dynamic QR without a basket": func(c *Client) error {
			_, err := c.Wallet.QR.Create(context.Background(), map[string]any{"qrType": WalletQRTypeMerchantDynamic, "currency": "TRY", "amount": "4990"}, testWalletKey)
			return err
		},
		"basket on a person-to-person QR": func(c *Client) error {
			_, err := c.Wallet.QR.Create(context.Background(), map[string]any{"qrType": WalletQRTypeP2PDynamic, "currency": "TRY", "amount": "4990", "basketItems": walletTestBasket()}, testWalletKey)
			return err
		},
	}
	for name, call := range cases {
		client, requests := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), requests())
	}
}

func TestWalletBasketValuesFollowTheGateway(t *testing.T) {
	if !slices.Equal(WalletBasketUnits(), []string{"PIECE", "KG", "G", "L", "ML", "M", "HOUR", "DAY", "MONTH", "SERVICE"}) {
		t.Fatal("basket units")
	}
	if !slices.Equal(WalletBasketItemRequired(), []string{"id", "name", "price", "category1", "itemType"}) {
		t.Fatal("basket item fields")
	}
	if WalletBasketErrorTotalMismatch != "WALLET_BASKET_TOTAL_MISMATCH" || WalletBasketErrorRequired != "WALLET_BASKET_REQUIRED" {
		t.Fatal("basket error codes")
	}
}
