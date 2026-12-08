package lunixi

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestFraudPointOfSaleKeysAreCheckedLocally(t *testing.T) {
	valid := map[string]any{
		"terminalId":       "T-0042",
		"terminalLocation": map[string]any{"country": "TR", "city": "Istanbul"},
		"entryMode":        "fallback_swipe", // outside the dictionary: left to the service, which drops it
		"original":         map[string]any{"paymentId": "pay_1", "amount": "125000", "currency": "TRY"},
	}
	if e := validatePointOfSale(valid); e != nil {
		t.Fatal(e)
	}
	for _, pos := range []any{
		map[string]any{"cardNumber": "4111"},
		map[string]any{"terminalLocation": map[string]any{"street": "x"}},
		map[string]any{"original": map[string]any{"pan": "x"}},
		"T-1",
	} {
		if e := validatePointOfSale(pos); !errors.Is(e, ErrConfiguration) {
			t.Fatalf("%v accepted: %v", pos, e)
		}
	}
	var client FraudClient
	if _, e := client.Evaluate(context.Background(), map[string]any{"pointOfSale": map[string]any{"pin": "1234"}}); !errors.Is(e, ErrConfiguration) {
		t.Fatalf("evaluate accepted an unknown pointOfSale key: %v", e)
	}
}

func TestFraudCardPresentValues(t *testing.T) {
	events := FraudPosContextEventTypes()
	if len(events) != 11 || events[10] != FraudPosSettlementEventType {
		t.Fatalf("context event types %v", events)
	}
	if !slices.Equal(FraudPosEntryModes(), []string{"chip", "contactless", "swipe", "manual", "qr", "other"}) {
		t.Fatal("entry modes")
	}
	if !fraudFields["pointOfSale"] || FraudCardPresentChannel != "card_present" {
		t.Fatal("pointOfSale field or channel")
	}
}
