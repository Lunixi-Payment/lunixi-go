package lunixi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestBankConnectTransactionFilters(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"items":[{"transactionId":"tx-1","amountMinor":"150075"}]},"pageInfo":{"hasMore":true,"nextCursor":"c2","totalCount":null}}`)
	})
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.FixedZone("TRT", 3*3600))
	page, err := client.BankConnect.ListTransactions(context.Background(), map[string]any{
		"accountId":      []string{"acc-1", " acc-2 "},
		"bookedFrom":     from,
		"bookedTo":       "2026-11-01T00:00:00+03:00",
		"direction":      BankTransactionDirectionCredit,
		"canonicalType":  []string{BankTransactionTypeTransferIn, BankTransactionTypeFX},
		"minAmountMinor": "0",
		"maxAmountMinor": "500000",
		"limit":          50,
		"cursor":         "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || !page.HasMore || page.NextCursor != "c2" || page.TotalCount != nil {
		t.Fatalf("page %+v", page)
	}
	sent := requests()
	want := "/api/v1/bank-connect/transactions?accountId=acc-1%2Cacc-2&bookedFrom=2026-09-30T21%3A00%3A00.000Z&bookedTo=2026-11-01T00%3A00%3A00%2B03%3A00&canonicalType=TRANSFER_IN%2CFX&direction=CREDIT&limit=50&maxAmountMinor=500000&minAmountMinor=0"
	if len(sent) != 1 || sent[0].Method != "GET" || sent[0].URI != want || sent[0].Key != "" {
		t.Fatalf("request %+v", sent)
	}
}

func TestBankConnectFilterRules(t *testing.T) {
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = "acc"
	}
	cases := map[string]func(*Client) error{
		"unknown filter": func(c *Client) error {
			_, err := c.BankConnect.ListAccounts(context.Background(), map[string]any{"environment": "LIVE"})
			return err
		},
		"limit zero": func(c *Client) error {
			_, err := c.BankConnect.ListBanks(context.Background(), map[string]any{"limit": 0})
			return err
		},
		"limit 101": func(c *Client) error {
			_, err := c.BankConnect.ListBanks(context.Background(), map[string]any{"limit": 101})
			return err
		},
		"account status set": func(c *Client) error {
			_, err := c.BankConnect.ListAccounts(context.Background(), map[string]any{"status": BankConnectionStatusDegraded})
			return err
		},
		"connection status list": func(c *Client) error {
			_, err := c.BankConnect.ListConnections(context.Background(), map[string]any{"status": []string{BankConnectionStatusActive, "BROKEN"}})
			return err
		},
		"101 account ids": func(c *Client) error {
			_, err := c.BankConnect.ListBalances(context.Background(), map[string]any{"accountId": ids})
			return err
		},
		"account id with comma": func(c *Client) error {
			_, err := c.BankConnect.ListBalances(context.Background(), map[string]any{"accountId": "a,b"})
			return err
		},
		"numeric amount": func(c *Client) error {
			_, err := c.BankConnect.ListTransactions(context.Background(), map[string]any{"minAmountMinor": 100})
			return err
		},
		"min above max": func(c *Client) error {
			_, err := c.BankConnect.ListTransactions(context.Background(), map[string]any{"minAmountMinor": "500", "maxAmountMinor": "100"})
			return err
		},
		"bookedTo alone": func(c *Client) error {
			_, err := c.BankConnect.ListTransactions(context.Background(), map[string]any{"bookedTo": "2026-11-01T00:00:00Z"})
			return err
		},
		"from after to": func(c *Client) error {
			_, err := c.BankConnect.ListTransactions(context.Background(), map[string]any{"bookedFrom": "2026-11-02T00:00:00Z", "bookedTo": "2026-11-01T00:00:00Z"})
			return err
		},
		"window over 92 days": func(c *Client) error {
			_, err := c.BankConnect.ListTransactions(context.Background(), map[string]any{"bookedFrom": "2026-01-01T00:00:00Z", "bookedTo": "2026-04-03T00:00:01Z"})
			return err
		},
		"currency": func(c *Client) error {
			_, err := c.BankConnect.ListAccounts(context.Background(), map[string]any{"currency": "TL"})
			return err
		},
	}
	for name, call := range cases {
		client, requests := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), requests())
	}
}

func TestBankConnectRecordsAndSync(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.Method == "POST" {
			productJSON(w, 202, `{"success":true,"data":{"accountId":"acc-1","syncStatus":"SCHEDULED","minSyncIntervalSeconds":900}}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":{"accountId":"acc-1"}}`)
	})
	ctx := context.Background()
	if _, err := client.BankConnect.GetAccount(ctx, "acc-1"); err != nil {
		t.Fatal(err)
	}
	data, err := client.BankConnect.RequestSync(ctx, "acc-1")
	if err != nil || !strings.Contains(string(data), BankSyncStatusScheduled) {
		t.Fatalf("sync %s %v", data, err)
	}
	sent := requests()
	if sent[0].URI != "/api/v1/bank-connect/accounts/acc-1" || sent[1].Method != "POST" || sent[1].URI != "/api/v1/bank-connect/accounts/acc-1/sync" || len(sent[1].Body) != 0 || sent[1].Key != "" {
		t.Fatalf("requests %+v", sent)
	}
}

