package lunixi

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
)

// Modes of a routing pin (RoutingPin.Mode): what happens when the pinned
// provider or connection cannot take the payment.
//
// RoutingPinModePrefer (the gateway's default) sends the first attempt to the
// target; when it cannot take the payment the platform routes it as usual and
// the response says so (routing.outcome FALLBACK with a reason).
// RoutingPinModeStrict uses only the target: when it cannot take the payment
// the gateway answers 422 payment.routing.pin_not_eligible before any bank
// call, and with a CredentialID there is no failover to another connection.
//
// On a method other than card the provider pin is always strict (the method
// block's providerCode rule); the mode then applies to the connection choice.
const (
	RoutingPinModePrefer = "PREFER"
	RoutingPinModeStrict = "STRICT"
)

// Outcomes of a pinned payment (routing.outcome of the response, the payment
// detail and webhooks, and of an installment quote's data.routing). In a quote
// with a STRICT pin whose target does not offer the installment the outcome is
// empty (null on the wire): the installment is answered as not offered
// (offered false) and the reason says why.
const (
	// RoutingPinOutcomeApplied: the payment went to the pinned target.
	RoutingPinOutcomeApplied = "APPLIED"
	// RoutingPinOutcomeFallback: PREFER only; the target could not take the
	// payment and the platform routed it (see the reason).
	RoutingPinOutcomeFallback = "FALLBACK"
)

// Reasons why the target could not take the payment: routing.reason of a
// FALLBACK and details.reason of 422 payment.routing.pin_not_eligible. The
// list may grow; treat an unknown value as "not eligible".
const (
	RoutingPinReasonInactive                 = "INACTIVE"
	RoutingPinReasonMaintenance              = "MAINTENANCE"
	RoutingPinReasonCapacity                 = "CAPACITY"
	RoutingPinReasonEnvironmentMismatch      = "ENVIRONMENT_MISMATCH"
	RoutingPinReasonCurrencyNotSupported     = "CURRENCY_NOT_SUPPORTED"
	RoutingPinReasonAmountOutOfRange         = "AMOUNT_OUT_OF_RANGE"
	RoutingPinReasonInstallmentNotAuthorized = "INSTALLMENT_NOT_AUTHORIZED"
	RoutingPinReasonThreeDSNotSupported      = "THREE_DS_NOT_SUPPORTED"
	RoutingPinReasonTwoDNotSupported         = "TWO_D_NOT_SUPPORTED"
	RoutingPinReasonBankNotEnabled           = "BANK_NOT_ENABLED"
	// RoutingPinReasonRewardBinding: a card reward selection is bound to
	// another connection (PREFER: the pin is dropped).
	RoutingPinReasonRewardBinding = "REWARD_BINDING"
)

// Error codes of the routing pin (APIError.Code).
const (
	// RoutingPinErrorCredentialUnknown: 400, credentialId is not one of your
	// connections.
	RoutingPinErrorCredentialUnknown = "payment.routing.credential_unknown"
	// RoutingPinErrorProviderNotConnected: 400, providerCode is not connected
	// to your account (the same answer in STRICT and PREFER).
	RoutingPinErrorProviderNotConnected = "payment.routing.provider_not_connected"
	// RoutingPinErrorPinMismatch: 400, the pin does not fit the request;
	// details.mismatch is a RoutingPinMismatch* value.
	RoutingPinErrorPinMismatch = "payment.routing.pin_mismatch"
	// RoutingPinErrorPinNotEligible: 422 (STRICT), the target cannot take this
	// payment; details.reason is a RoutingPinReason* value. Nothing was
	// charged.
	RoutingPinErrorPinNotEligible = "payment.routing.pin_not_eligible"
	// RoutingPinErrorPinConflict: 422 (STRICT), the pin conflicts with a card
	// reward selection bound to another connection.
	RoutingPinErrorPinConflict = "payment.routing.pin_conflict"
	// RoutingPinErrorPinViolation: 500, the payment could not be completed;
	// nothing was charged. Retry later.
	RoutingPinErrorPinViolation = "payment.routing.pin_violation"
	// RoutingPinErrorInstallmentQuotePinMismatch: 422, the installment quote
	// was made with another pin (or without one). Ask for a new quote with the
	// same routing.
	RoutingPinErrorInstallmentQuotePinMismatch = "installment.quote.pin_mismatch"
)

