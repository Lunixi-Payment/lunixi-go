package lunixi

import (
	"context"
	"encoding/json"
	"iter"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// BankPosClient — POS accounts, Client.BankConnect.PosAccounts: your
// merchant (acquiring) records at a connected bank — merchant accounts,
// terminals, POS transactions, the value date calendar and the end-of-day
// summary (/api/v1/bank-connect/pos-accounts, product BANK_CONNECT).
//
// These are the bank's records: every terminal of yours at the bank is
// included (other devices, virtual POS, e-commerce). They are read only on a
// connection whose capabilities include POS_ACQUIRING. Card numbers are
// masked; amounts are minor-unit text; a field without a value is null.
//
// Scopes: bank-connect:view for accounts, terminals and RequestSync;
// bank-connect:transactions:view for transactions, the statement and the day
// summary. Every call is signed, reads included. 404
// bank_connect.acquiring_account.not_found for an unknown POS account; 400
// bank_connect.acquiring.range_invalid for a range the service rejects.
// Filters are checked against BankPosFilters before anything is sent.
type BankPosClient struct{ client *Client }

const bankPosBase = bankConnectBase + "/pos-accounts"

var bankPosDayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ListAccounts lists your POS accounts. Filters: limit, cursor,
// connectionId.
func (p *BankPosClient) ListAccounts(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return p.list(ctx, "", nil, filters, "listPosAccounts")
}

// IterateAccounts yields every POS account matching the filters, page by
// page.
func (p *BankPosClient) IterateAccounts(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, p.ListAccounts)
}

// GetAccount reads one POS account.
func (p *BankPosClient) GetAccount(ctx context.Context, posAccountID string) (json.RawMessage, error) {
	r, err := p.read(ctx, "/:posAccountId", posAccountID, nil)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

// ListTerminals lists the terminals of a POS account. Filters: limit,
// cursor.
func (p *BankPosClient) ListTerminals(ctx context.Context, posAccountID string, filters map[string]any) (*CursorPage, error) {
	return p.list(ctx, "/:posAccountId/terminals", &posAccountID, filters, "listPosTerminals")
}

// IterateTerminals yields every terminal of a POS account, page by page.
func (p *BankPosClient) IterateTerminals(ctx context.Context, posAccountID string, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, func(ctx context.Context, page map[string]any) (*CursorPage, error) {
		return p.ListTerminals(ctx, posAccountID, page)
	})
}

// ListTransactions lists POS transactions (scope
// bank-connect:transactions:view).
//
// from (inclusive) / to (exclusive) filter on the transaction time: a
// time.Time or ISO-8601 text with a time zone, at most 92 days apart;
// without them the last 30 days. type takes one BankPosTransactionType*
// value or a list. cardBrand: VISA, MASTERCARD, TROY, AMEX (1–16 letters).
// minAmountMinor / maxAmountMinor are inclusive, non-negative minor-unit
// text. provisional true returns only intraday rows, false only final ones;
// an intraday row is updated in place by the bank's end-of-day record. Also
// limit, cursor, terminalId.
func (p *BankPosClient) ListTransactions(ctx context.Context, posAccountID string, filters map[string]any) (*CursorPage, error) {
	return p.list(ctx, "/:posAccountId/transactions", &posAccountID, filters, "listPosTransactions")
}

// IterateTransactions yields every POS transaction matching the filters.
func (p *BankPosClient) IterateTransactions(ctx context.Context, posAccountID string, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, func(ctx context.Context, page map[string]any) (*CursorPage, error) {
		return p.ListTransactions(ctx, posAccountID, page)
	})
}

// ListStatement lists the value date calendar (scope
// bank-connect:transactions:view): amounts to be credited per value date
// (gross, commission, service fee, net), oldest value date first. from / to
// are YYYY-MM-DD value dates, both inclusive; without from today, without to
// 60 days after today. Also limit, cursor, terminalId.
func (p *BankPosClient) ListStatement(ctx context.Context, posAccountID string, filters map[string]any) (*CursorPage, error) {
	return p.list(ctx, "/:posAccountId/statement", &posAccountID, filters, "listPosStatement")
}

// IterateStatement yields every value date line matching the filters.
func (p *BankPosClient) IterateStatement(ctx context.Context, posAccountID string, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, func(ctx context.Context, page map[string]any) (*CursorPage, error) {
		return p.ListStatement(ctx, posAccountID, page)
	})
}