func TestBankTransferCreateGeneratesKeyAndRetriesWithIt(t *testing.T) {
	client, requests := newProductClient(t, 2, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 0 {
			productJSON(w, 503, `{"success":false,"code":"bank_connect.unavailable"}`)
			return
		}
		productJSON(w, 201, `{"success":true,"data":{"transfer":{"id":"bt-1","status":"SUBMITTED","amountMinor":"150075"},"stepUp":null,"replayed":false}}`)
	})
	result, err := client.BankConnect.Transfers.Create(context.Background(), map[string]any{
		"accountId":      "acc-1",
		"receiverIban":   " TR330006100519786457841326 ",
		"receiverName":   "Ada Lovelace",
		"amountMinor":    "150075",
		"currency":       "try",
		"paymentPurpose": "SALARY_01",
		"description":    "",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(result.IdempotencyKey) || result.StatusCode != 201 || result.Replayed || result.Transfer() == nil {
		t.Fatalf("result %+v", result)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].Key != result.IdempotencyKey || sent[1].Key != result.IdempotencyKey || string(sent[0].Body) != string(sent[1].Body) {
		t.Fatalf("attempts %+v", sent)
	}
	want := `{"accountId":"acc-1","amountMinor":"150075","receiverIban":"TR330006100519786457841326","receiverName":"Ada Lovelace","currency":"TRY","paymentPurpose":"SALARY_01"}`
	if sent[0].URI != "/api/v1/bank-connect/transfers" || string(sent[0].Body) != want {
		t.Fatalf("request %s %s", sent[0].URI, sent[0].Body)
	}
}

func TestBankTransferKeepsTheCallersKeyAndReadsReplay(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 201, `{"success":true,"data":{"order":{"id":"fx-1","status":"SUBMITTED"},"replayed":true}}`)
	})
	result, err := client.BankConnect.FX.CreateOrder(context.Background(), map[string]any{"quoteId": "q-1"}, "payout-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if result.IdempotencyKey != "payout-2026-0001" || !result.Replayed || result.Order() == nil {
		t.Fatalf("result %+v", result)
	}
	if sent := requests(); sent[0].Key != "payout-2026-0001" || sent[0].URI != "/api/v1/bank-connect/fx/orders" || string(sent[0].Body) != `{"quoteId":"q-1"}` {
		t.Fatalf("request %+v", sent[0])
	}
}