// Values of details.mismatch of 400 payment.routing.pin_mismatch: what does
// not fit.
const (
	// RoutingPinMismatchProviderCredential: the connection (credentialId)
	// does not belong to routing.providerCode.
	RoutingPinMismatchProviderCredential = "PROVIDER_CREDENTIAL"
	// RoutingPinMismatchBlockProvider: the method block's providerCode
	// differs from routing.providerCode.
	RoutingPinMismatchBlockProvider = "BLOCK_PROVIDER"
	// RoutingPinMismatchPaymentMethod: the target does not support this
	// payment method (or none of the checkout's methods).
	RoutingPinMismatchPaymentMethod = "PAYMENT_METHOD"
	// RoutingPinMismatchEnvironment: payment link, the target has no
	// connection in the link's environment (details.environment).
	RoutingPinMismatchEnvironment = "ENVIRONMENT"
)

// Status of a connection in Payments.Connections.List (ACTIVE, MAINTENANCE,
// INACTIVE) and in the payment.connection.status_changed event (Status,
// PreviousStatus; also DELETED).
const (
	PaymentConnectionStatusActive = "ACTIVE"
	// PaymentConnectionStatusMaintenance is listed so you can see why a
	// STRICT pin to it answers 422.
	PaymentConnectionStatusMaintenance = "MAINTENANCE"
	PaymentConnectionStatusInactive    = "INACTIVE"
	// PaymentConnectionStatusDeleted is only in the event: the connection was
	// deleted. A deleted connection is not listed.
	PaymentConnectionStatusDeleted = "DELETED"
)

// Environment of a connection.
const (
	PaymentConnectionEnvironmentLive = "LIVE"
	PaymentConnectionEnvironmentTest = "TEST"
)

// PaymentConnectionEventStatusChanged is delivered when the status of one of
// your connections changes (put into or taken out of maintenance,
// deactivated, reactivated or deleted), so a STRICT integration learns about
// it before a payment is refused. It belongs to the payment.* events.
const PaymentConnectionEventStatusChanged = "payment.connection.status_changed"

var paymentConnectionStatusChangedFields = []string{
	"credentialId", "merchantId", "providerCode", "displayName", "environment", "status", "previousStatus",
}

// PaymentConnectionStatusChangedFields returns the fields of the
// payment.connection.status_changed event data. The returned slice is a fresh
// copy.
func PaymentConnectionStatusChangedFields() []string {
	return slices.Clone(paymentConnectionStatusChangedFields)
}

var routingPinFields = []string{"providerCode", "credentialId", "mode"}

var routingPinResultFields = []string{"requested", "outcome", "reason"}

var paymentConnectionFields = []string{
	"credentialId", "providerCode", "providerName", "displayName", "paymentMethods", "environment", "status",
	"supports2D", "supports3DS", "installment", "currencies",
}

var listPaymentConnectionsOptions = []string{"paymentMethod"}

var routingPinModes = []string{RoutingPinModePrefer, RoutingPinModeStrict}

var credentialIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// RoutingPinFields returns the fields of the routing request object. The
// returned slice is a fresh copy.
func RoutingPinFields() []string { return slices.Clone(routingPinFields) }

// RoutingPinResultFields returns the fields of the routing result of a pinned
// payment. The returned slice is a fresh copy.
func RoutingPinResultFields() []string { return slices.Clone(routingPinResultFields) }

// PaymentConnectionFields returns the fields of one row of
// GET /payments/connections. The returned slice is a fresh copy.
func PaymentConnectionFields() []string { return slices.Clone(paymentConnectionFields) }

// RoutingPinModes returns PREFER and STRICT. The returned slice is a fresh
// copy.
func RoutingPinModes() []string { return slices.Clone(routingPinModes) }

// RoutingPin pins a payment to a provider and/or one of your connections
// (the routing object of a payment, intent, split leg, payment link,
// subscription or installment quote). At least one of ProviderCode and
// CredentialID is required; empty fields are left out. CredentialID is a
// connection id from Payments.Connections.List or the panel; keep it in your
// configuration, it does not change. Mode is RoutingPinModePrefer (default
// when empty) or RoutingPinModeStrict. Whether the connection is yours and
// belongs to the provider is checked by the gateway.
type RoutingPin struct {
	ProviderCode string `json:"providerCode,omitempty"`
	CredentialID string `json:"credentialId,omitempty"`
	Mode         string `json:"mode,omitempty"`
}

func (p RoutingPin) validate(path string) error {
	if p.ProviderCode == "" && p.CredentialID == "" {
		return invalid(path + " needs providerCode, credentialId or both")
	}
	if p.ProviderCode != "" && !providerCodePattern.MatchString(p.ProviderCode) {
		return invalid(path + ".providerCode must be a provider code (letters, digits, _ and -)")
	}
	if p.CredentialID != "" && !credentialIDPattern.MatchString(p.CredentialID) {
		return invalid(path + ".credentialId must be a connection id (uuid) from Payments.Connections.List")
	}
	if p.Mode != "" && !slices.Contains(routingPinModes, p.Mode) {
		return invalid(path + ".mode must be PREFER or STRICT")
	}
	return nil
}