// GetDaySummary reads the end-of-day status and totals of one day
// (businessDate YYYY-MM-DD, Turkey time; scope
// bank-connect:transactions:view). status is a BankPosDayStatus* value.
func (p *BankPosClient) GetDaySummary(ctx context.Context, posAccountID, businessDate string) (json.RawMessage, error) {
	day, err := bankPosDay(businessDate, "businessDate")
	if err != nil {
		return nil, err
	}
	path, err := fillRoutePath(bankPosBase+"/:posAccountId/days/:businessDate", map[string]string{"posAccountId": posAccountID, "businessDate": day})
	if err != nil {
		return nil, err
	}
	r, err := p.client.Do(ctx, Request{Method: "GET", Path: path})
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

// RequestSync brings the intraday read forward (no body): {acquiringAccountId,
// syncStatus, scheduledAt, coalesced}. SCHEDULED with scheduledAt when the
// bank's read interval has not passed; a request while one is waiting joins
// it (coalesced true).
func (p *BankPosClient) RequestSync(ctx context.Context, posAccountID string) (json.RawMessage, error) {
	path, err := fillRoutePath(bankPosBase+"/:posAccountId/sync", map[string]string{"posAccountId": posAccountID})
	if err != nil {
		return nil, err
	}
	r, err := p.client.Do(ctx, Request{Method: "POST", Path: path})
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

func (p *BankPosClient) read(ctx context.Context, template, posAccountID string, query url.Values) (*Response, error) {
	path, err := fillRoutePath(bankPosBase+template, map[string]string{"posAccountId": posAccountID})
	if err != nil {
		return nil, err
	}
	return p.client.Do(ctx, Request{Method: "GET", Path: path, Query: query})
}

// list reads one page; posAccountID is nil for the account list itself.
func (p *BankPosClient) list(ctx context.Context, template string, posAccountID *string, filters map[string]any, route string) (*CursorPage, error) {
	query, err := bankPosQuery(filters, route)
	if err != nil {
		return nil, err
	}
	var r *Response
	if posAccountID == nil {
		r, err = p.client.Do(ctx, Request{Method: "GET", Path: bankPosBase + template, Query: query})
	} else {
		r, err = p.read(ctx, template, *posAccountID, query)
	}
	if err != nil {
		return nil, err
	}
	return envelopePage(r), nil
}

// ── Filters ──────────────────────────────────────────────────────────────

func bankPosQuery(filters map[string]any, route string) (url.Values, error) {
	allowed := bankPosFilters[route]
	if err := unknownFilters(filters, allowed, "POS account"); err != nil {
		return nil, err
	}
	query := url.Values{}
	for _, key := range allowed {
		value := filters[key]
		if emptyFilter(value) {
			continue
		}
		text, err := bankPosFilterValue(key, value, route)
		if err != nil {
			return nil, err
		}
		query.Set(key, text)
	}
	if route == "listPosTransactions" {
		if err := bankPosRanges(filters, query); err != nil {
			return nil, err
		}
	}
	return query, nil
}

func bankPosFilterValue(key string, value any, route string) (string, error) {
	switch key {
	case "limit":
		return pageLimit(value, BankConnectMaxLimit)
	case "cursor":
		return pageCursor(value, bankConnectCursorMax)
	case "connectionId", "terminalId":
		return requiredText(value, key)
	case "from", "to":
		if route == "listPosStatement" {
			text, _ := value.(string)
			return bankPosDay(text, key)
		}
		return timeText(value, key)
	case "type":
		return valueList(key, value, BankPosTransactionTypes())
	case "cardBrand":
		text, ok := value.(string)
		text = strings.TrimSpace(text)
		if !ok || !bankPosCardBrandPattern.MatchString(text) {
			return "", invalid("'cardBrand' must be a card brand such as VISA, MASTERCARD, TROY or AMEX")
		}
		return text, nil
	case "minAmountMinor", "maxAmountMinor":
		text, ok := value.(string)
		if !ok || !validMinor(text, false, false) {
			return "", invalid("'" + key + "' must be a non-negative canonical string in minor units")
		}
		return text, nil
	case "provisional":
		flag, ok := value.(bool)
		if !ok {
			return "", invalid("'provisional' must be true or false")
		}
		return strconv.FormatBool(flag), nil
	}
	return "", invalid("unknown POS account filter '" + key + "'")
}

// bankPosRanges applies the transaction window rules when both ends are
// readable: from <= to, at most 92 days; minAmountMinor <= maxAmountMinor.
func bankPosRanges(filters map[string]any, query url.Values) error {
	from, okFrom := instantOf(filters["from"])
	to, okTo := instantOf(filters["to"])
	if okFrom && okTo {
		if from.After(to) {
			return invalid("'from' must not be after 'to'")
		}
		if to.Sub(from) > BankPosTransactionRangeMaxDays*24*time.Hour {
			return invalid("'from' and 'to' may be at most " + strconv.Itoa(BankPosTransactionRangeMaxDays) + " days apart")
		}
	}
	if query.Has("minAmountMinor") && query.Has("maxAmountMinor") {
		low, _ := strconv.ParseInt(query.Get("minAmountMinor"), 10, 64)
		high, _ := strconv.ParseInt(query.Get("maxAmountMinor"), 10, 64)
		if low > high {
			return invalid("'minAmountMinor' must not be greater than 'maxAmountMinor'")
		}
	}
	return nil
}

// bankPosDay reads a YYYY-MM-DD date, trimmed.
func bankPosDay(value, field string) (string, error) {
	day := strings.TrimSpace(value)
	if !bankPosDayPattern.MatchString(day) {
		return "", invalid("'" + field + "' must be a date in YYYY-MM-DD form")
	}
	return day, nil
}
