package lunixi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBankPosReads(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case r.Method == "POST":
			productJSON(w, 202, `{"success":true,"data":{"acquiringAccountId":"pa-1","syncStatus":"SCHEDULED","scheduledAt":"2026-12-02T10:15:00Z","coalesced":true}}`)
		case strings.Contains(r.URL.Path, "/days/"):
			productJSON(w, 200, `{"success":true,"data":{"acquiringAccountId":"pa-1","businessDate":"2026-12-01","status":"COMPLETE","saleCount":3,"saleAmountMinor":"450000","netAmountMinor":"441000","currency":"TRY","completedAt":null}}`)
		case strings.HasSuffix(r.URL.Path, "/pos-accounts/pa-1"):
			productJSON(w, 200, `{"success":true,"data":{"acquiringAccountId":"pa-1","status":"ACTIVE","settlementAccountId":null}}`)
		default:
			productJSON(w, 200, `{"success":true,"data":{"items":[{"acquiringTransactionId":"ptx-1","type":"SALE","amountMinor":"150000","provisional":false}]},"pageInfo":{"hasMore":true,"nextCursor":"c2"}}`)
		}
	})
	ctx := context.Background()
	accounts, err := client.BankConnect.PosAccounts.ListAccounts(ctx, map[string]any{"connectionId": " con-1 ", "limit": 25})
	if err != nil || len(accounts.Items) != 1 || !accounts.HasMore || accounts.NextCursor != "c2" {
		t.Fatalf("accounts %+v %v", accounts, err)
	}
	account, err := client.BankConnect.PosAccounts.GetAccount(ctx, "pa-1")
	if err != nil || !strings.Contains(string(account), BankPosRecordStatusActive) {
		t.Fatalf("account %s %v", account, err)
	}
	if _, err = client.BankConnect.PosAccounts.ListTerminals(ctx, "pa-1", nil); err != nil {
		t.Fatal(err)
	}
	_, err = client.BankConnect.PosAccounts.ListTransactions(ctx, "pa-1", map[string]any{
		"from":           time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		"to":             "2026-12-01T00:00:00+03:00",
		"type":           []string{BankPosTransactionTypeSale, BankPosTransactionTypeRefund},
		"cardBrand":      " visa ",
		"minAmountMinor": "0",
		"maxAmountMinor": "100000",
		"provisional":    false,
		"terminalId":     "t-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.BankConnect.PosAccounts.ListStatement(ctx, "pa-1", map[string]any{"from": "2026-12-01", "to": " 2026-12-31 "}); err != nil {
		t.Fatal(err)
	}
	day, err := client.BankConnect.PosAccounts.GetDaySummary(ctx, "pa-1", " 2026-12-01 ")
	if err != nil || !strings.Contains(string(day), BankPosDayStatusComplete) {
		t.Fatalf("day %s %v", day, err)
	}
	queued, err := client.BankConnect.PosAccounts.RequestSync(ctx, "pa-1")
	if err != nil || !strings.Contains(string(queued), `"coalesced":true`) {
		t.Fatalf("sync %s %v", queued, err)
	}
	sent := requests()
	want := []string{
		"GET /api/v1/bank-connect/pos-accounts?connectionId=con-1&limit=25",
		"GET /api/v1/bank-connect/pos-accounts/pa-1",
		"GET /api/v1/bank-connect/pos-accounts/pa-1/terminals",
		"GET /api/v1/bank-connect/pos-accounts/pa-1/transactions?cardBrand=visa&from=2026-11-01T00%3A00%3A00.000Z&maxAmountMinor=100000&minAmountMinor=0&provisional=false&terminalId=t-1&to=2026-12-01T00%3A00%3A00%2B03%3A00&type=SALE%2CREFUND",
		"GET /api/v1/bank-connect/pos-accounts/pa-1/statement?from=2026-12-01&to=2026-12-31",
		"GET /api/v1/bank-connect/pos-accounts/pa-1/days/2026-12-01",
		"POST /api/v1/bank-connect/pos-accounts/pa-1/sync",
	}
	if len(sent) != len(want) {
		t.Fatalf("requests %+v", sent)
	}
	for i, request := range sent {
		if got := request.Method + " " + request.URI; got != want[i] || !request.Signed || request.Key != "" || len(request.Body) != 0 {
			t.Fatalf("request %d: %s (signed %v, key %q, body %s), want %s", i, got, request.Signed, request.Key, request.Body, want[i])
		}
	}
}