// routingPinOf checks the routing value of a raw body (a JSON object, a
// RoutingPin or a *RoutingPin) and returns it as a RoutingPin.
func routingPinOf(value any, path string) (RoutingPin, error) {
	switch v := value.(type) {
	case RoutingPin:
		return v, v.validate(path)
	case *RoutingPin:
		if v == nil {
			return RoutingPin{}, invalid(path + " must be an object; leave it out for no pin")
		}
		return *v, v.validate(path)
	}
	generic, err := toGeneric(value)
	if err != nil {
		return RoutingPin{}, err
	}
	object, ok := generic.(map[string]any)
	if !ok {
		return RoutingPin{}, invalid(path + " must be an object such as {\"credentialId\": ..., \"mode\": \"STRICT\"}")
	}
	var pin RoutingPin
	for _, key := range sortedKeys(object) {
		if !slices.Contains(routingPinFields, key) {
			return RoutingPin{}, invalid("unknown " + path + " field: " + key + "; " + path + " takes providerCode, credentialId and mode")
		}
		entry := object[key]
		if entry == nil {
			continue
		}
		text, isText := entry.(string)
		if !isText {
			return RoutingPin{}, invalid(path + "." + key + " must be a string")
		}
		switch key {
		case "providerCode":
			pin.ProviderCode = text
		case "credentialId":
			pin.CredentialID = text
		case "mode":
			pin.Mode = text
		}
	}
	return pin, pin.validate(path)
}

// validateRoutingMember checks body[field] when it is present. method is the
// payment method ("" when the body names none) and blockProviderCode the
// providerCode of a non-card method block ("" when there is none): both
// codes must be equal, and BANK_TRANSFER takes no routing.
func validateRoutingMember(body map[string]any, field, method, blockProviderCode string) error {
	value, has := body[field]
	if !has {
		return nil
	}
	if value == nil {
		return invalid(field + " must be an object; leave it out for no pin")
	}
	pin, err := routingPinOf(value, field)
	if err != nil {
		return err
	}
	return checkRoutingFor(pin, field, method, blockProviderCode)
}

func checkRoutingFor(pin RoutingPin, path, method, blockProviderCode string) error {
	if method == PaymentMethodBankTransfer {
		return invalid("paymentMethod BANK_TRANSFER takes no " + path + ": the platform picks its single provider")
	}
	if blockProviderCode != "" && pin.ProviderCode != "" && pin.ProviderCode != blockProviderCode {
		return invalid(path + ".providerCode (" + pin.ProviderCode + ") must equal the method block's providerCode (" + blockProviderCode + ")")
	}
	return nil
}

// validateRoutingJSON checks the top-level routing of a raw JSON body.
func validateRoutingJSON(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	value, err := decodeGeneric(raw)
	if err != nil {
		return err
	}
	body, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	return validateRoutingMember(body, "routing", "", "")
}

// RoutingPinResult is the routing result of a pinned payment's response,
// detail and webhooks, and of an installment quote. A request without a pin
// carries none.
type RoutingPinResult struct {
	// Requested is the pin as sent (mode filled in by the gateway).
	Requested RoutingPin `json:"requested"`
	// Outcome is RoutingPinOutcomeApplied or RoutingPinOutcomeFallback; empty
	// only in an installment quote with a STRICT pin whose target does not
	// offer the installment.
	Outcome string `json:"outcome"`
	// Reason is a RoutingPinReason* value when the pin was not applied;
	// unknown values are passed through as they are.
	Reason string `json:"reason,omitempty"`
}

// RoutingResult reads data.routing of a payment response, payment detail or
// installment quote (Payments.InstallmentOptions). It returns nil when the
// request carried no pin.
func (r *Response) RoutingResult() *RoutingPinResult {
	if r == nil || len(r.Data) == 0 {
		return nil
	}
	var data struct {
		Routing *RoutingPinResult `json:"routing"`
	}
	if json.Unmarshal(r.Data, &data) != nil {
		return nil
	}
	return data.Routing
}

