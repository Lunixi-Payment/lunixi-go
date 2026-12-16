package lunixi

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Unit of a wallet basket item (how quantity is counted); the gateway default
// is PIECE.
const (
	WalletBasketUnitPiece   = "PIECE"
	WalletBasketUnitKG      = "KG"
	WalletBasketUnitG       = "G"
	WalletBasketUnitL       = "L"
	WalletBasketUnitML      = "ML"
	WalletBasketUnitM       = "M"
	WalletBasketUnitHour    = "HOUR"
	WalletBasketUnitDay     = "DAY"
	WalletBasketUnitMonth   = "MONTH"
	WalletBasketUnitService = "SERVICE"
)

var walletBasketUnits = []string{
	WalletBasketUnitPiece, WalletBasketUnitKG, WalletBasketUnitG, WalletBasketUnitL, WalletBasketUnitML,
	WalletBasketUnitM, WalletBasketUnitHour, WalletBasketUnitDay, WalletBasketUnitMonth, WalletBasketUnitService,
}

// WalletBasketUnits lists every WalletBasketUnit value.
func WalletBasketUnits() []string { return slices.Clone(walletBasketUnits) }

// 400 basket errors of the wallet payment, collect and QR routes; nothing is
// booked.
const (
	// WalletBasketErrorRequired: basketItems is missing (payment request,
	// collect, merchant dynamic QR).
	WalletBasketErrorRequired = "WALLET_BASKET_REQUIRED"
	// WalletBasketErrorInvalid: an item or orderDescription is not valid, or a
	// basket was sent where none is taken.
	WalletBasketErrorInvalid = "WALLET_BASKET_INVALID"
	// WalletBasketErrorTotalMismatch: the item prices do not add up to amount.
	WalletBasketErrorTotalMismatch = "WALLET_BASKET_TOTAL_MISMATCH"
	// WalletBasketErrorTooLarge: more than 200 items, or a basket larger than
	// 128 KB.
	WalletBasketErrorTooLarge = "WALLET_BASKET_TOO_LARGE"
)

// WalletBasketMaxItems is the most items a wallet basket takes.
const WalletBasketMaxItems = 200

// WalletOrderDescriptionMax is the longest orderDescription, in characters.
const WalletOrderDescriptionMax = 140

var walletBasketItemOptional = []string{
	"category2", "productCategory", "quantity", "unit", "unitPrice", "discountAmount",
	"vatRate", "vatAmount", "sku", "barcode", "description", "imageUrl", "productUrl",
}