func TestBankPosIteratesPages(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 0 {
			productJSON(w, 200, `{"success":true,"data":{"items":[{"acquiringTerminalId":"pt-1"}]},"pageInfo":{"hasMore":true,"nextCursor":"c2"}}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":{"items":[{"acquiringTerminalId":"pt-2"}]},"pageInfo":{"hasMore":false,"nextCursor":null}}`)
	})
	count := 0
	for _, err := range client.BankConnect.PosAccounts.IterateTerminals(context.Background(), "pa-1", map[string]any{"limit": 1}) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	sent := requests()
	if count != 2 || len(sent) != 2 || sent[1].URI != "/api/v1/bank-connect/pos-accounts/pa-1/terminals?cursor=c2&limit=1" {
		t.Fatalf("count %d requests %+v", count, sent)
	}
}

func TestBankPosRefusesBeforeSending(t *testing.T) {
	cases := map[string]func(*Client) error{
		"unknown account filter": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListAccounts(context.Background(), map[string]any{"bankId": "b-1"})
			return err
		},
		"terminal filter": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTerminals(context.Background(), "pa-1", map[string]any{"status": BankPosRecordStatusActive})
			return err
		},
		"limit 101": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListAccounts(context.Background(), map[string]any{"limit": 101})
			return err
		},
		"blank account id": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.GetAccount(context.Background(), " ")
			return err
		},
		"type": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"type": []string{BankPosTransactionTypeSale, "CHARGEBACK"}})
			return err
		},
		"card brand": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"cardBrand": "VISA-1"})
			return err
		},
		"negative amount": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"minAmountMinor": "-1"})
			return err
		},
		"numeric amount": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"maxAmountMinor": 100})
			return err
		},
		"min above max": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"minAmountMinor": "500", "maxAmountMinor": "100"})
			return err
		},
		"from after to": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"from": "2026-11-02T00:00:00Z", "to": "2026-11-01T00:00:00Z"})
			return err
		},
		"window over 92 days": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-04-03T00:00:01Z"})
			return err
		},
		"provisional text": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListTransactions(context.Background(), "pa-1", map[string]any{"provisional": "true"})
			return err
		},
		"statement date form": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListStatement(context.Background(), "pa-1", map[string]any{"from": "2026/12/01"})
			return err
		},
		"statement time value": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListStatement(context.Background(), "pa-1", map[string]any{"to": time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)})
			return err
		},
		"statement amount filter": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.ListStatement(context.Background(), "pa-1", map[string]any{"minAmountMinor": "0"})
			return err
		},
		"business date": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.GetDaySummary(context.Background(), "pa-1", "2026-12-1")
			return err
		},
		"sync without account": func(c *Client) error {
			_, err := c.BankConnect.PosAccounts.RequestSync(context.Background(), "")
			return err
		},
	}
	for name, call := range cases {
		client, requests := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), requests())
	}
}

func TestBankPosDayClosedWebhook(t *testing.T) {
	closed := productWebhook(t, `{"id":"evt-1","type":"bank_pos.day_closed","data":{"acquiringAccountId":"pa-1","connectionId":"con-1","bankEftCode":"0134","bankName":"DenizBank","merchantNumber":"000123","businessDate":"2026-12-01","saleCount":3,"saleAmountMinor":"450000","refundCount":1,"refundAmountMinor":"500000","netAmountMinor":"-59000","commissionAmountMinor":"9000","currency":"TRY"}}`)
	data, err := ParseBankPosDayClosed(closed)
	if err != nil {
		t.Fatal(err)
	}
	if data.AcquiringAccountID != "pa-1" || data.BusinessDate != "2026-12-01" || data.SaleCount != 3 || data.NetAmountMinor != "-59000" || data.Currency != "TRY" {
		t.Fatalf("data %+v", data)
	}
	if _, err = ParseBankTransferWebhook(closed); !errors.Is(err, ErrWebhook) {
		t.Fatalf("a POS event read as a transfer: %v", err)
	}
	numeric := productWebhook(t, `{"id":"evt-1","type":"bank_pos.day_closed","data":{"acquiringAccountId":"pa-1","saleAmountMinor":450000}}`)
	if _, err = ParseBankPosDayClosed(numeric); !errors.Is(err, ErrWebhook) {
		t.Fatalf("numeric amount: %v", err)
	}
	transfer := productWebhook(t, `{"id":"evt-1","type":"bank_transfer.created","data":{"transferId":"bt-1","amountMinor":"100"}}`)
	if _, err = ParseBankPosDayClosed(transfer); !errors.Is(err, ErrWebhook) {
		t.Fatalf("a transfer event read as a POS day: %v", err)
	}
}