func TestBankTransferRefusesBeforeSending(t *testing.T) {
	transfer := func() map[string]any {
		return map[string]any{"accountId": "acc-1", "receiverIban": "TR330006100519786457841326", "receiverName": "Ada", "amountMinor": "100"}
	}
	cases := map[string]func(*Client) error{
		"unknown field": func(c *Client) error {
			request := transfer()
			request["environment"] = "LIVE"
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"missing field": func(c *Client) error {
			request := transfer()
			delete(request, "receiverName")
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"numeric amount": func(c *Client) error {
			request := transfer()
			request["amountMinor"] = 100
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"zero amount": func(c *Client) error {
			request := transfer()
			request["amountMinor"] = "0"
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"short name": func(c *Client) error {
			request := transfer()
			request["receiverName"] = "A"
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"long IBAN": func(c *Client) error {
			request := transfer()
			request["receiverIban"] = strings.Repeat("1", 43)
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"purpose": func(c *Client) error {
			request := transfer()
			request["paymentPurpose"] = "salary payment"
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"description": func(c *Client) error {
			request := transfer()
			request["description"] = strings.Repeat("ç", 141)
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"short key": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Create(context.Background(), transfer(), "short")
			return err
		},
		"quote with both amounts": func(c *Client) error {
			_, err := c.BankConnect.FX.CreateQuote(context.Background(), map[string]any{"sourceAccountId": "a", "targetAccountId": "b", "sourceAmountMinor": "1", "targetAmountMinor": "2"})
			return err
		},
		"quote without amount": func(c *Client) error {
			_, err := c.BankConnect.FX.CreateQuote(context.Background(), map[string]any{"sourceAccountId": "a", "targetAccountId": "b"})
			return err
		},
		"quote same account": func(c *Client) error {
			_, err := c.BankConnect.FX.CreateQuote(context.Background(), map[string]any{"sourceAccountId": "a", "targetAccountId": "a", "sourceAmountMinor": "1"})
			return err
		},
		"order description": func(c *Client) error {
			_, err := c.BankConnect.FX.CreateOrder(context.Background(), map[string]any{"quoteId": "q", "description": strings.Repeat("x", 141)}, "")
			return err
		},
		"transfer status filter": func(c *Client) error {
			_, err := c.BankConnect.Transfers.List(context.Background(), map[string]any{"status": BankFXOrderStatusCompleted + "X"})
			return err
		},
		"order filter": func(c *Client) error {
			_, err := c.BankConnect.FX.ListOrders(context.Background(), map[string]any{"accountId": "a"})
			return err
		},
		"purposes without connection": func(c *Client) error {
			_, err := c.BankConnect.Transfers.ListPurposes(context.Background(), " ")
			return err
		},
		"no receiver": func(c *Client) error {
			request := transfer()
			delete(request, "receiverIban")
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"two receivers": func(c *Client) error {
			request := transfer()
			request["recipientId"] = "rcp-1"
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"blank receiver id": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Create(context.Background(), map[string]any{"accountId": "acc-1", "receiverAccountId": "  ", "amountMinor": "100"}, "")
			return err
		},
		"save recipient field": func(c *Client) error {
			request := transfer()
			request["saveRecipient"] = map[string]any{"name": "Ada"}
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"save recipient not an object": func(c *Client) error {
			request := transfer()
			request["saveRecipient"] = true
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"save recipient nickname": func(c *Client) error {
			request := transfer()
			request["saveRecipient"] = map[string]any{"nickname": strings.Repeat("n", 65)}
			_, err := c.BankConnect.Transfers.Create(context.Background(), request, "")
			return err
		},
		"preview without receiver": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Preview(context.Background(), map[string]any{"accountId": "acc-1", "amountMinor": "100"})
			return err
		},
		"preview with two receivers": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Preview(context.Background(), map[string]any{"accountId": "acc-1", "amountMinor": "100", "recipientId": "rcp-1", "receiverAccountId": "acc-2"})
			return err
		},
		"preview name": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Preview(context.Background(), map[string]any{"accountId": "acc-1", "amountMinor": "100", "recipientId": "rcp-1", "receiverName": "Ada"})
			return err
		},
		"preview currency": func(c *Client) error {
			_, err := c.BankConnect.Transfers.Preview(context.Background(), map[string]any{"accountId": "acc-1", "amountMinor": "100", "recipientId": "rcp-1", "currency": "TL"})
			return err
		},
		"recipient without iban": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Create(context.Background(), map[string]any{"name": "Ada Lovelace"})
			return err
		},
		"recipient short name": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Create(context.Background(), map[string]any{"iban": "TR330006100519786457841326", "name": " A "})
			return err
		},
		"recipient long nickname": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Create(context.Background(), map[string]any{"iban": "TR330006100519786457841326", "name": "Ada", "nickname": strings.Repeat("n", 65)})
			return err
		},
		"recipient update iban": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Update(context.Background(), "rcp-1", map[string]any{"iban": "TR330006100519786457841326"})
			return err
		},
		"recipient update nothing": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Update(context.Background(), "rcp-1", map[string]any{"name": nil})
			return err
		},
		"recipient update without id": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Update(context.Background(), " ", map[string]any{"name": "Ada"})
			return err
		},
		"recipient delete without id": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.Delete(context.Background(), "")
			return err
		},
		"recipient search": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.List(context.Background(), map[string]any{"q": strings.Repeat("q", 65)})
			return err
		},
		"recipient filter": func(c *Client) error {
			_, err := c.BankConnect.TransferRecipients.List(context.Background(), map[string]any{"status": BankTransferStatusCompleted})
			return err
		},
	}
	for name, call := range cases {
		client, requests := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), requests())
	}
}