// PaymentConnection is one row of GET /payments/connections. Secrets and
// provider-side account numbers are never returned.
type PaymentConnection struct {
	CredentialID string `json:"credentialId"`
	// ProviderCode is the code to send in RoutingPin.ProviderCode.
	ProviderCode string `json:"providerCode"`
	ProviderName string `json:"providerName"`
	// DisplayName is the name you gave the connection.
	DisplayName    string   `json:"displayName"`
	PaymentMethods []string `json:"paymentMethods"`
	// Environment is PaymentConnectionEnvironmentLive or Test.
	Environment string `json:"environment"`
	// Status is a PaymentConnectionStatus* value.
	Status      string   `json:"status"`
	Supports2D  bool     `json:"supports2D"`
	Supports3DS bool     `json:"supports3DS"`
	Installment bool     `json:"installment"`
	Currencies  []string `json:"currencies"`
}

// PaymentConnectionList is the data of GET /payments/connections.
type PaymentConnectionList struct {
	Connections []PaymentConnection `json:"connections"`
}

// PaymentConnections reads data.connections of a connections.list response.
func (r *Response) PaymentConnections() ([]PaymentConnection, error) {
	if r == nil {
		return nil, invalid("response")
	}
	var list PaymentConnectionList
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &list); err != nil {
			return nil, err
		}
	}
	return list.Connections, nil
}

// PaymentConnectionsClient lists your payment provider connections
// (Client.Payments.Connections): the accounts a payment can be pinned to with
// RoutingPin.CredentialID.
//
// Call it when you set up your integration, not before each payment: a
// connection's credentialId does not change for its lifetime, so keep it in
// your configuration (for example one connection for blocked settlement and
// one for next-day settlement). A pin with ProviderCode only needs no listing.
type PaymentConnectionsClient struct{ client *Client }

// List reads GET /payments/connections (signed, server only). The rows are
// ordered by providerCode, then displayName; connections in maintenance and
// inactive ones are listed too, deleted ones are not. Read them with
// Response.PaymentConnections. paymentMethod "" lists every connection; a
// code lists the connections of that method only ("QR" is sent as QR_CODE),
// and an unknown code is a 400 payment.method.unknown.
func (c *PaymentConnectionsClient) List(ctx context.Context, paymentMethod string) (*Response, error) {
	request := Request{Method: "GET", Path: "/api/v1/payments/connections"}
	if paymentMethod != "" {
		code, err := NormalizePaymentMethod(paymentMethod)
		if err != nil {
			return nil, err
		}
		request.Query = url.Values{"paymentMethod": {code}}
	}
	return c.client.Do(ctx, request)
}

// ListPaymentConnectionsOptions returns the query options of
// Payments.Connections.List. The returned slice is a fresh copy.
func ListPaymentConnectionsOptions() []string { return slices.Clone(listPaymentConnectionsOptions) }

// PaymentConnectionStatusChanged is the data of a verified
// payment.connection.status_changed webhook
// (PaymentConnectionStatusChangedFields). Raw keeps the whole data for fields
// not read here.
type PaymentConnectionStatusChanged struct {
	CredentialID string
	MerchantID   string
	ProviderCode string
	DisplayName  string
	// Environment is the connection's environment
	// (PaymentConnectionEnvironment*).
	Environment string
	// Status is the new status (a PaymentConnectionStatus* value;
	// PaymentConnectionStatusDeleted when the connection was deleted).
	Status string
	// PreviousStatus is the status before the change.
	PreviousStatus string
	Raw            json.RawMessage
}

// ParsePaymentConnectionStatusChanged reads a verified
// payment.connection.status_changed event. Another event type is
// ErrConfiguration.
func ParsePaymentConnectionStatusChanged(event *WebhookEvent) (*PaymentConnectionStatusChanged, error) {
	if event == nil || event.Type() != PaymentConnectionEventStatusChanged {
		got := ""
		if event != nil {
			got = event.Type()
		}
		return nil, invalid("expected a " + PaymentConnectionEventStatusChanged + " event, got " + strconv.Quote(got))
	}
	data := event.Data()
	var fields struct {
		CredentialID   string `json:"credentialId"`
		MerchantID     string `json:"merchantId"`
		ProviderCode   string `json:"providerCode"`
		DisplayName    string `json:"displayName"`
		Environment    string `json:"environment"`
		Status         string `json:"status"`
		PreviousStatus string `json:"previousStatus"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &fields); err != nil {
			return nil, err
		}
	}
	return &PaymentConnectionStatusChanged{
		CredentialID:   fields.CredentialID,
		MerchantID:     fields.MerchantID,
		ProviderCode:   fields.ProviderCode,
		DisplayName:    fields.DisplayName,
		Environment:    fields.Environment,
		Status:         fields.Status,
		PreviousStatus: fields.PreviousStatus,
		Raw:            data,
	}, nil
}
