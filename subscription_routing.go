package lunixi

import (
	"encoding/json"
	"strconv"
)

// SubscriptionRoutingPin is the pin of a subscription's routing and of the
// subscription.routing_pin_blocked event: a field not given is empty (null
// on the wire).
type SubscriptionRoutingPin struct {
	ProviderCode string `json:"providerCode"`
	CredentialID string `json:"credentialId"`
	// Mode is RoutingPinModePrefer or RoutingPinModeStrict.
	Mode string `json:"mode"`
}

// SubscriptionRoutingBlock is routing.blocked: the charges are stopped by the
// pin (SubscriptionRoutingBlockFields).
type SubscriptionRoutingBlock struct {
	// Code is the payment.routing.* error code.
	Code string `json:"code"`
	// Reason is a RoutingPinReason* value, or empty.
	Reason string `json:"reason"`
	// At is the ISO-8601 time the block was first seen, or empty.
	At string `json:"at"`
}

// SubscriptionRouting is the routing of a subscription with a pin
// (SubscriptionRoutingFields): the pin of its charges and, while they are
// stopped by the pin, Blocked.
type SubscriptionRouting struct {
	Requested SubscriptionRoutingPin `json:"requested"`
	// Blocked is nil when the charges are not stopped by the pin.
	Blocked *SubscriptionRoutingBlock `json:"blocked"`
}

// SubscriptionRoutingOf reads routing of a subscription (the data of
// Subscriptions.Get, Create, UpdateRouting …, or one list row). It returns nil
// when the subscription has no pin.
func SubscriptionRoutingOf(subscription json.RawMessage) (*SubscriptionRouting, error) {
	if len(subscription) == 0 {
		return nil, nil
	}
	var data struct {
		Routing *SubscriptionRouting `json:"routing"`
	}
	if err := json.Unmarshal(subscription, &data); err != nil {
		return nil, err
	}
	return data.Routing, nil
}

// SubscriptionRoutingPinBlocked is the data of a verified
// subscription.routing_pin_blocked webhook
// (SubscriptionRoutingPinBlockedFields). Raw keeps the whole data.
type SubscriptionRoutingPinBlocked struct {
	SubscriptionID string `json:"subscriptionId"`
	InvoiceID      string `json:"invoiceId"`
	// Routing is the pin; nil when the event carries none.
	Routing *SubscriptionRoutingPin `json:"routing"`
	// Code is the payment.routing.* error code.
	Code string `json:"code"`
	// Reason is a RoutingPinReason* value, or empty.
	Reason string `json:"reason"`
	// BlockedAt is ISO-8601, or empty.
	BlockedAt string          `json:"blockedAt"`
	Raw       json.RawMessage `json:"-"`
}

// ParseSubscriptionRoutingPinBlocked reads a verified
// subscription.routing_pin_blocked event. Another event type is
// ErrConfiguration.
func ParseSubscriptionRoutingPinBlocked(event *WebhookEvent) (*SubscriptionRoutingPinBlocked, error) {
	if event == nil || event.Type() != SubscriptionEventRoutingPinBlocked {
		got := ""
		if event != nil {
			got = event.Type()
		}
		return nil, invalid("expected a " + SubscriptionEventRoutingPinBlocked + " event, got " + strconv.Quote(got))
	}
	data := event.Data()
	var blocked SubscriptionRoutingPinBlocked
	if len(data) > 0 {
		if err := json.Unmarshal(data, &blocked); err != nil {
			return nil, err
		}
	}
	blocked.Raw = data
	return &blocked, nil
}