func TestBankTransferPreviewAndReceivers(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/preview") {
			productJSON(w, 200, `{"success":true,"data":{"rail":"FAST","arrival":"INSTANT","receiverBank":{"code":"0134","name":"DenizBank","logoUrl":null},"receiverIbanMasked":"TR** **26","ownAccount":null,"fastStatus":"ACTIVE","notes":["fast_participants_unknown"]}}`)
			return
		}
		productJSON(w, 201, `{"success":true,"data":{"transfer":{"id":"bt-1","status":"SUBMITTED","plannedRail":"FAST","railFallbackFrom":null,"recipientId":"rcp-1","receiverAccountId":null},"stepUp":null,"replayed":false}}`)
	})
	ctx := context.Background()
	preview, err := client.BankConnect.Transfers.Preview(ctx, map[string]any{"accountId": "acc-1", "recipientId": " rcp-1 ", "amountMinor": "150075", "currency": "try", "receiverIban": ""})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(preview), BankTransferArrivalInstant) || !strings.Contains(string(preview), BankTransferPreviewNoteFastParticipantsUnknown) {
		t.Fatalf("preview %s", preview)
	}
	created, err := client.BankConnect.Transfers.Create(ctx, map[string]any{
		"accountId":     "acc-1",
		"recipientId":   "rcp-1",
		"amountMinor":   "100",
		"saveRecipient": map[string]any{"nickname": " Landlord "},
	}, "payout-2026-0002")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(created.Transfer()), `"plannedRail":"FAST"`) {
		t.Fatalf("transfer %s", created.Transfer())
	}
	internal, err := client.BankConnect.Transfers.Create(ctx, map[string]any{"accountId": "acc-1", "receiverAccountId": "acc-2", "amountMinor": "100", "saveRecipient": map[string]any{"nickname": ""}}, "")
	if err != nil || internal.StatusCode != 201 {
		t.Fatalf("internal %+v %v", internal, err)
	}
	sent := requests()
	if len(sent) != 3 {
		t.Fatalf("requests %+v", sent)
	}
	if sent[0].Method != "POST" || sent[0].URI != "/api/v1/bank-connect/transfers/preview" || sent[0].Key != "" || !sent[0].Signed || string(sent[0].Body) != `{"accountId":"acc-1","amountMinor":"150075","recipientId":"rcp-1","currency":"TRY"}` {
		t.Fatalf("preview request %+v %s", sent[0], sent[0].Body)
	}
	if sent[1].Key != "payout-2026-0002" || string(sent[1].Body) != `{"accountId":"acc-1","amountMinor":"100","recipientId":"rcp-1","saveRecipient":{"nickname":"Landlord"}}` {
		t.Fatalf("create request %+v %s", sent[1], sent[1].Body)
	}
	if !uuidV4.MatchString(sent[2].Key) || string(sent[2].Body) != `{"accountId":"acc-1","amountMinor":"100","receiverAccountId":"acc-2","saveRecipient":{}}` {
		t.Fatalf("internal request %+v %s", sent[2], sent[2].Body)
	}
}