var (
	walletBasketItemRequired  = []string{"id", "name", "price", "category1", "itemType"}
	walletBasketAmountFields  = []string{"price", "unitPrice", "discountAmount", "vatAmount"}
	walletBasketDetailFields  = []string{"basketItems", "orderDescription", "basketItemCount", "basketDigest"}
	walletBasketItemTypes     = []string{"PHYSICAL", "VIRTUAL"}
	walletBasketQuantityRegex = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})(\.[0-9]{1,3})?$`)
	walletBasketVatRateRegex  = regexp.MustCompile(`^(0|[1-9][0-9]?|100)(\.[0-9]{1,2})?$`)
)

// WalletBasketItemRequired lists the required fields of a basket item (the
// card basket item); price is the line total in minor units.
func WalletBasketItemRequired() []string { return slices.Clone(walletBasketItemRequired) }

// WalletBasketItemOptional lists the optional fields of a basket item.
func WalletBasketItemOptional() []string { return slices.Clone(walletBasketItemOptional) }

// WalletBasketDetailFields lists the basket fields of a payment / operation
// detail (operation); all null without a basket.
func WalletBasketDetailFields() []string { return slices.Clone(walletBasketDetailFields) }

// walletBasket checks basketItems and orderDescription of a wallet payment,
// collect or QR body the way the gateway does before anything moves: the QR
// type rule, 1–200 items, known fields only, the required fields, minor-unit
// amounts, the itemType, unit, quantity and vatRate formats, the
// orderDescription length, and that the prices add up to amount. The gateway
// also checks unitPrice × quantity − discountAmount = price, barcode check
// digits, https links and the 128 KB size.
func walletBasket(name string, plain map[string]any) error {
	items, hasItems := plain["basketItems"]
	description, hasDescription := plain["orderDescription"]
	if name == "createQr" {
		takesBasket := plain["qrType"] == WalletQRTypeMerchantDynamic
		if !takesBasket && (hasItems || hasDescription) {
			return invalid("createQr takes basketItems and orderDescription only with qrType " + WalletQRTypeMerchantDynamic)
		}
		if takesBasket && !hasItems {
			return invalid("createQr requires basketItems with qrType " + WalletQRTypeMerchantDynamic)
		}
	}
	if !hasItems {
		if hasDescription {
			return invalid(name + ".orderDescription is sent with basketItems only")
		}
		return nil
	}
	list, ok := items.([]any)
	if !ok || len(list) == 0 {
		return invalid(name + ".basketItems must be a non-empty array")
	}
	if len(list) > WalletBasketMaxItems {
		return invalid(name + ".basketItems takes at most " + strconv.Itoa(WalletBasketMaxItems) + " items")
	}
	fields := append(slices.Clone(walletBasketItemRequired), walletBasketItemOptional...)
	total := new(big.Int)
	checked := make([]any, 0, len(list))
	for i, entry := range list {
		label := name + ".basketItems[" + strconv.Itoa(i) + "]"
		item, err := walletBasketItem(label, entry)
		if err != nil {
			return err
		}
		price, _ := new(big.Int).SetString(item["price"].(string), 10)
		total.Add(total, price)
		checked = append(checked, orderedFields(item, fields))
	}
	if hasDescription {
		text, ok := description.(string)
		if !ok || strings.TrimSpace(text) == "" || strings.TrimSpace(text) != text || utf8.RuneCountInString(text) > WalletOrderDescriptionMax {
			return invalid(name + ".orderDescription must be 1-" + strconv.Itoa(WalletOrderDescriptionMax) + " characters without leading or trailing spaces")
		}
	}
	if amount, ok := plain["amount"].(string); ok {
		if want, ok := new(big.Int).SetString(amount, 10); ok && want.Cmp(total) != 0 {
			return invalid(name + ": the basket item prices add up to " + total.String() + ", not to amount " + amount + "; they must be equal")
		}
	}
	plain["basketItems"] = checked
	return nil
}

func walletBasketItem(label string, entry any) (map[string]any, error) {
	object, ok := entry.(map[string]any)
	if !ok {
		return nil, invalid(label + " must be an object")
	}
	item := compactNil(object)
	if err := checkFieldNames(label, item, walletBasketItemRequired, walletBasketItemOptional, presentValue); err != nil {
		return nil, err
	}
	for _, field := range walletBasketAmountFields {
		if value, ok := item[field]; ok {
			text, isText := value.(string)
			if !isText || !validMinor(text, false, false) {
				return nil, invalid(label + "." + field + ` must be minor units as digit text (e.g. "12550" for 125.50)`)
			}
		}
	}
	if itemType, _ := item["itemType"].(string); !slices.Contains(walletBasketItemTypes, itemType) {
		return nil, invalid(label + ".itemType must be one of " + strings.Join(walletBasketItemTypes, ", "))
	}
	if unit, ok := item["unit"]; ok && !walletBasketUnit(unit) {
		return nil, invalid(label + ".unit must be one of " + strings.Join(walletBasketUnits, ", "))
	}
	if quantity, ok := item["quantity"]; ok && !walletBasketQuantity(quantity) {
		return nil, invalid(label + `.quantity must be a positive decimal text with at most 3 fraction digits (e.g. "2", "0.75")`)
	}
	if rate, ok := item["vatRate"]; ok && !walletBasketVatRate(rate) {
		return nil, invalid(label + `.vatRate must be a percentage text between 0 and 100 (e.g. "20", "8.5")`)
	}
	return item, nil
}

func walletBasketUnit(value any) bool {
	text, ok := value.(string)
	return ok && slices.Contains(walletBasketUnits, text)
}

func walletBasketQuantity(value any) bool {
	text, ok := value.(string)
	return ok && walletBasketQuantityRegex.MatchString(text) && strings.ContainsAny(text, "123456789")
}

func walletBasketVatRate(value any) bool {
	text, ok := value.(string)
	if !ok || !walletBasketVatRateRegex.MatchString(text) {
		return false
	}
	whole, fraction, _ := strings.Cut(text, ".")
	return whole != "100" || strings.Trim(fraction, "0") == ""
}
