package lunixi

import "context"

// ListCardRewards lists reward programmes without creating a payment.
func (p *PaymentClient) ListCardRewards(ctx context.Context, body map[string]any) (*Response, error) {
	amount, ok := body["amount"].(string)
	if !ok || !validMinor(amount, true, false) {
		return nil, invalid("amount must be a positive minor-unit string")
	}
	return p.client.Do(ctx, Request{Method: "POST", Path: "/api/v1/payments/direct/rewards/options", Body: body})
}

// QueryCardRewards queries an expiring selection bound to the new card and order.
func (p *PaymentClient) QueryCardRewards(ctx context.Context, body map[string]any) (*Response, error) {
	amount, ok := body["amount"].(string)
	if !ok || !validMinor(amount, true, false) {
		return nil, invalid("amount must be a positive minor-unit string")
	}
	return p.client.Do(ctx, Request{Method: "POST", Path: "/api/v1/payments/direct/rewards/query", Body: body})
}