func TestBankTransferRecipients(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch r.Method {
		case "GET":
			productJSON(w, 200, `{"success":true,"data":{"items":[{"recipientId":"rcp-1","ibanMasked":"TR** **26","name":"Ada Lovelace","nickname":null,"useCount":0}]},"pageInfo":{"hasMore":false,"nextCursor":null}}`)
		case "DELETE":
			productJSON(w, 200, `{"success":true,"data":{"deleted":true}}`)
		case "POST":
			productJSON(w, 201, `{"success":true,"data":{"recipientId":"rcp-1","nickname":"Ada"}}`)
		default:
			productJSON(w, 200, `{"success":true,"data":{"recipientId":"rcp-1","nickname":null}}`)
		}
	})
	ctx := context.Background()
	page, err := client.BankConnect.TransferRecipients.List(ctx, map[string]any{"q": " ada ", "limit": 10, "cursor": ""})
	if err != nil || len(page.Items) != 1 || page.HasMore {
		t.Fatalf("page %+v %v", page, err)
	}
	if _, err = client.BankConnect.TransferRecipients.Create(ctx, map[string]any{"iban": " TR330006100519786457841326 ", "name": " Ada Lovelace ", "nickname": " Ada "}); err != nil {
		t.Fatal(err)
	}
	if _, err = client.BankConnect.TransferRecipients.Update(ctx, "rcp-1", map[string]any{"nickname": ""}); err != nil {
		t.Fatal(err)
	}
	deleted, err := client.BankConnect.TransferRecipients.Delete(ctx, "rcp-1")
	if err != nil || !strings.Contains(string(deleted), `"deleted":true`) {
		t.Fatalf("delete %s %v", deleted, err)
	}
	sent := requests()
	if len(sent) != 4 {
		t.Fatalf("requests %+v", sent)
	}
	if sent[0].Method != "GET" || sent[0].URI != "/api/v1/bank-connect/transfer-recipients?limit=10&q=ada" {
		t.Fatalf("list %+v", sent[0])
	}
	if sent[1].Method != "POST" || sent[1].URI != "/api/v1/bank-connect/transfer-recipients" || sent[1].Key != "" || string(sent[1].Body) != `{"iban":"TR330006100519786457841326","name":"Ada Lovelace","nickname":"Ada"}` {
		t.Fatalf("create %+v %s", sent[1], sent[1].Body)
	}
	if sent[2].Method != "PATCH" || sent[2].URI != "/api/v1/bank-connect/transfer-recipients/rcp-1" || string(sent[2].Body) != `{"nickname":""}` {
		t.Fatalf("update %+v %s", sent[2], sent[2].Body)
	}
	if sent[3].Method != "DELETE" || sent[3].URI != "/api/v1/bank-connect/transfer-recipients/rcp-1" || len(sent[3].Body) != 0 {
		t.Fatalf("delete %+v", sent[3])
	}
	for _, request := range sent {
		if !request.Signed {
			t.Fatalf("unsigned %+v", request)
		}
	}
}

func TestBankTransferListFilters(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":{"items":[]},"pageInfo":{"hasMore":false,"nextCursor":null}}`)
	})
	_, err := client.BankConnect.Transfers.List(context.Background(), map[string]any{
		"status":      []string{BankTransferStatusCompleted, BankTransferStatusReturned},
		"createdFrom": time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		"accountId":   "acc-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent := requests(); sent[0].URI != "/api/v1/bank-connect/transfers?accountId=acc-1&createdFrom=2026-11-01T00%3A00%3A00.000Z&status=COMPLETED%2CRETURNED" {
		t.Fatalf("request %s", sent[0].URI)
	}
}

