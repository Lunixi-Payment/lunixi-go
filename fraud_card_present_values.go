package lunixi

import (
	"slices"
	"sort"
	"strings"
)

// Card-present (physical POS) wire values. Terminal, store, cashier and
// card-reading details travel with the decision request in pointOfSale (with
// channel "card_present") and flat on an ingested event. Every field is
// optional. A value outside a dictionary is dropped from a decision request
// (the decision still runs) and is a 400 at event ingest. There is no field
// for a card number, track data, PIN or CVV: identify the card with your own
// digest or token (payment.cardFingerprint). Ids are letters, digits and
// ". _ : @ / -" (1-128 characters); amounts are minor-unit integer strings
// with a currency.

// FraudCardPresentChannel is the channel of a card-present decision request.
const FraudCardPresentChannel = "card_present"

// FraudPosSettlementEventType is the event type of the bank's end-of-day
// versus your system; it needs settlement.bankCount or settlement.bankAmount.
const FraudPosSettlementEventType = "settlement_reported"

var (
	fraudPosOperationKinds          = []string{"pos_sale", "pos_preauth", "pos_preauth_close", "pos_void", "pos_refund", "pos_unmatched_refund"}
	fraudPosPaymentInstruments      = []string{"card", "meal_card", "gift_card", "city_card", "qr", "wallet", "cash", "bank_transfer", "other"}
	fraudPosEntryModes              = []string{"chip", "contactless", "swipe", "manual", "qr", "other"}
	fraudPosCardholderVerifications = []string{"pin", "signature", "consumer_device", "none"}
	fraudPosCardTypes               = []string{"credit", "debit", "prepaid"}
	fraudPosTerminalEventTypes      = []string{"terminal_relocated", "terminal_bank_list_changed", "terminal_software_changed", "terminal_went_offline", "terminal_came_online", "terminal_paired", "terminal_pairing_rejected", "terminal_key_rotated"}
	fraudPosCashierEventTypes       = []string{"cashier_login_failed", "cashier_locked"}
	fraudPointOfSaleFields          = []string{"terminalId", "terminalLocation", "storeId", "registerId", "cashierId", "timezone", "paymentInstrument", "entryMode", "cardholderVerification", "offlineApproved", "fallbackUsed", "cardType", "cardDomestic", "terminalSoftwareVersion", "original"}
	fraudPointOfSaleLocationFields  = []string{"country", "city", "district"}
	fraudPointOfSaleOriginalFields  = []string{"paymentId", "transactionRef", "occurredAt", "amount", "currency", "terminalId", "storeId", "cashierId", "cardFingerprint"}
	fraudPosEventFields             = []string{"terminalCountry", "terminalCity", "terminalDistrict", "terminalTimezone", "terminalSoftwareVersion", "storeId", "registerId", "cashierId", "paymentInstrument", "entryMode", "cardholderVerification", "offlineApproved", "fallbackUsed", "cardType", "cardDomestic", "cardCountry", "original", "settlement"}
	fraudPosSettlementFields        = []string{"businessDate", "bankCount", "bankAmount", "systemCount", "systemAmount", "currency"}
)

// FraudPosOperationKinds returns the card-present operation kinds (operationKind).
func FraudPosOperationKinds() []string { return slices.Clone(fraudPosOperationKinds) }

// FraudPosPaymentInstruments returns the payment instruments.
func FraudPosPaymentInstruments() []string { return slices.Clone(fraudPosPaymentInstruments) }

// FraudPosEntryModes returns how a card can be read at the terminal.
func FraudPosEntryModes() []string { return slices.Clone(fraudPosEntryModes) }

// FraudPosCardholderVerifications returns the cardholder verification methods.
func FraudPosCardholderVerifications() []string {
	return slices.Clone(fraudPosCardholderVerifications)
}

// FraudPosCardTypes returns the card types.
func FraudPosCardTypes() []string { return slices.Clone(fraudPosCardTypes) }

// FraudPosTerminalEventTypes returns the terminal event types (event ingest).
func FraudPosTerminalEventTypes() []string { return slices.Clone(fraudPosTerminalEventTypes) }

// FraudPosCashierEventTypes returns the cashier event types (event ingest).
func FraudPosCashierEventTypes() []string { return slices.Clone(fraudPosCashierEventTypes) }

// FraudPosContextEventTypes returns every card-present context event type
// accepted by event ingest: terminal, cashier and end-of-day.
func FraudPosContextEventTypes() []string {
	return slices.Concat(fraudPosTerminalEventTypes, fraudPosCashierEventTypes, []string{FraudPosSettlementEventType})
}

// FraudPointOfSaleFields returns the keys of pointOfSale.
func FraudPointOfSaleFields() []string { return slices.Clone(fraudPointOfSaleFields) }

// FraudPointOfSaleLocationFields returns the keys of pointOfSale.terminalLocation.
func FraudPointOfSaleLocationFields() []string { return slices.Clone(fraudPointOfSaleLocationFields) }

// FraudPointOfSaleOriginalFields returns the keys of original: the original
// transaction of a refund, void or pre-authorization close.
func FraudPointOfSaleOriginalFields() []string { return slices.Clone(fraudPointOfSaleOriginalFields) }

// FraudPosEventFields returns the card-present fields that sit flat on an
// ingested event.
func FraudPosEventFields() []string { return slices.Clone(fraudPosEventFields) }

// FraudPosSettlementFields returns the keys of an event's settlement object.
func FraudPosSettlementFields() []string { return slices.Clone(fraudPosSettlementFields) }

// validatePointOfSale checks only the key set: a value outside a dictionary
// is dropped by the service and the decision still runs. An unknown key fails
// locally, which also keeps raw card data out of the request.
func validatePointOfSale(value any) error {
	pos, err := fraudKeys(value, "pointOfSale", fraudPointOfSaleFields)
	if err != nil {
		return err
	}
	for name, allowed := range map[string][]string{"terminalLocation": fraudPointOfSaleLocationFields, "original": fraudPointOfSaleOriginalFields} {
		if nested, ok := pos[name]; ok && nested != nil {
			if _, err := fraudKeys(nested, "pointOfSale."+name, allowed); err != nil {
				return err
			}
		}
	}
	return nil
}

func fraudKeys(value any, path string, allowed []string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, invalid(path + " must be an object")
	}
	var unknown []string
	for key := range object {
		if !slices.Contains(allowed, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, invalid("unknown key(s) in " + path + ": " + strings.Join(unknown, ", ") + "; never send a card number, track data, PIN or CVV, identify the card with payment.cardFingerprint")
	}
	return object, nil
}
