package lunixi

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	csProgram     = "10000000-0000-4000-8000-000000000001"
	csChallenge   = "b0000000-0000-4000-8000-00000000000b"
	csOperation   = "50000000-0000-4000-8000-000000000005"
	csAccount     = "40000000-0000-4000-8000-000000000004"
	csQR          = "70000000-0000-4000-8000-000000000007"
	csLoyalty     = "c0000000-0000-4000-8000-00000000000c"
	csChange      = "e0000000-0000-4000-8000-00000000000e"
	csCustomerKey = csProgram + ":cust-1"
	csRefreshPath = "/api/v1/wallet/customer-sessions/refresh"
)

func csTarget() map[string]any {
	return map[string]any{"programId": csProgram, "externalCustomerId": "cust-1", "clientInstanceId": "wp-7f3c9a1e2b4d"}
}

func csWith(base map[string]any, extra map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func csStart() map[string]any {
	return csWith(csTarget(), map[string]any{"clientLabel": "Mağaza: example.com", "locale": "tr"})
}

// csCall is one request seen by the test gateway; SignatureOK is the
// verdict of a SignatureGuard-style check (canonical string with the path
// and query as sent, X-Date, X-Nonce and Digest when a body is present).
type csCall struct {
	Method, URI, Path, Auth, Key, EndUserIP string
	Body                                    []byte
	SignatureOK                             bool
}

func csNow() int64 { return time.Now().Unix() }

func csIssued(n int, expiresIn int64) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"tokenType":"Bearer","accessToken":"at_cust_access_%d","refreshToken":"at_custr_refresh_%d","sessionId":"cs_session_1","expiresIn":%d,"refreshExpiresAt":%d}`, n, n, expiresIn, csNow()+30*86400))
}

func csRecord(n int, expiresAt int64) WalletCustomerTokenRecord {
	return WalletCustomerTokenRecord{AccessToken: fmt.Sprintf("at_cust_access_%d", n), RefreshToken: fmt.Sprintf("at_custr_refresh_%d", n), SessionID: "cs_session_1", ExpiresAt: expiresAt, RefreshExpiresAt: csNow() + 30*86400}
}

func csEnvelope(data string) string { return `{"status":"success","data":` + data + `}` }

// newSessionClient is a client on a test gateway that answers the token
// call itself and hands every other request to reply.
func newSessionClient(t *testing.T, retries int, reply func(w http.ResponseWriter, call csCall, n int)) (*Client, func() []csCall, *atomic.Int32) {
	t.Helper()
	seed, _ := base64.StdEncoding.DecodeString(fixture(t).PrivateSeed)
	public := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	var mu sync.Mutex
	var calls []csCall
	var tokenCalls atomic.Int32
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/auth/token" {
			tokenCalls.Add(1)
			fmt.Fprint(w, `{"access_token":"at_live_merchant","expires_in":1800}`)
			return
		}
		canonical := strings.ToUpper(r.Method) + "\n" + r.URL.RequestURI() + "\nX-Date:" + r.Header.Get("X-Date") + "\nX-Nonce:" + r.Header.Get("X-Nonce")
		ok := r.Header.Get("X-Key-Id") == "mk_test_sk_example"
		if len(raw) > 0 {
			sum := sha256.Sum256(raw)
			digest := "SHA-256=" + base64.StdEncoding.EncodeToString(sum[:])
			ok = ok && r.Header.Get("Digest") == digest
			canonical += "\nDigest:" + digest
		}
		signature, err := base64.StdEncoding.DecodeString(r.Header.Get("X-Signature"))
		ok = ok && err == nil && ed25519.Verify(public, []byte(canonical), signature)
		call := csCall{Method: r.Method, URI: r.URL.RequestURI(), Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Key: r.Header.Get("Idempotency-Key"), EndUserIP: r.Header.Get("X-Lunixi-End-User-Ip"), Body: raw, SignatureOK: ok}
		mu.Lock()
		calls = append(calls, call)
		n := len(calls)
		mu.Unlock()
		if reply != nil {
			reply(w, call, n)
			return
		}
		fmt.Fprint(w, csEnvelope(`{}`))
	}, func(c *Config) { c.MaxRetries = retries })
	return client, func() []csCall {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}, &tokenCalls
}

func csPortal(t *testing.T, client *Client, store WalletCustomerTokenStore) *WalletPortalClient {
	t.Helper()
	portal, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey, TokenStore: store})
	if err != nil {
		t.Fatal(err)
	}
	return portal
}

func csBearer(call csCall) string { return strings.TrimPrefix(call.Auth, "Bearer ") }

// ── Route tables ─────────────────────────────────────────────────────────

func TestWalletCustomerSessionRoutesMatchTheContract(t *testing.T) {
	routes := WalletRoutes()
	if len(routes) != 162 {
		t.Fatalf("wallet routes %d, want 162", len(routes))
	}
	start := routes["startCustomerSession"]
	if start.Method != "POST" || start.Path != "/api/v1/wallet/customer-sessions" || start.KeyRule() != "required" ||
		!slices.Equal(start.Required, []string{"programId", "externalCustomerId", "clientInstanceId", "clientLabel", "locale"}) || !slices.Equal(start.Optional, []string{"password"}) {
		t.Fatalf("start %+v", start)
	}
	resend := routes["resendCustomerSession"]
	if resend.Path != "/api/v1/wallet/customer-sessions/resend" || resend.KeyRule() != "optional" ||
		!slices.Equal(resend.Required, []string{"programId", "externalCustomerId", "clientInstanceId", "challengeId"}) || !slices.Equal(resend.Optional, []string{"locale"}) {
		t.Fatalf("resend %+v", resend)
	}
	complete := routes["completeCustomerSession"]
	if complete.Path != "/api/v1/wallet/customer-sessions/complete" || complete.KeyRule() != "optional" ||
		!slices.Equal(complete.Required, []string{"programId", "externalCustomerId", "clientInstanceId", "challengeId", "code"}) || !slices.Equal(complete.Optional, []string{"newPassword", "locale"}) {
		t.Fatalf("complete %+v", complete)
	}
	refresh := routes["refreshCustomerSession"]
	if refresh.Path != "/api/v1/wallet/customer-sessions/refresh" || refresh.KeyRule() != "none" || !slices.Equal(refresh.Required, []string{"refreshToken"}) {
		t.Fatalf("refresh %+v", refresh)
	}
	revoke := routes["revokeCustomerSession"]
	if revoke.Method != "DELETE" || revoke.Path != "/api/v1/wallet/customer-sessions" || revoke.KeyRule() != "none" || len(revoke.Required)+len(revoke.Optional) != 0 ||
		!slices.Equal(revoke.Query, []string{"programId", "externalCustomerId", "clientInstanceId", "reason"}) ||
		!slices.Equal(revoke.RequiredQuery, []string{"programId", "externalCustomerId", "clientInstanceId"}) {
		t.Fatalf("revoke %+v", revoke)
	}
	if !slices.Contains(routes["createEndUser"].Optional, "customerContact") {
		t.Fatal("createEndUser must take customerContact")
	}
	if !slices.Equal(WalletCustomerSessionRevokeReasons(), []string{"USER_DELETED", "WALLET_DETACHED", "CREDENTIALS_CHANGED"}) {
		t.Fatal("revoke reasons")
	}
	// K6: no channel parameter anywhere in the customer session surface.
	for _, name := range []string{"startCustomerSession", "resendCustomerSession", "completeCustomerSession"} {
		for _, forbidden := range []string{"otpChannel", "channel", "endUserId", "customerIdentityId", "tenantId", "storeDisplayName"} {
			if slices.Contains(routes[name].Fields(), forbidden) {
				t.Fatalf("%s must not take %s", name, forbidden)
			}
		}
	}
}

func TestWalletPortalRoutesNeverTakeAnEndUserOrAChannel(t *testing.T) {
	routes := WalletPortalRoutes()
	if len(routes) != 33 {
		t.Fatalf("portal routes %d, want 33", len(routes))
	}
	for name, route := range routes {
		if !strings.HasPrefix(route.Path, "/api/portal/v1/wallet/") {
			t.Fatalf("%s path %s", name, route.Path)
		}
		fields := append(route.Fields(), route.Query...)
		for _, forbidden := range []string{"endUserId", "otpChannel", "otpDestination", "customerIdentityId"} {
			if slices.Contains(fields, forbidden) {
				t.Fatalf("%s must not take %s", name, forbidden)
			}
		}
	}
	if routes["startOperationStepUp"].Path != "/api/portal/v1/wallet/me/operations/:operationId/step-up" ||
		routes["verifyOperationStepUp"].Path != "/api/portal/v1/wallet/me/operations/:operationId/step-up/verify" ||
		routes["completeQrPay"].Path != "/api/portal/v1/wallet/me/qr/pay/:qrId/complete" || routes["revokePaymentCode"].Method != "DELETE" {
		t.Fatal("portal paths")
	}
	if routes["startPhoneVerification"].KeyRule() != "optional" || routes["completePhoneVerification"].KeyRule() != "none" || routes["redeemLoyaltyPoints"].KeyRule() != "none" {
		t.Fatal("portal key rules")
	}
	base := "/api/portal/v1/wallet/auth/email-change"
	if start := routes["startEmailChange"]; start.Method != "POST" || start.Path != base || start.KeyRule() != "required" || !slices.Equal(start.Required, []string{"newEmail", "password"}) {
		t.Fatalf("startEmailChange %+v", start)
	}
	if routes["getEmailChange"].Path != base+"/:changeId" || routes["resendEmailChange"].Path != base+"/:changeId/resend" ||
		routes["verifyCurrentEmailChange"].Path != base+"/:changeId/current" || routes["completeEmailChange"].Path != base+"/:changeId/complete" {
		t.Fatal("e-mail change paths")
	}
	for _, name := range []string{"getEmailChange", "resendEmailChange", "verifyCurrentEmailChange", "completeEmailChange"} {
		if routes[name].KeyRule() != "none" {
			t.Fatalf("%s key rule %s", name, routes[name].KeyRule())
		}
	}
}

func TestWalletCustomerSessionErrorCodesAreTheGatewayCodes(t *testing.T) {
	codes := WalletCustomerSessionErrorCodes()
	for _, removed := range []string{"AUTH_PASSWORD_POLICY_VIOLATION", "AUTH_PASSWORD_SETUP_REQUIRED", "AUTH_PASSWORD_REQUIRED", "AUTH_PASSWORD_NOT_ALLOWED", "WALLET_INSUFFICIENT_SCOPE"} {
		if slices.Contains(codes, removed) || slices.Contains(WalletCustomerPasswordPolicyCodes(), removed) {
			t.Fatalf("%s is never produced", removed)
		}
	}
	if WalletCustomerSessionCodePermissionForbidden != "auth.permission.forbidden" {
		t.Fatal("permission code")
	}
	for _, code := range []string{"AUTH_CREDENTIAL_BINDING_MISMATCH", "AUTH_INTERNAL_ERROR", "AUTH_UPSTREAM_ERROR", "WALLET_CUSTOMER_REVOKE_INCOMPLETE", "WALLET_STORE_NAME_UNAVAILABLE", "AUTH_MERCHANT_SESSION_RATE_LIMITED", "AUTH_CUSTOMER_PASSWORD_REQUIRED", "AUTH_MERCHANT_SESSION_PASSWORD_NOT_EXPECTED"} {
		if !slices.Contains(codes, code) {
			t.Fatalf("%s missing", code)
		}
	}
	for _, code := range WalletCustomerPasswordPolicyCodes() {
		if !strings.HasPrefix(code, "AUTH_CUSTOMER_PASSWORD_") {
			t.Fatal(code)
		}
	}
}

// ── Local validation ─────────────────────────────────────────────────────

func TestWalletCustomerSessionFieldsAreCheckedBeforeSending(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	s := client.Wallet.CustomerSessions
	ctx := context.Background()
	start := func(extra map[string]any) error {
		_, err := s.Start(ctx, csWith(csStart(), extra), "start-1")
		return err
	}
	complete := func(extra map[string]any) error {
		_, err := s.Complete(ctx, csWith(csTarget(), csWith(map[string]any{"challengeId": csChallenge, "code": "123456"}, extra)), "")
		return err
	}
	cases := []struct {
		run     func() error
		message string
	}{
		{func() error { _, err := s.Start(ctx, csStart(), ""); return err }, "Idempotency-Key is required"},
		{func() error { return start(map[string]any{"clientLabel": "<script>"}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientLabel": "a"}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientLabel": "-shop"}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientLabel": "Shop\nexample"}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientLabel": `Shop "x"`}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientLabel": strings.Repeat("S", 65)}) }, "clientLabel has an invalid format"},
		{func() error { return start(map[string]any{"clientInstanceId": "short"}) }, "clientInstanceId has an invalid format"},
		{func() error { return start(map[string]any{"clientInstanceId": ".wp-7f3c9a1e"}) }, "clientInstanceId has an invalid format"},
		{func() error { return start(map[string]any{"clientInstanceId": "wp 7f3c9a1e2b"}) }, "clientInstanceId has an invalid format"},
		{func() error { return start(map[string]any{"clientInstanceId": strings.Repeat("w", 129)}) }, "clientInstanceId has an invalid format"},
		{func() error { return start(map[string]any{"locale": "Turkish"}) }, "locale has an invalid format"},
		{func() error { return start(map[string]any{"programId": "not-a-uuid"}) }, "programId has an invalid format"},
		{func() error { return start(map[string]any{"externalCustomerId": strings.Repeat("x", 129)}) }, "externalCustomerId must be at most 128"},
		{func() error { return start(map[string]any{"password": strings.Repeat("p", 257)}) }, "password must be at most 256"},
		{func() error { return start(map[string]any{"otpChannel": "SMS"}) }, "does not accept otpChannel"},
		{func() error { return start(map[string]any{"endUserId": csOperation}) }, "does not accept endUserId"},
		{func() error { return start(map[string]any{"storeDisplayName": "Shop"}) }, "does not accept storeDisplayName"},
		{func() error {
			_, err := s.Start(ctx, csStart(), "start-1", WalletCustomerSessionOptions{EndUserIP: "not-an-ip"})
			return err
		}, "endUserIp"},
		{func() error {
			_, err := s.Resend(ctx, csWith(csTarget(), map[string]any{"challengeId": "abc"}), "")
			return err
		}, "challengeId has an invalid format"},
		{func() error { return complete(map[string]any{"code": "12a456"}) }, "code has an invalid format"},
		{func() error { return complete(map[string]any{"code": "123"}) }, "code has an invalid format"},
		{func() error { return complete(map[string]any{"code": "12345678901"}) }, "code has an invalid format"},
		{func() error { return complete(map[string]any{"code": 123456}) }, "code must be a string"},
		{func() error { return complete(map[string]any{"newPassword": "short"}) }, "newPassword must be at least 8"},
		{func() error { return complete(map[string]any{"code": nil}) }, "requires code"},
		{func() error { _, err := s.Refresh(ctx, "at_cust_access_not_refresh"); return err }, "refreshToken has an invalid format"},
		{func() error {
			_, err := s.Revoke(ctx, map[string]any{"programId": csProgram, "externalCustomerId": "cust-1"})
			return err
		}, "requires clientInstanceId"},
		{func() error {
			_, err := s.Revoke(ctx, csWith(csTarget(), map[string]any{"reason": "LOGOUT"}))
			return err
		}, "reason must be one of USER_DELETED, WALLET_DETACHED, CREDENTIALS_CHANGED"},
		{func() error {
			_, err := s.Refresh(ctx, "at_custr_refresh_1", WalletCustomerSessionOptions{EndUserIP: "fe80::1%eth0"})
			return err
		}, "endUserIp"},
	}
	for _, c := range cases {
		err := c.run()
		if !errors.Is(err, ErrConfiguration) || !strings.Contains(err.Error(), c.message) {
			t.Fatalf("want %q, got %v", c.message, err)
		}
		if strings.Contains(err.Error(), "pppp") {
			t.Fatal("an error must not carry the value")
		}
	}
	if sent := calls(); len(sent) != 0 {
		t.Fatalf("%d request(s) sent", len(sent))
	}
}

func TestWalletCustomerSessionKeysTrimmingIPAndSignedRevoke(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	s := client.Wallet.CustomerSessions
	ctx := context.Background()
	if _, err := s.Resend(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge}), "resend-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resend(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge}), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge, "code": "123456"}), "complete-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, "at_custr_refresh_1", WalletCustomerSessionOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(ctx, csWith(csStart(), map[string]any{"externalCustomerId": "  cust-1 ", "clientLabel": " Mağaza: example.com "}), "start-1", WalletCustomerSessionOptions{EndUserIP: "2001:db8::1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Revoke(ctx, csWith(csTarget(), map[string]any{"reason": WalletCustomerSessionRevokeReasonCredentialsChanged})); err != nil {
		t.Fatal(err)
	}
	sent := calls()
	if sent[0].Key != "resend-1" || sent[1].Key != "" || sent[2].Key != "complete-1" || sent[3].Key != "" {
		t.Fatalf("keys %+v", sent)
	}
	var body map[string]any
	_ = json.Unmarshal(sent[4].Body, &body)
	if body["externalCustomerId"] != "cust-1" || body["clientLabel"] != "Mağaza: example.com" || sent[4].EndUserIP != "2001:db8::1" || sent[4].Key != "start-1" {
		t.Fatalf("start %+v %s", sent[4], sent[4].Body)
	}
	revoke := sent[5]
	if revoke.Method != "DELETE" || len(revoke.Body) != 0 || revoke.Path != "/api/v1/wallet/customer-sessions" {
		t.Fatalf("revoke %+v", revoke)
	}
	query, _ := url.ParseQuery(strings.SplitN(revoke.URI, "?", 2)[1])
	if query.Get("programId") != csProgram || query.Get("externalCustomerId") != "cust-1" || query.Get("clientInstanceId") != "wp-7f3c9a1e2b4d" || query.Get("reason") != "CREDENTIALS_CHANGED" {
		t.Fatalf("revoke query %s", revoke.URI)
	}
	for _, call := range sent {
		if !call.SignatureOK || call.Auth != "Bearer at_live_merchant" {
			t.Fatalf("%s %s not signed with the merchant token", call.Method, call.URI)
		}
	}
}

func TestWalletCustomerContactOnCreateEndUser(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	ctx := context.Background()
	base := func(extra map[string]any) map[string]any {
		return csWith(map[string]any{"programId": csProgram, "accountType": "PERSONAL", "phone": "+905301234567", "externalCustomerId": "cust-1"}, extra)
	}
	cases := map[string]map[string]any{
		"customerContact does not accept phone":            base(map[string]any{"customerContact": map[string]any{"email": "ayse@example.com", "phone": "+90"}}),
		"customerContact.email":                            base(map[string]any{"customerContact": map[string]any{"email": "not-an-email"}}),
		"customerContact.email must be":                    base(map[string]any{"customerContact": map[string]any{"email": strings.Repeat("a", 150) + "@example.com"}}),
		"customerContact must be an object":                base(map[string]any{"customerContact": "ayse@example.com"}),
		"requires externalCustomerId with customerContact": base(map[string]any{"externalCustomerId": nil, "customerContact": map[string]any{"email": "ayse@example.com"}}),
		"only with accountType PERSONAL":                   base(map[string]any{"accountType": "BUSINESS", "customerContact": map[string]any{"email": "ayse@example.com"}}),
	}
	for message, request := range cases {
		_, err := client.Wallet.EndUsers.Create(ctx, request, "eu-1")
		if !errors.Is(err, ErrConfiguration) || !strings.Contains(err.Error(), message) {
			t.Fatalf("want %q, got %v", message, err)
		}
	}
	if len(calls()) != 0 {
		t.Fatal("nothing may be sent")
	}
	if _, err := client.Wallet.EndUsers.Create(ctx, base(map[string]any{"customerContact": map[string]any{"email": "  ayse@example.com "}}), "eu-1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls()[0].Body), `"customerContact":{"email":"ayse@example.com"}`) {
		t.Fatalf("body %s", calls()[0].Body)
	}
}

// ── Typed errors and single sends ────────────────────────────────────────

func TestWalletCustomerSessionCallsAreAllSentOnce(t *testing.T) {
	ctx := context.Background()
	s := func(c *Client) *WalletCustomerSessions { return c.Wallet.CustomerSessions }
	calls := map[string]func(*Client) error{
		"start": func(c *Client) error { _, err := s(c).Start(ctx, csStart(), "start-1"); return err },
		"resend": func(c *Client) error {
			_, err := s(c).Resend(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge}), "resend-1")
			return err
		},
		"complete": func(c *Client) error {
			_, err := s(c).Complete(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge, "code": "123456"}), "complete-1")
			return err
		},
		"refresh": func(c *Client) error { _, err := s(c).Refresh(ctx, "at_custr_refresh_1"); return err },
		"revoke":  func(c *Client) error { _, err := s(c).Revoke(ctx, csTarget()); return err },
	}
	for name, call := range calls {
		client, sent, _ := newSessionClient(t, 3, func(w http.ResponseWriter, _ csCall, _ int) {
			productJSON(w, 503, `{"code":"AUTH_SERVICE_UNAVAILABLE"}`)
		})
		if err := call(client); err == nil || len(sent()) != 1 {
			t.Fatalf("%s: a 5xx is never retried: %v (%d sends)", name, err, len(sent()))
		}
	}
}

func TestWalletCustomerSessionCompleteAndRefreshAreSentOnce(t *testing.T) {
	ctx := context.Background()
	client, calls, _ := newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 503, `{"code":"WALLET_CUSTOMER_SESSION_NOT_ISSUED","message":"start again"}`)
	})
	_, err := client.Wallet.CustomerSessions.Complete(ctx, csWith(csTarget(), map[string]any{"challengeId": csChallenge, "code": "123456"}), "complete-1")
	var notIssued *WalletCustomerSessionNotIssuedError
	if !errors.As(err, &notIssued) || notIssued.StatusCode != 503 || notIssued.Code != WalletCustomerSessionCodeSessionNotIssued {
		t.Fatalf("error %v", err)
	}
	if len(calls()) != 1 {
		t.Fatalf("a consumed code is never sent again: %d sends", len(calls()))
	}

	client, calls, _ = newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 401, `{"code":"AUTH_REFRESH_REUSED"}`)
	})
	_, err = client.Wallet.CustomerSessions.Refresh(ctx, "at_custr_refresh_1")
	var session *WalletCustomerSessionError
	if !errors.Is(err, ErrWalletCustomerRefreshReused) || !errors.As(err, &session) || !session.SessionEnded || len(calls()) != 1 {
		t.Fatalf("refresh reuse %v (%d sends)", err, len(calls()))
	}

	client, _, _ = newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 401, `{"code":"AUTH_SESSION_BINDING_MISMATCH"}`)
	})
	_, err = client.Wallet.CustomerSessions.Refresh(ctx, "at_custr_refresh_1")
	if !errors.Is(err, ErrWalletCustomerSessionBinding) || !errors.As(err, &session) || session.SessionEnded {
		t.Fatalf("binding %v", err)
	}

	client, calls, _ = newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 503, `{"code":"AUTH_SERVICE_UNAVAILABLE"}`)
	})
	if _, err = client.Wallet.CustomerSessions.Refresh(ctx, "at_custr_refresh_1"); err == nil || len(calls()) != 1 {
		t.Fatalf("a refresh is never retried after a 5xx: %v (%d sends)", err, len(calls()))
	}
}

func TestWalletCustomerSessionDoesNotResendAfter401OrUpstreamError(t *testing.T) {
	ctx := context.Background()
	client, calls, _ := newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 401, `{"code":"AUTH_INVALID_CREDENTIALS"}`)
	})
	_, err := client.Wallet.CustomerSessions.Start(ctx, csWith(csStart(), map[string]any{"password": "wrong-pass"}), "start-1")
	var api *APIError
	if !errors.As(err, &api) || api.Code != WalletCustomerSessionCodeInvalidCredentials || len(calls()) != 1 {
		t.Fatalf("no password replay: %v (%d sends)", err, len(calls()))
	}

	client, calls, _ = newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 502, `{"code":"AUTH_UPSTREAM_ERROR"}`)
	})
	_, err = client.Wallet.CustomerSessions.Start(ctx, csStart(), "start-1")
	var upstream *WalletCustomerUpstreamError
	if !errors.As(err, &upstream) || upstream.StatusCode != 502 || len(calls()) != 1 {
		t.Fatalf("upstream error is typed and not retried: %v (%d sends)", err, len(calls()))
	}

	client, calls, _ = newSessionClient(t, 2, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 503, `{"code":"WALLET_CUSTOMER_REVOKE_INCOMPLETE"}`)
	})
	_, err = client.Wallet.CustomerSessions.Revoke(ctx, csWith(csTarget(), map[string]any{"reason": "USER_DELETED"}))
	var incomplete *WalletCustomerRevokeIncompleteError
	if !errors.As(err, &incomplete) || incomplete.StatusCode != 503 || len(calls()) != 1 {
		t.Fatalf("revoke incomplete %v (%d sends)", err, len(calls()))
	}
}

// ── Portal: Bearer + signature ───────────────────────────────────────────

func csPortalInvocations() map[string]func(*WalletPortalClient) error {
	ctx := context.Background()
	hash, nonce := strings.Repeat("a", 64), strings.Repeat("b", 32)
	do := func(_ json.RawMessage, err error) error { return err }
	return map[string]func(*WalletPortalClient) error{
		"getMe":       func(p *WalletPortalClient) error { return do(p.GetMe(ctx)) },
		"getBalances": func(p *WalletPortalClient) error { return do(p.GetBalances(ctx)) },
		"listWallets": func(p *WalletPortalClient) error { return do(p.ListWallets(ctx)) },
		"getLimits":   func(p *WalletPortalClient) error { return do(p.GetLimits(ctx, "W2W", "TRY")) },
		"getKycLevel": func(p *WalletPortalClient) error { return do(p.GetKycLevel(ctx)) },
		"listOperations": func(p *WalletPortalClient) error {
			_, err := p.ListOperations(ctx, map[string]any{"statuses": []string{"COMPLETED", "FAILED"}, "limit": 20})
			return err
		},
		"getOperation":        func(p *WalletPortalClient) error { return do(p.GetOperation(ctx, csOperation)) },
		"getOperationReceipt": func(p *WalletPortalClient) error { return do(p.GetOperationReceipt(ctx, csOperation)) },
		"startCardTopup": func(p *WalletPortalClient) error {
			return do(p.StartCardTopup(ctx, map[string]any{"creditWalletAccountId": csAccount, "amount": "25000", "currency": "TRY", "returnUrl": "https://shop.example/return"}, "topup-1"))
		},
		"getTopup": func(p *WalletPortalClient) error { return do(p.GetTopup(ctx, csOperation)) },
		"quoteW2W": func(p *WalletPortalClient) error {
			return do(p.QuoteW2W(ctx, map[string]any{"sourceWalletAccountId": csAccount, "destinationWalletNo": "5810763412", "amount": "12550", "currency": "TRY"}))
		},
		"initiateW2W": func(p *WalletPortalClient) error {
			return do(p.InitiateW2W(ctx, map[string]any{"sourceWalletAccountId": csAccount, "destinationWalletNo": "5810763412", "amount": "12550", "currency": "TRY", "locale": "tr"}, "w2w-init-1"))
		},
		"completeW2W": func(p *WalletPortalClient) error {
			return do(p.CompleteW2W(ctx, csOperation, map[string]any{"integrityHash": hash, "nonce": nonce, "trustedActionToken": "tat_1"}, "w2w-complete-1"))
		},
		"startOperationStepUp": func(p *WalletPortalClient) error {
			return do(p.StartOperationStepUp(ctx, csOperation, map[string]any{"password": "wallet-pass-2026", "locale": "tr"}, "stepup_req_0001"))
		},
		"verifyOperationStepUp": func(p *WalletPortalClient) error {
			return do(p.VerifyOperationStepUp(ctx, csOperation, map[string]any{"challengeId": csChallenge, "code": "123456"}, ""))
		},
		"payQr": func(p *WalletPortalClient) error {
			return do(p.PayQR(ctx, map[string]any{"payload": "LNX1|P2P_STATIC|TRY|sig", "sourceWalletAccountId": csAccount, "amount": "7500"}, "qr-pay-1"))
		},
		"priceQrPay": func(p *WalletPortalClient) error {
			return do(p.PriceQRPay(ctx, map[string]any{"payload": "LNX1|MERCHANT_DYNAMIC|TRY|sig", "sourceWalletAccountId": csAccount}))
		},
		"completeQrPay": func(p *WalletPortalClient) error {
			return do(p.CompleteQRPay(ctx, csQR, map[string]any{"operationId": csOperation, "integrityHash": hash, "nonce": nonce, "otpCode": "123456"}, "qr-complete-1"))
		},
		"mintPaymentCode":     func(p *WalletPortalClient) error { return do(p.MintPaymentCode(ctx, "TRY")) },
		"revokePaymentCode":   func(p *WalletPortalClient) error { return do(p.RevokePaymentCode(ctx)) },
		"listLoyaltyPrograms": func(p *WalletPortalClient) error { return do(p.ListLoyaltyPrograms(ctx)) },
		"getLoyaltyBalance":   func(p *WalletPortalClient) error { return do(p.GetLoyaltyBalance(ctx, csLoyalty, 0)) },
		"getLoyaltyHistory":   func(p *WalletPortalClient) error { return do(p.GetLoyaltyHistory(ctx, csLoyalty, 50)) },
		"redeemLoyaltyPoints": func(p *WalletPortalClient) error {
			return do(p.RedeemLoyaltyPoints(ctx, csLoyalty, csAccount, "500", "redeem-key-0001"))
		},
		"getCashback": func(p *WalletPortalClient) error { return do(p.GetCashback(ctx, 10)) },
		"getTier":     func(p *WalletPortalClient) error { return do(p.GetTier(ctx)) },
		"startPhoneVerification": func(p *WalletPortalClient) error {
			return do(p.StartPhoneVerification(ctx, map[string]any{"locale": "tr"}, ""))
		},
		"completePhoneVerification": func(p *WalletPortalClient) error {
			return do(p.CompletePhoneVerification(ctx, map[string]any{"challengeId": csChallenge, "code": "483920"}, ""))
		},
		"startEmailChange": func(p *WalletPortalClient) error {
			return do(p.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "wallet-pass-2026", "locale": "tr"}, "email-change-key-0001"))
		},
		"getEmailChange": func(p *WalletPortalClient) error { return do(p.GetEmailChange(ctx, csChange)) },
		"resendEmailChange": func(p *WalletPortalClient) error {
			return do(p.ResendEmailChange(ctx, csChange, map[string]any{"locale": "tr"}))
		},
		"verifyCurrentEmailChange": func(p *WalletPortalClient) error {
			return do(p.VerifyCurrentEmailChange(ctx, csChange, map[string]any{"code": "123456"}))
		},
		"completeEmailChange": func(p *WalletPortalClient) error {
			return do(p.CompleteEmailChange(ctx, csChange, map[string]any{"code": "654321", "locale": "tr"}))
		},
	}
}

func TestWalletPortalDynamicQRIsPricedWithoutAKeyAndPaidWithTheQuote(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	portal := csPortal(t, client, NewInMemoryWalletCustomerTokenStore())
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.PriceQRPay(ctx, map[string]any{"payload": "LNX1|MERCHANT_DYNAMIC|TRY|sig", "sourceWalletAccountId": csAccount}); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.PayQR(ctx, map[string]any{"payload": "LNX1|MERCHANT_DYNAMIC|TRY|sig", "sourceWalletAccountId": csAccount, "priceQuoteId": "q-1"}, "qr-pay-2"); err != nil {
		t.Fatal(err)
	}
	for name, refused := range map[string]func() error{
		"bad account": func() error {
			_, err := portal.PriceQRPay(ctx, map[string]any{"payload": "LNX1|MERCHANT_DYNAMIC|TRY|sig", "sourceWalletAccountId": "not-a-uuid"})
			return err
		},
		"long quote": func() error {
			_, err := portal.PayQR(ctx, map[string]any{"payload": "LNX1|MERCHANT_DYNAMIC|TRY|sig", "sourceWalletAccountId": csAccount, "priceQuoteId": strings.Repeat("q", 129)}, "qr-pay-3")
			return err
		},
	} {
		if err := refused(); !errors.Is(err, ErrConfiguration) {
			t.Fatalf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
	sent := calls()
	if len(sent) != 2 {
		t.Fatalf("calls %+v", sent)
	}
	if sent[0].Method != "POST" || sent[0].URI != "/api/portal/v1/wallet/me/qr/pay/price" || sent[0].Key != "" ||
		!strings.HasSuffix(string(sent[0].Body), `"sourceWalletAccountId":"`+csAccount+`"}`) {
		t.Fatalf("price %+v", sent[0])
	}
	if sent[1].URI != "/api/portal/v1/wallet/me/qr/pay" || !strings.HasSuffix(string(sent[1].Body), `,"priceQuoteId":"q-1"}`) {
		t.Fatalf("pay %+v", sent[1])
	}
}

func TestWalletPortalCallsCarryTheCustomerBearerAndTheSignature(t *testing.T) {
	client, calls, tokenCalls := newSessionClient(t, 0, nil)
	store := NewInMemoryWalletCustomerTokenStore()
	portal := csPortal(t, client, store)
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	invocations := csPortalInvocations()
	routes := WalletPortalRoutes()
	if len(invocations) != len(routes) {
		t.Fatalf("%d invocations for %d routes", len(invocations), len(routes))
	}
	for name, invoke := range invocations {
		before := len(calls())
		if err := invoke(portal); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sent := calls()
		if len(sent) != before+1 {
			t.Fatalf("%s: %d sends", name, len(sent)-before)
		}
		call := sent[before]
		route := routes[name]
		pattern := regexp.MustCompile("^" + regexp.MustCompile(`:[A-Za-z]+`).ReplaceAllString(route.Path, `[^/]+`) + "$")
		if call.Method != route.Method || !pattern.MatchString(call.Path) {
			t.Fatalf("%s: %s %s", name, call.Method, call.Path)
		}
		if (call.Key != "") != route.IdempotencyKey {
			t.Fatalf("%s: Idempotency-Key %q", name, call.Key)
		}
		if !call.SignatureOK || call.Auth != "Bearer at_cust_access_1" {
			t.Fatalf("%s: signature %v, auth %q", name, call.SignatureOK, call.Auth)
		}
		if len(call.Body) > 0 {
			var body map[string]any
			_ = json.Unmarshal(call.Body, &body)
			for key := range body {
				if !slices.Contains(route.Fields(), key) {
					t.Fatalf("%s: %s", name, key)
				}
			}
		}
	}
	if tokenCalls.Load() != 0 {
		t.Fatal("no merchant access token is minted for portal calls")
	}
	for _, call := range calls() {
		switch {
		case strings.HasPrefix(call.URI, "/api/portal/v1/wallet/me/operations?"):
			query, _ := url.ParseQuery(strings.SplitN(call.URI, "?", 2)[1])
			if query.Get("statuses") != "COMPLETED,FAILED" {
				t.Fatalf("statuses %s", call.URI)
			}
		case call.Path == "/api/portal/v1/wallet/me/loyalty/redeem":
			if call.Key != "" || !strings.Contains(string(call.Body), `"idempotencyKey":"redeem-key-0001"`) {
				t.Fatal("the redeem key travels in the body")
			}
		case call.Path == "/api/portal/v1/wallet/me/phone-verification/start":
			if string(call.Body) != `{"locale":"tr"}` {
				t.Fatalf("phone verification body %s", call.Body)
			}
		}
	}
}

func TestWalletPortalPhoneVerificationKeyAndEmptySignedBody(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	portal := csPortal(t, client, NewInMemoryWalletCustomerTokenStore())
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.StartPhoneVerification(ctx, map[string]any{}, "phone-verify-key-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.StartPhoneVerification(ctx, nil, ""); err != nil {
		t.Fatal(err)
	}
	sent := calls()
	if sent[0].Key != "phone-verify-key-0001" || sent[1].Key != "" || string(sent[1].Body) != "{}" || !sent[1].SignatureOK {
		t.Fatalf("phone verification %+v", sent)
	}
}

func TestWalletPortalChecksBeforeSending(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	portal := csPortal(t, client, NewInMemoryWalletCustomerTokenStore())
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	do := func(_ json.RawMessage, err error) error { return err }
	transfer := func(extra map[string]any) map[string]any {
		return csWith(map[string]any{"sourceWalletAccountId": csAccount, "amount": "100", "currency": "TRY"}, extra)
	}
	cases := []struct {
		err     error
		message string
	}{
		{do(portal.StartOperationStepUp(ctx, csOperation, map[string]any{"password": "p"}, "short")), "invalid format"},
		{do(portal.StartOperationStepUp(ctx, csOperation, map[string]any{"password": "p"}, "has space 123")), "invalid format"},
		{do(portal.StartOperationStepUp(ctx, csOperation, map[string]any{"password": "p"}, "")), "Idempotency-Key is required"},
		{do(portal.StartOperationStepUp(ctx, csOperation, map[string]any{"password": "p", "otpChannel": "SMS"}, "stepup_req_0001")), "does not accept otpChannel"},
		{do(portal.VerifyOperationStepUp(ctx, csOperation, map[string]any{"challengeId": csChallenge, "code": "1234"}, "")), "code has an invalid format"},
		{do(portal.VerifyOperationStepUp(ctx, csOperation, map[string]any{"challengeId": csChallenge, "code": "123456"}, "verify-key-0001")), "does not take an Idempotency-Key"},
		{do(portal.InitiateW2W(ctx, transfer(map[string]any{"otpChannel": "SMS"}), "k1")), "does not accept otpChannel"},
		{do(portal.QuoteW2W(ctx, transfer(map[string]any{"amount": 125.5}))), "minor units"},
		{do(portal.QuoteW2W(ctx, transfer(map[string]any{"destinationWalletNo": "123"}))), "destinationWalletNo has an invalid format"},
		{do(portal.InitiateW2W(ctx, transfer(nil), "")), "Idempotency-Key is required"},
		{do(portal.GetLoyaltyBalance(ctx, "", 0)), "requires loyaltyProgramId"},
		{do(portal.GetLoyaltyHistory(ctx, csLoyalty, 201)), "limit must be an integer"},
		{func() error { _, err := portal.ListOperations(ctx, map[string]any{"endUserId": "x"}); return err }(), "does not accept the filter"},
		{do(portal.RedeemLoyaltyPoints(ctx, csLoyalty, csAccount, "5", "short")), "idempotencyKey must be at least 8"},
		{do(portal.StartPhoneVerification(ctx, nil, "too-short-key")), "invalid format"},
		{do(portal.StartPhoneVerification(ctx, map[string]any{"locale": "Turkish"}, "")), "locale has an invalid format"},
		{do(portal.StartPhoneVerification(ctx, map[string]any{"locale": "tr", "channel": "EMAIL"}, "")), "does not accept channel"},
		{do(portal.CompletePhoneVerification(ctx, map[string]any{"challengeId": csChallenge, "code": "12"}, "")), "code has an invalid format"},
		{do(portal.CompletePhoneVerification(ctx, map[string]any{"challengeId": csChallenge, "code": "123456"}, "phone-verify-key-0001")), "does not take an Idempotency-Key"},
		{do(portal.StartCardTopup(ctx, csWith(transfer(nil), map[string]any{"creditWalletAccountId": csAccount, "sourceWalletAccountId": nil, "buyer": "x"}), "topup-1")), "buyer must be an object"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "p"}, "")), "Idempotency-Key is required"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "p"}, "short-key")), "invalid format"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": "not-an-address", "password": "p"}, "email-change-key-0001")), "newEmail has an invalid format"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": strings.Repeat("a", 150) + "@example.com", "password": "p"}, "email-change-key-0001")), "newEmail must be at most 160"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com"}, "email-change-key-0001")), "requires password"},
		{do(portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "p", "channel": "EMAIL"}, "email-change-key-0001")), "does not accept channel"},
		{do(portal.VerifyCurrentEmailChange(ctx, csChange, map[string]any{"code": "12345"})), "code has an invalid format"},
		{do(portal.CompleteEmailChange(ctx, csChange, map[string]any{"code": "1234567890a"})), "code has an invalid format"},
		{do(portal.ResendEmailChange(ctx, csChange, map[string]any{"locale": "tr", "newEmail": "x@example.com"})), "does not accept newEmail"},
		{do(portal.GetEmailChange(ctx, "")), "changeId' is required"},
	}
	for _, c := range cases {
		if !errors.Is(c.err, ErrConfiguration) || !strings.Contains(c.err.Error(), c.message) {
			t.Fatalf("want %q, got %v", c.message, c.err)
		}
	}
	if len(calls()) != 0 {
		t.Fatal("nothing may be sent")
	}
}

func TestWalletPortalEmailChangeKeyBodyAndCompletionForgetsTheSession(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, func(w http.ResponseWriter, call csCall, _ int) {
		if strings.HasSuffix(call.Path, "/complete") {
			fmt.Fprint(w, csEnvelope(`{"changeId":"`+csChange+`","phase":"COMPLETED","reauthRequired":true}`))
			return
		}
		fmt.Fprint(w, csEnvelope(`{"changeId":"`+csChange+`","phase":"CURRENT","reauthRequired":false}`))
	})
	store := NewInMemoryWalletCustomerTokenStore()
	portal := csPortal(t, client, store)
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "wallet-pass-2026"}, "email-change-key-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.ResendEmailChange(ctx, csChange, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.VerifyCurrentEmailChange(ctx, csChange, map[string]any{"code": "123456"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := portal.HasSession(ctx); err != nil || !ok {
		t.Fatalf("session before completion: %v %v", ok, err)
	}
	if _, err := portal.CompleteEmailChange(ctx, csChange, map[string]any{"code": "654321"}); err != nil {
		t.Fatal(err)
	}
	sent := calls()
	base := "/api/portal/v1/wallet/auth/email-change"
	want := []string{base, base + "/" + csChange + "/resend", base + "/" + csChange + "/current", base + "/" + csChange + "/complete"}
	for i, call := range sent {
		if call.Path != want[i] || !call.SignatureOK || call.Auth != "Bearer at_cust_access_1" {
			t.Fatalf("call %d: %+v", i, call)
		}
		if (call.Key != "") != (i == 0) {
			t.Fatalf("call %d key %q", i, call.Key)
		}
	}
	if sent[0].Key != "email-change-key-0001" || string(sent[0].Body) != `{"newEmail":"new@example.com","password":"wallet-pass-2026"}` || string(sent[1].Body) != "{}" {
		t.Fatalf("bodies %s %s", sent[0].Body, sent[1].Body)
	}
	if ok, _ := portal.HasSession(ctx); ok {
		t.Fatal("the platform ended the sessions: the stored tokens are deleted")
	}
}

func TestWalletPortalEmailChangeWithoutReauthKeepsTheSession(t *testing.T) {
	client, _, _ := newSessionClient(t, 0, func(w http.ResponseWriter, _ csCall, _ int) {
		fmt.Fprint(w, csEnvelope(`{"changeId":"`+csChange+`","phase":"NEW","reauthRequired":false}`))
	})
	portal := csPortal(t, client, NewInMemoryWalletCustomerTokenStore())
	ctx := context.Background()
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.CompleteEmailChange(ctx, csChange, map[string]any{"code": "654321"}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := portal.HasSession(ctx); !ok {
		t.Fatal("the session is kept")
	}
}

func TestWalletPortalEndUserIPIsCheckedOnceAndSentOnEveryCall(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	store := NewInMemoryWalletCustomerTokenStore()
	ctx := context.Background()
	for _, bad := range []string{"not-an-ip", "300.1.1.1", "example.com", "fe80::1%eth0"} {
		_, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey, TokenStore: store, EndUserIP: bad})
		if !errors.Is(err, ErrConfiguration) || !strings.Contains(err.Error(), "endUserIp must be an IPv4 or IPv6 address") {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	portal, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey, TokenStore: store, EndUserIP: " 203.0.113.7 "})
	if err != nil || portal.EndUserIP() != "203.0.113.7" {
		t.Fatalf("portal %v %v", portal, err)
	}
	if _, err := portal.SaveSession(ctx, csIssued(1, 900)); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.GetMe(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := portal.StartEmailChange(ctx, map[string]any{"newEmail": "new@example.com", "password": "wallet-pass-2026"}, "email-change-key-0001"); err != nil {
		t.Fatal(err)
	}
	v6, err := csPortal(t, client, store).WithEndUserIP("2001:db8::1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v6.GetBalances(ctx); err != nil {
		t.Fatal(err)
	}
	without, err := v6.WithEndUserIP("")
	if err != nil || without.EndUserIP() != "" {
		t.Fatalf("without %v", err)
	}
	if _, err := without.GetTier(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := v6.WithEndUserIP("not-an-ip"); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("WithEndUserIP check: %v", err)
	}
	want := []string{"203.0.113.7", "203.0.113.7", "2001:db8::1", ""}
	for i, call := range calls() {
		if call.EndUserIP != want[i] || !call.SignatureOK {
			t.Fatalf("call %d: ip %q signature %v", i, call.EndUserIP, call.SignatureOK)
		}
	}
}

// ── Token store contract ─────────────────────────────────────────────────

type csFuncStore struct {
	get func() (*WalletCustomerTokenRecord, error)
}

func (s csFuncStore) Get(context.Context, string) (*WalletCustomerTokenRecord, error) { return s.get() }
func (s csFuncStore) Set(context.Context, string, WalletCustomerTokenRecord) error    { return nil }
func (s csFuncStore) Delete(context.Context, string) error                            { return nil }

func TestWalletCustomerTokenStoreContract(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	store := NewInMemoryWalletCustomerTokenStore()
	ctx := context.Background()
	if _, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: " ", TokenStore: store}); !errors.Is(err, ErrConfiguration) {
		t.Fatal("empty customer key")
	}
	if _, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey}); !errors.Is(err, ErrConfiguration) {
		t.Fatal("missing store")
	}
	if _, err := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey, TokenStore: store, RefreshSkew: -time.Second}); !errors.Is(err, ErrConfiguration) {
		t.Fatal("negative skew")
	}
	portal := csPortal(t, client, store)

	if has, _ := portal.HasSession(ctx); has {
		t.Fatal("no session yet")
	}
	_, err := portal.GetMe(ctx)
	var session *WalletCustomerSessionError
	if !errors.Is(err, ErrWalletCustomerSessionExpired) || !errors.As(err, &session) || session.StatusCode != 0 || !session.SessionEnded || session.CustomerKey != csCustomerKey {
		t.Fatalf("missing session %v", err)
	}
	if len(calls()) != 0 {
		t.Fatal("nothing is sent without a session")
	}

	before := csNow()
	info, err := portal.SaveSession(ctx, csIssued(1, 900))
	if err != nil || info.SessionID != "cs_session_1" {
		t.Fatalf("save %v %+v", err, info)
	}
	record, _ := store.Get(ctx, csCustomerKey)
	if record.ExpiresAt < before+900 || record.ExpiresAt > csNow()+900 || record.RefreshToken != "at_custr_refresh_1" {
		t.Fatalf("record %+v", *record)
	}
	record.AccessToken = "tampered"
	if copied, _ := store.Get(ctx, csCustomerKey); copied.AccessToken != "at_cust_access_1" {
		t.Fatal("the in-memory store hands out copies")
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", *csStored(store), *csStored(store), *csStored(store)), "at_cust_access_1") {
		t.Fatal("a record must not print its tokens")
	}
	if has, _ := portal.HasSession(ctx); !has {
		t.Fatal("session stored")
	}
	var api *APIError
	if _, err = portal.SaveSession(ctx, json.RawMessage(`{"accessToken":"at_live_x","refreshToken":"at_custr_1","expiresIn":900,"refreshExpiresAt":1}`)); !errors.As(err, &api) {
		t.Fatalf("not customer tokens: %v", err)
	}
	if _, err = portal.SaveSession(ctx, csWithExpiresIn(0)); !errors.As(err, &api) {
		t.Fatalf("expiresIn 0: %v", err)
	}
	if err = portal.ForgetSession(ctx); err != nil {
		t.Fatal(err)
	}
	if gone, _ := store.Get(ctx, csCustomerKey); gone != nil {
		t.Fatal("forgotten")
	}
	broken, _ := client.Wallet.Portal(WalletPortalConfig{CustomerKey: csCustomerKey, TokenStore: csFuncStore{get: func() (*WalletCustomerTokenRecord, error) {
		return &WalletCustomerTokenRecord{AccessToken: "x"}, nil
	}}})
	if _, err = broken.GetMe(ctx); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("malformed record %v", err)
	}
}

func csStored(store *InMemoryWalletCustomerTokenStore) *WalletCustomerTokenRecord {
	record, _ := store.Get(context.Background(), csCustomerKey)
	return record
}

func csWithExpiresIn(expiresIn int64) json.RawMessage { return csIssued(2, expiresIn) }

// ── Refresh: single flight, reuse, other processes ───────────────────────

func csRefreshingReply(delay time.Duration) func(http.ResponseWriter, csCall, int) {
	var rotation atomic.Int32
	rotation.Store(1)
	return func(w http.ResponseWriter, call csCall, _ int) {
		if call.Path == csRefreshPath {
			time.Sleep(delay)
			fmt.Fprint(w, csEnvelope(string(csIssued(int(rotation.Add(1)), 900))))
			return
		}
		fmt.Fprint(w, csEnvelope(`{"ok":true}`))
	}
}

func TestWalletPortalRefreshesOnceForConcurrentCalls(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, csRefreshingReply(30*time.Millisecond))
	store := NewInMemoryWalletCustomerTokenStore()
	ctx := context.Background()
	_ = store.Set(ctx, csCustomerKey, csRecord(1, csNow()+5))
	first, second := csPortal(t, client, store), csPortal(t, client, store)
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for _, call := range []func() (json.RawMessage, error){
		func() (json.RawMessage, error) { return first.GetMe(ctx) },
		func() (json.RawMessage, error) { return first.GetBalances(ctx) },
		func() (json.RawMessage, error) { return first.GetTier(ctx) },
		func() (json.RawMessage, error) { return second.GetMe(ctx) },
		func() (json.RawMessage, error) { return second.ListWallets(ctx) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := call()
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var refreshes []csCall
	for _, call := range calls() {
		if call.Path == csRefreshPath {
			refreshes = append(refreshes, call)
		} else if csBearer(call) != "at_cust_access_2" {
			t.Fatalf("portal call with %s", call.Auth)
		}
	}
	if len(refreshes) != 1 || string(refreshes[0].Body) != `{"refreshToken":"at_custr_refresh_1"}` || refreshes[0].Auth != "Bearer at_live_merchant" || !refreshes[0].SignatureOK {
		t.Fatalf("one signed merchant refresh per customer, got %+v", refreshes)
	}
	if record, _ := store.Get(ctx, csCustomerKey); record.RefreshToken != "at_custr_refresh_2" {
		t.Fatal("rotated record stored")
	}
}

func TestWalletPortalRefreshesOnceAfterSessionInvalid(t *testing.T) {
	var rotation atomic.Int32
	rotation.Store(1)
	client, calls, _ := newSessionClient(t, 0, func(w http.ResponseWriter, call csCall, _ int) {
		switch {
		case call.Path == csRefreshPath:
			fmt.Fprint(w, csEnvelope(string(csIssued(int(rotation.Add(1)), 900))))
		case csBearer(call) == "at_cust_access_1":
			productJSON(w, 401, `{"code":"AUTH_CUSTOMER_SESSION_INVALID"}`)
		default:
			fmt.Fprint(w, csEnvelope(`{"id":"me"}`))
		}
	})
	store := NewInMemoryWalletCustomerTokenStore()
	_ = store.Set(context.Background(), csCustomerKey, csRecord(1, csNow()+900))
	data, err := csPortal(t, client, store).GetMe(context.Background())
	if err != nil || string(data) != `{"id":"me"}` {
		t.Fatalf("%v %s", err, data)
	}
	var order []string
	for _, call := range calls() {
		if call.Path == csRefreshPath {
			order = append(order, "refresh")
		} else {
			order = append(order, csBearer(call))
		}
	}
	if !slices.Equal(order, []string{"at_cust_access_1", "refresh", "at_cust_access_2"}) {
		t.Fatalf("order %v", order)
	}
}

func TestWalletPortalTokenRefusedAfterRefreshEndsTheSession(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, func(w http.ResponseWriter, call csCall, _ int) {
		if call.Path == csRefreshPath {
			fmt.Fprint(w, csEnvelope(string(csIssued(2, 900))))
			return
		}
		productJSON(w, 401, `{"code":"AUTH_CUSTOMER_SESSION_INVALID"}`)
	})
	store := NewInMemoryWalletCustomerTokenStore()
	_ = store.Set(context.Background(), csCustomerKey, csRecord(1, csNow()+900))
	_, err := csPortal(t, client, store).GetMe(context.Background())
	var session *WalletCustomerSessionError
	if !errors.Is(err, ErrWalletCustomerSessionExpired) || !errors.As(err, &session) || !session.SessionEnded {
		t.Fatalf("error %v", err)
	}
	refreshes := 0
	for _, call := range calls() {
		if call.Path == csRefreshPath {
			refreshes++
		}
	}
	if refreshes != 1 || csStored(store) != nil {
		t.Fatalf("%d refreshes, record %v", refreshes, csStored(store))
	}
}

func TestWalletPortalRefreshReuseDeletesBindingKeeps(t *testing.T) {
	ctx := context.Background()
	client, calls, _ := newSessionClient(t, 0, func(w http.ResponseWriter, call csCall, _ int) {
		if call.Path == csRefreshPath {
			productJSON(w, 401, `{"code":"AUTH_REFRESH_REUSED"}`)
			return
		}
		fmt.Fprint(w, csEnvelope(`{}`))
	})
	store := NewInMemoryWalletCustomerTokenStore()
	_ = store.Set(ctx, csCustomerKey, csRecord(1, csNow()-1))
	_, err := csPortal(t, client, store).GetMe(ctx)
	var session *WalletCustomerSessionError
	if !errors.Is(err, ErrWalletCustomerRefreshReused) || !errors.As(err, &session) || session.CustomerKey != csCustomerKey {
		t.Fatalf("error %v", err)
	}
	if csStored(store) != nil || len(calls()) != 1 {
		t.Fatalf("record deleted, only the refresh sent (%d)", len(calls()))
	}

	client, _, _ = newSessionClient(t, 0, func(w http.ResponseWriter, _ csCall, _ int) {
		productJSON(w, 401, `{"code":"AUTH_SESSION_BINDING_MISMATCH"}`)
	})
	kept := NewInMemoryWalletCustomerTokenStore()
	_ = kept.Set(ctx, csCustomerKey, csRecord(1, csNow()+900))
	_, err = csPortal(t, client, kept).GetMe(ctx)
	if !errors.Is(err, ErrWalletCustomerSessionBinding) || !errors.As(err, &session) || session.SessionEnded {
		t.Fatalf("binding %v", err)
	}
	if csStored(kept) == nil || csStored(kept).AccessToken != "at_cust_access_1" {
		t.Fatal("a binding error does not burn the stored session")
	}
}

func TestWalletPortalExpiredRefreshTokenIsNotSent(t *testing.T) {
	client, calls, _ := newSessionClient(t, 0, nil)
	store := NewInMemoryWalletCustomerTokenStore()
	record := csRecord(1, csNow()-10)
	record.RefreshExpiresAt = csNow() - 1
	_ = store.Set(context.Background(), csCustomerKey, record)
	_, err := csPortal(t, client, store).GetMe(context.Background())
	if !errors.Is(err, ErrWalletCustomerSessionExpired) || len(calls()) != 0 || csStored(store) != nil {
		t.Fatalf("error %v, %d sends", err, len(calls()))
	}
}

type csRefresher struct {
	mu   sync.Mutex
	sent []string
	fn   func(string) (json.RawMessage, error)
}

func (r *csRefresher) Refresh(_ context.Context, token string, _ ...WalletCustomerSessionOptions) (json.RawMessage, error) {
	r.mu.Lock()
	r.sent = append(r.sent, token)
	r.mu.Unlock()
	return r.fn(token)
}

func TestWalletCustomerRefreshByAnotherProcessIsPickedUp(t *testing.T) {
	refresher := &csRefresher{fn: func(string) (json.RawMessage, error) { return csIssued(9, 900), nil }}
	tokens := newWalletCustomerTokens(refresher, time.Now)
	store := NewInMemoryWalletCustomerTokenStore()
	_ = store.Set(context.Background(), csCustomerKey, csRecord(2, csNow()+900))
	// The caller still holds token 1 (it read the store before the other process refreshed).
	record, err := tokens.refresh(context.Background(), csCustomerKey, store, "at_cust_access_1")
	if err != nil || record.AccessToken != "at_cust_access_2" || len(refresher.sent) != 0 {
		t.Fatalf("%v %+v %v", err, record, refresher.sent)
	}
}

func TestWalletCustomerRefreshInProgressWaitsAndNeverResends(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryWalletCustomerTokenStore()
	_ = store.Set(ctx, csCustomerKey, csRecord(1, csNow()-1))
	refresher := &csRefresher{fn: func(string) (json.RawMessage, error) {
		return nil, &APIError{StatusCode: 409, Code: WalletCustomerSessionCodeRefreshInProgress}
	}}
	tokens := newWalletCustomerTokens(refresher, time.Now)
	var waits []time.Duration
	tokens.sleep = func(_ context.Context, wait time.Duration) error {
		waits = append(waits, wait)
		if len(waits) == 2 {
			_ = store.Set(ctx, csCustomerKey, csRecord(2, csNow()+900)) // the other process stored its rotation
		}
		return nil
	}
	record, err := tokens.refresh(ctx, csCustomerKey, store, "at_cust_access_1")
	if err != nil || record.AccessToken != "at_cust_access_2" || !slices.Equal(refresher.sent, []string{"at_custr_refresh_1"}) {
		t.Fatalf("%v %+v %v", err, record, refresher.sent)
	}
	if !slices.Equal(waits, []time.Duration{250 * time.Millisecond, 500 * time.Millisecond}) {
		t.Fatalf("waits %v", waits)
	}

	waits = nil
	stuck := newWalletCustomerTokens(refresher, time.Now)
	stuck.sleep = func(_ context.Context, wait time.Duration) error { waits = append(waits, wait); return nil }
	_ = store.Set(ctx, csCustomerKey, csRecord(3, csNow()-1))
	_, err = stuck.refresh(ctx, csCustomerKey, store, "at_cust_access_3")
	var session *WalletCustomerSessionError
	if !errors.As(err, &session) || session.Code != WalletCustomerSessionCodeRefreshInProgress || session.SessionEnded {
		t.Fatalf("error %v", err)
	}
	if !slices.Equal(waits, []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 1500 * time.Millisecond}) {
		t.Fatalf("waits %v", waits)
	}
	if csStored(store).RefreshToken != "at_custr_refresh_3" {
		t.Fatal("the record is kept")
	}
}

type csLockingStore struct {
	*InMemoryWalletCustomerTokenStore
	mu    sync.Mutex
	locks []string
}

func (s *csLockingStore) WithLock(ctx context.Context, customerKey string, work func(context.Context) error) error {
	s.mu.Lock()
	s.locks = append(s.locks, customerKey)
	s.mu.Unlock()
	return work(ctx)
}

func TestWalletCustomerRefreshRunsInsideTheStoreLock(t *testing.T) {
	ctx := context.Background()
	store := &csLockingStore{InMemoryWalletCustomerTokenStore: NewInMemoryWalletCustomerTokenStore()}
	_ = store.Set(ctx, csCustomerKey, csRecord(1, csNow()-1))
	release := make(chan struct{})
	refresher := &csRefresher{fn: func(string) (json.RawMessage, error) { <-release; return csIssued(2, 900), nil }}
	tokens := newWalletCustomerTokens(refresher, time.Now)
	var wg sync.WaitGroup
	results := make(chan string, 3)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			record, err := tokens.refresh(ctx, csCustomerKey, store, "at_cust_access_1")
			if err != nil {
				results <- err.Error()
				return
			}
			results <- record.AccessToken
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(results)
	for token := range results {
		if token != "at_cust_access_2" {
			t.Fatalf("result %s", token)
		}
	}
	if !slices.Equal(store.locks, []string{csCustomerKey}) || !slices.Equal(refresher.sent, []string{"at_custr_refresh_1"}) {
		t.Fatalf("locks %v, sent %v", store.locks, refresher.sent)
	}
}