func TestBankConnectWebhookData(t *testing.T) {
	received := productWebhook(t, `{"id":"evt-1","type":"bank_account.transaction.received","data":{"transactionId":"tx-1","accountId":"acc-1","connectionId":"con-1","bankEftCode":"0062","bankName":"Bank","direction":"CREDIT","amountMinor":"150075","currency":"TRY","bookedAt":"2026-11-15T09:00:00Z","valueAt":null,"receivedAt":"2026-11-15T09:01:00Z","canonicalType":"TRANSFER_IN","description":"Invoice 42","counterpartyNameMasked":"A** L***","counterpartyIbanMasked":null,"receiptNo":null}}`)
	data, err := ParseBankAccountTransactionReceived(received)
	if err != nil {
		t.Fatal(err)
	}
	if data.TransactionID != "tx-1" || data.AmountMinor != "150075" || data.ValueAt != nil || data.Description == nil || *data.Description != "Invoice 42" {
		t.Fatalf("data %+v", data)
	}
	if _, err = ParseBankTransferWebhook(received); !errors.Is(err, ErrWebhook) {
		t.Fatalf("a bank-account event read as a transfer: %v", err)
	}
	transfer := productWebhook(t, `{"id":"evt-1","type":"bank_transfer.failed","data":{"transferId":"bt-1","connectionId":"con-1","accountId":"acc-1","bankEftCode":"0062","bankName":"Bank","status":"FAILED","rail":null,"amountMinor":"100","currency":"TRY","receiverIbanMasked":"TR** **26","receiverNameMasked":"A** L***","paymentPurpose":null,"description":null,"failureCode":"bank_connect.transfer.insufficient_balance","idempotencyKey":"payout-1","createdAt":"2026-11-15T09:00:00Z","completedAt":null,"failedAt":"2026-11-15T09:02:00Z","returnedAt":null}}`)
	event, err := ParseBankTransferWebhook(transfer)
	if err != nil {
		t.Fatal(err)
	}
	if event.Status != BankTransferStatusFailed || event.Rail != nil || event.FailureCode == nil || event.IdempotencyKey != "payout-1" {
		t.Fatalf("event %+v", event)
	}
	numeric := productWebhook(t, `{"id":"evt-1","type":"bank_transfer.created","data":{"transferId":"bt-1","amountMinor":100}}`)
	if _, err = ParseBankTransferWebhook(numeric); !errors.Is(err, ErrWebhook) {
		t.Fatalf("numeric amount: %v", err)
	}
	payment := productWebhook(t, `{"id":"evt-1","type":"payment.bank_transfer.underpaid","data":{"amountMinor":"100"}}`)
	if _, err = ParseBankTransferWebhook(payment); !errors.Is(err, ErrWebhook) {
		t.Fatalf("payment event read as a bank transfer: %v", err)
	}
}

func TestBankConnectionProviderChangedWebhook(t *testing.T) {
	changed := productWebhook(t, `{"id":"evt-1","type":"bank_connection.provider_changed","data":{"previousConnectionId":"con-1","connectionId":"con-2","bankEftCode":"0134","bankName":"Bank","previousProviderCode":"PROVIDER_A","providerCode":"PROVIDER_B","providerDisplayName":"Provider B","status":"ACTIVE","accountLinks":[{"fromAccountId":"acc-1","toAccountId":"acc-2","matchedBy":"IBAN"},{"fromAccountId":"acc-3","toAccountId":"acc-4","matchedBy":"FUTURE_RULE"}],"changedAt":"2026-12-04T10:00:00.000Z"}}`)
	data, err := ParseBankConnectionProviderChanged(changed)
	if err != nil {
		t.Fatal(err)
	}
	if data.PreviousConnectionID != "con-1" || data.ConnectionID != "con-2" || data.PreviousProviderCode != "PROVIDER_A" || data.ProviderCode != "PROVIDER_B" || data.Status != BankConnectionStatusActive || data.ChangedAt != "2026-12-04T10:00:00.000Z" {
		t.Fatalf("data %+v", data)
	}
	want := []BankConnectionAccountLink{{FromAccountID: "acc-1", ToAccountID: "acc-2", MatchedBy: BankAccountLinkMatchedByIBAN}, {FromAccountID: "acc-3", ToAccountID: "acc-4", MatchedBy: "FUTURE_RULE"}}
	if !slices.Equal(data.AccountLinks, want) {
		t.Fatalf("account links %+v", data.AccountLinks)
	}
	nulls := productWebhook(t, `{"id":"evt-1","type":"bank_connection.provider_changed","data":{"previousConnectionId":"con-1","connectionId":"con-2","bankEftCode":"0134","bankName":null,"previousProviderCode":"PROVIDER_A","providerCode":"PROVIDER_B","providerDisplayName":null,"status":"PENDING_SETUP","accountLinks":[],"changedAt":"2026-12-04T10:00:00.000Z"}}`)
	if data, err = ParseBankConnectionProviderChanged(nulls); err != nil || data.BankName != "" || data.ProviderDisplayName != "" || len(data.AccountLinks) != 0 {
		t.Fatalf("null fields: %+v %v", data, err)
	}
	missing := productWebhook(t, `{"id":"evt-1","type":"bank_connection.provider_changed","data":{"previousConnectionId":"con-1","providerCode":"PROVIDER_B"}}`)
	if _, err = ParseBankConnectionProviderChanged(missing); !errors.Is(err, ErrWebhook) {
		t.Fatalf("missing connectionId: %v", err)
	}
	links := productWebhook(t, `{"id":"evt-1","type":"bank_connection.provider_changed","data":{"previousConnectionId":"con-1","connectionId":"con-2","providerCode":"PROVIDER_B","accountLinks":{"fromAccountId":"acc-1"}}}`)
	if _, err = ParseBankConnectionProviderChanged(links); !errors.Is(err, ErrWebhook) {
		t.Fatalf("accountLinks not a list: %v", err)
	}
	if _, err = ParseBankTransferWebhook(changed); !errors.Is(err, ErrWebhook) {
		t.Fatalf("a connection event read as a transfer: %v", err)
	}
	pos := productWebhook(t, `{"id":"evt-1","type":"bank_pos.day_closed","data":{"acquiringAccountId":"pa-1"}}`)
	if _, err = ParseBankConnectionProviderChanged(pos); !errors.Is(err, ErrWebhook) {
		t.Fatalf("a POS event read as a connection event: %v", err)
	}
}

func TestBankConnectProviderAndCapabilityValues(t *testing.T) {
	if !slices.Equal(BankConnectionEventTypes(), []string{"bank_connection.provider_changed"}) || BankConnectionEventPattern != "bank_connection.*" {
		t.Fatalf("connection events %v %s", BankConnectionEventTypes(), BankConnectionEventPattern)
	}
	if !slices.Equal(BankProviderKinds(), []string{"BANK_DIRECT", "AGGREGATOR", "SIMULATOR"}) || !slices.Equal(BankOnboardingModes(), []string{"MANUAL", "API"}) {
		t.Fatalf("provider values %v %v", BankProviderKinds(), BankOnboardingModes())
	}
	if !slices.Equal(BankCapabilityStatuses(), []string{"ENABLED", "DISABLED", "SETUP_REQUIRED", "BANK_DENIED", "UNAVAILABLE"}) {
		t.Fatalf("capability statuses %v", BankCapabilityStatuses())
	}
	if !slices.Equal(BankCapabilityStatusReasons(), []string{"merchant_disabled", "credential_fields", "signing_certificate", "provider_denied", "not_supported_by_provider"}) {
		t.Fatalf("capability status reasons %v", BankCapabilityStatusReasons())
	}
	if !slices.Equal(BankAccountLinkMatchedByValues(), []string{"IBAN", "ACCOUNT_NUMBER"}) || BankConnectionStatusReasonProviderMigrated != "provider_migrated" {
		t.Fatalf("matchedBy %v", BankAccountLinkMatchedByValues())
	}
	codes := []string{BankConnectErrorCapabilityDisabled, BankConnectErrorCapabilityInUseByCollection, BankConnectErrorProviderNotAvailable}
	if !slices.Equal(codes, []string{"bank_connect.capability.disabled", "bank_connect.capability.in_use_by_collection", "bank_connect.connection.provider_not_available"}) {
		t.Fatalf("error codes %v", codes)
	}
}
