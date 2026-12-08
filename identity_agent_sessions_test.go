package lunixi

// Contract source: api-gateway identity-agent.controller.ts (the five session
// routes), identity-agent-mandate.controller.ts (GET :id/sessions),
// dtos/agent-session.dto.ts, dtos/verify-agent.dto.ts (sessionToken) and
// dtos/query-agent-verification.dto.ts (sessionId); identity-service
// interfaces/agent-session.interface.ts. Every id, token and reference here is
// made up.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	testAgentSessionID    = "5d6e7f80-9a1b-4c2d-8e3f-405162738495"
	testAgentSessionToken = "ags_TESTtokenTESTtokenTESTtokenTESTtokenTESTtok"
	testAgentSessions     = "/api/v1/identity/agents/sessions"
)

func testAgentSessionView(status string) string {
	return `{"id":"` + testAgentSessionID + `","mandateId":"` + testAgentMandateID + `","status":"` + status + `","endReason":` +
		map[bool]string{true: `"logout"`, false: "null"}[status == "ended"] +
		`,"agent":{"issuerId":"agent.example","keyId":"kid-test"},"createdAt":"2026-12-08T10:00:00.000Z","expiresAt":"2026-12-08T10:15:00.000Z",` +
		`"idleExpiresAt":null,"lastSeenAt":null,"endedAt":null,"endedBy":null,"verificationId":"agv_0123456789abcdef0123456789abcdef","subjectErased":false}`
}

func testAgentSessionOpenRequest() IdentityAgentSessionOpenRequest {
	return IdentityAgentSessionOpenRequest{
		AgentProof:     &IdentityAgentProof{HTTPSignature: testAgentSignature()},
		Surface:        "mcp",
		MandateID:      testAgentMandateID,
		SubjectRef:     "customer-test-42",
		IdempotencyKey: "login-test-0001",
	}
}

func TestIdentityAgentSessionTokenFixtureHasTheServerFormat(t *testing.T) {
	if !identityAgentSessionTokenPattern.MatchString(testAgentSessionToken) {
		t.Fatal("fixture token")
	}
}

func TestIdentityAgentOpenSession(t *testing.T) {
	opened := `{"verificationId":"agv_0123456789abcdef0123456789abcdef","replayed":false,"session":{"opened":true,"id":"` + testAgentSessionID +
		`","mandateId":"` + testAgentMandateID + `","token":"` + testAgentSessionToken + `","tokenReturned":true,` +
		`"expiresAt":"2026-12-08T10:15:00.000Z","idleExpiresAt":"2026-12-08T10:05:00.000Z"}}`
	replayed := `{"verificationId":"agv_0123456789abcdef0123456789abcdef","replayed":true,"session":{"opened":true,"id":"` + testAgentSessionID +
		`","mandateId":"` + testAgentMandateID + `","tokenReturned":false,"expiresAt":"2026-12-08T10:15:00.000Z","idleExpiresAt":null}}`
	refused := `{"verificationId":"agv_0123456789abcdef0123456789abcdef","replayed":false,"session":{"opened":false,"reason":"session_limit"}}`
	answers := []string{opened, replayed, refused}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, len(answers)-1)]+`}`)
	})
	ctx := context.Background()
	request := testAgentSessionOpenRequest()
	request.TTLSeconds = 900
	request.IdleTimeoutSeconds = 300
	request.Context = &IdentityAgentSessionContext{ToolName: "login"}
	raw, err := client.Identity.Agents.OpenSession(ctx, request)
	var view IdentityAgentSessionOpenView
	if err != nil || json.Unmarshal(raw, &view) != nil || !view.Session.Opened || view.Session.Token != testAgentSessionToken ||
		!view.Session.TokenReturned || view.Session.IdleExpiresAt == nil || view.Replayed {
		t.Fatalf("open %s %v", raw, err)
	}
	for _, printed := range []string{view.Session.String(), fmt.Sprintf("%v", view.Session), fmt.Sprintf("%#v", view.Session), fmt.Sprintf("%+v", view)} {
		if strings.Contains(printed, testAgentSessionToken) || !strings.Contains(printed, "[REDACTED]") {
			t.Errorf("token printed: %s", printed)
		}
	}
	raw, err = client.Identity.Agents.OpenSession(ctx, testAgentSessionOpenRequest())
	view = IdentityAgentSessionOpenView{}
	if err != nil || json.Unmarshal(raw, &view) != nil || !view.Session.Opened || view.Session.Token != "" || view.Session.TokenReturned ||
		!view.Replayed || view.Session.ID != testAgentSessionID {
		t.Fatalf("replay %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.OpenSession(ctx, testAgentSessionOpenRequest())
	view = IdentityAgentSessionOpenView{}
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Session.Opened || view.Session.Reason != "session_limit" {
		t.Fatalf("not opened %s %v", raw, err)
	}
	sent := requests()
	if len(sent) != 3 || sent[0].Method != "POST" || sent[0].URI != testAgentSessions || sent[0].Key != "" {
		t.Fatalf("requests %+v", sent)
	}
	var body map[string]any
	if json.Unmarshal(sent[0].Body, &body) != nil {
		t.Fatal("body")
	}
	proof, _ := body["agentProof"].(map[string]any)
	signature, _ := proof["httpSignature"].(map[string]any)
	if signature["method"] != "POST" || body["surface"] != "mcp" || body["mandateId"] != testAgentMandateID || body["subjectRef"] != "customer-test-42" ||
		body["idempotencyKey"] != "login-test-0001" || body["ttlSeconds"] != float64(900) || body["idleTimeoutSeconds"] != float64(300) {
		t.Fatalf("body %s", sent[0].Body)
	}
	if toolName := body["context"].(map[string]any)["toolName"]; toolName != "login" || len(body) != 8 {
		t.Fatalf("body %s", sent[0].Body)
	}
	if !sameJSON(sent[1].Body, `{"agentProof":{"httpSignature":{"signature":"sig1=:ZmFrZS1zaWduYXR1cmUtZm9yLXRlc3Rz:",`+
		`"signatureInput":"sig1=(\"@method\" \"@authority\" \"@path\" \"signature-agent\");created=1765180800;expires=1765181100;nonce=\"n-test-1\";keyid=\"kid-test\";tag=\"web-bot-auth\"",`+
		`"signatureAgent":"\"https://agent.example\"","method":"POST","authority":"shop.example.com","path":"/mcp?session=abc"}},`+
		`"surface":"mcp","mandateId":"`+testAgentMandateID+`","subjectRef":"customer-test-42","idempotencyKey":"login-test-0001"}`) {
		t.Fatalf("minimal body %s", sent[1].Body)
	}
}

func TestIdentityAgentOpenSessionRefusesBeforeSending(t *testing.T) {
	ctx := context.Background()
	for name, test := range map[string]struct {
		change  func(*IdentityAgentSessionOpenRequest)
		message string
	}{
		"surface":      {func(r *IdentityAgentSessionOpenRequest) { r.Surface = "web" }, "surface must be one of"},
		"no mandate":   {func(r *IdentityAgentSessionOpenRequest) { r.MandateID = "" }, "mandateId must be a UUID"},
		"no subject":   {func(r *IdentityAgentSessionOpenRequest) { r.SubjectRef = "" }, "subjectRef is required"},
		"subject pad":  {func(r *IdentityAgentSessionOpenRequest) { r.SubjectRef = " customer-test-42" }, "subjectRef has an invalid format"},
		"no key":       {func(r *IdentityAgentSessionOpenRequest) { r.IdempotencyKey = "" }, "idempotencyKey is required"},
		"short key":    {func(r *IdentityAgentSessionOpenRequest) { r.IdempotencyKey = "short" }, "idempotencyKey has an invalid format"},
		"ttl low":      {func(r *IdentityAgentSessionOpenRequest) { r.TTLSeconds = 59 }, "ttlSeconds must be an integer from 60 to 86400"},
		"ttl high":     {func(r *IdentityAgentSessionOpenRequest) { r.TTLSeconds = 86401 }, "ttlSeconds must be an integer from 60 to 86400"},
		"idle low":     {func(r *IdentityAgentSessionOpenRequest) { r.IdleTimeoutSeconds = 59 }, "idleTimeoutSeconds must be an integer from 60 to 3600"},
		"idle high":    {func(r *IdentityAgentSessionOpenRequest) { r.IdleTimeoutSeconds = 3601 }, "idleTimeoutSeconds must be an integer from 60 to 3600"},
		"tool name":    {func(r *IdentityAgentSessionOpenRequest) { r.Context = &IdentityAgentSessionContext{ToolName: "log in"} }, "context.toolName has an invalid format"},
		"proof method": {func(r *IdentityAgentSessionOpenRequest) { r.AgentProof.HTTPSignature.Method = "" }, "agentProof.httpSignature.method is required"},
	} {
		request := testAgentSessionOpenRequest()
		test.change(&request)
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.Agents.OpenSession(ctx, request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "customer-test-42") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentIntrospectSession(t *testing.T) {
	answers := []string{
		`{"session":{"status":"active","id":"` + testAgentSessionID + `","mandateId":"` + testAgentMandateID +
			`","expiresAt":"2026-12-08T10:15:00.000Z","idleExpiresAt":null,"binding":"matched"},"checkedAt":"2026-12-08T10:01:00.000Z"}`,
		`{"session":{"status":"not_found"},"checkedAt":"2026-12-08T10:01:00.000Z"}`,
	}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, len(answers)-1)]+`}`)
	})
	ctx := context.Background()
	raw, err := client.Identity.Agents.IntrospectSession(ctx, IdentityAgentSessionIntrospectRequest{
		SessionToken: testAgentSessionToken, AgentProof: &IdentityAgentProof{HTTPSignature: testAgentSignature()},
	})
	var view IdentityAgentSessionIntrospectView
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Session.Status != "active" || view.Session.Binding != "matched" ||
		view.Session.ID != testAgentSessionID || view.CheckedAt == "" {
		t.Fatalf("introspect %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.IntrospectSession(ctx, IdentityAgentSessionIntrospectRequest{SessionToken: testAgentSessionToken})
	view = IdentityAgentSessionIntrospectView{}
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Session.Status != "not_found" || view.Session.Binding != "" {
		t.Fatalf("not found %s %v", raw, err)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].Method != "POST" || sent[0].URI != testAgentSessions+"/introspect" || strings.Contains(sent[0].URI, "ags_") {
		t.Fatalf("requests %+v", sent)
	}
	var body map[string]any
	if json.Unmarshal(sent[0].Body, &body) != nil || body["sessionToken"] != testAgentSessionToken || body["agentProof"] == nil {
		t.Fatalf("body %s", sent[0].Body)
	}
	if !sameJSON(sent[1].Body, `{"sessionToken":"`+testAgentSessionToken+`"}`) {
		t.Fatalf("no proof body %s", sent[1].Body)
	}
	request := IdentityAgentSessionIntrospectRequest{SessionToken: testAgentSessionToken}
	for _, printed := range []string{request.String(), fmt.Sprintf("%v", request), fmt.Sprintf("%#v", request)} {
		if strings.Contains(printed, testAgentSessionToken) {
			t.Errorf("token printed: %s", printed)
		}
	}
	for name, token := range map[string]string{
		"empty":  "",
		"prefix": "agt_" + testAgentSessionToken[4:],
		"short":  testAgentSessionToken[:46],
		"long":   testAgentSessionToken + "A",
		"chars":  testAgentSessionToken[:46] + "=",
	} {
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.Agents.IntrospectSession(ctx, IdentityAgentSessionIntrospectRequest{SessionToken: token})
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), "sessionToken") || (token != "" && strings.Contains(err.Error(), token)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentRefreshAndEndSession(t *testing.T) {
	answers := []string{
		`{"refreshed":true,"replayed":false,"session":` + testAgentSessionView("active") + `}`,
		`{"refreshed":false,"replayed":false,"reason":"session_not_active","session":` + testAgentSessionView("expired") + `}`,
		`{"ended":true,"session":` + testAgentSessionView("ended") + `}`,
		`{"ended":false,"session":` + testAgentSessionView("ended") + `}`,
	}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, len(answers)-1)]+`}`)
	})
	ctx := context.Background()
	agents := client.Identity.Agents
	raw, err := agents.RefreshSession(ctx, testAgentSessionID, IdentityAgentSessionRefreshRequest{IdempotencyKey: "refresh-test-0001", TTLSeconds: 1800})
	var refreshed IdentityAgentSessionRefreshResult
	if err != nil || json.Unmarshal(raw, &refreshed) != nil || !refreshed.Refreshed || refreshed.Session.Status != "active" ||
		refreshed.Session.Agent.IssuerID != "agent.example" {
		t.Fatalf("refresh %s %v", raw, err)
	}
	raw, err = agents.RefreshSession(ctx, testAgentSessionID, IdentityAgentSessionRefreshRequest{IdempotencyKey: "refresh-test-0002"})
	refreshed = IdentityAgentSessionRefreshResult{}
	if err != nil || json.Unmarshal(raw, &refreshed) != nil || refreshed.Refreshed || refreshed.Reason != "session_not_active" {
		t.Fatalf("not refreshed %s %v", raw, err)
	}
	raw, err = agents.EndSession(ctx, testAgentSessionID, IdentityAgentSessionEndRequest{EndReason: "ended_by_merchant"})
	var ended IdentityAgentSessionEndResult
	if err != nil || json.Unmarshal(raw, &ended) != nil || !ended.Ended || ended.Session.EndReason == nil || *ended.Session.EndReason != "logout" {
		t.Fatalf("end %s %v", raw, err)
	}
	raw, err = agents.EndSession(ctx, testAgentSessionID, IdentityAgentSessionEndRequest{})
	ended = IdentityAgentSessionEndResult{}
	if err != nil || json.Unmarshal(raw, &ended) != nil || ended.Ended {
		t.Fatalf("already ended %s %v", raw, err)
	}
	sent := requests()
	if len(sent) != 4 || sent[0].URI != testAgentSessions+"/"+testAgentSessionID+"/refresh" || sent[2].URI != testAgentSessions+"/"+testAgentSessionID+"/end" ||
		sent[0].Method != "POST" || sent[2].Method != "POST" || sent[0].Key != "" {
		t.Fatalf("requests %+v", sent)
	}
	for index, want := range []string{
		`{"idempotencyKey":"refresh-test-0001","ttlSeconds":1800}`, `{"idempotencyKey":"refresh-test-0002"}`,
		`{"endReason":"ended_by_merchant"}`, `{}`,
	} {
		if !sameJSON(sent[index].Body, want) {
			t.Errorf("body %d %s", index, sent[index].Body)
		}
	}
	for name, call := range map[string]func(*Client) error{
		"refresh id": func(c *Client) error {
			_, err := c.Identity.Agents.RefreshSession(ctx, "session-1", IdentityAgentSessionRefreshRequest{IdempotencyKey: "refresh-test-0003"})
			return err
		},
		"refresh key": func(c *Client) error {
			_, err := c.Identity.Agents.RefreshSession(ctx, testAgentSessionID, IdentityAgentSessionRefreshRequest{})
			return err
		},
		"refresh ttl": func(c *Client) error {
			_, err := c.Identity.Agents.RefreshSession(ctx, testAgentSessionID, IdentityAgentSessionRefreshRequest{IdempotencyKey: "refresh-test-0004", TTLSeconds: 30})
			return err
		},
		"end id": func(c *Client) error {
			_, err := c.Identity.Agents.EndSession(ctx, "session-1", IdentityAgentSessionEndRequest{})
			return err
		},
		"end reason": func(c *Client) error {
			_, err := c.Identity.Agents.EndSession(ctx, testAgentSessionID, IdentityAgentSessionEndRequest{EndReason: "expired"})
			return err
		},
	} {
		local, recorded := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(local), recorded())
	}
	refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 404, `{"success":false,"code":"identity.agent_session.not_found"}`)
	})
	_, err = refusing.Identity.Agents.EndSession(ctx, testAgentSessionID, IdentityAgentSessionEndRequest{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeSessionNotFound {
		t.Fatalf("not found %v", err)
	}
}

func TestIdentityAgentMandateListSessions(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":[`+testAgentSessionView("active")+`],"pageInfo":{"hasMore":true,"nextCursor":"cur_test_9","totalCount":null}}`)
	})
	ctx := context.Background()
	page, err := client.Identity.AgentMandates.ListSessions(ctx, testAgentMandateID, IdentityAgentSessionListFilters{Limit: 10, Status: "active"})
	if err != nil || len(page.Items) != 1 || page.NextCursor != "cur_test_9" || !page.HasMore {
		t.Fatalf("page %+v %v", page, err)
	}
	var view IdentityAgentSessionView
	if json.Unmarshal(page.Items[0], &view) != nil || view.ID != testAgentSessionID || view.Status != "active" || view.VerificationID == "" {
		t.Fatalf("row %s", page.Items[0])
	}
	if sent := requests(); sent[0].Method != "GET" || sent[0].URI != testAgentMandates+"/"+testAgentMandateID+"/sessions?limit=10&status=active" {
		t.Fatalf("request %+v", sent[0])
	}
	for name, filters := range map[string]IdentityAgentSessionListFilters{
		"not_found status": {Status: "not_found"},
		"limit":            {Limit: 101},
		"cursor":           {Cursor: strings.Repeat("c", 513)},
	} {
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.AgentMandates.ListSessions(ctx, testAgentMandateID, filters)
		expectLocalError(t, name, err, recorded())
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.AgentMandates.ListSessions(ctx, "mandate-1", IdentityAgentSessionListFilters{})
	expectLocalError(t, "mandate id", err, recorded())
}

func TestIdentityAgentVerifyWithSessionToken(t *testing.T) {
	answer := strings.TrimSuffix(testAgentVerification, "}") + `,"session":{"status":"active","binding":"key_mismatch"}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+answer+`}`)
	})
	ctx := context.Background()
	request := IdentityAgentVerifyRequest{
		AgentProof: &IdentityAgentProof{HTTPSignature: testAgentSignature()}, Surface: "mcp", IdempotencyKey: "verify-session-0001",
		MandateID: testAgentMandateID, Action: "account.balance_read", SubjectRef: "customer-test-42", SessionToken: testAgentSessionToken,
	}
	raw, err := client.Identity.Agents.Verify(ctx, request)
	var view IdentityAgentVerifyResultView
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Session == nil || view.Session.Status != "active" || view.Session.Binding != "key_mismatch" {
		t.Fatalf("verify %s %v", raw, err)
	}
	var body map[string]any
	if sent := requests(); json.Unmarshal(sent[0].Body, &body) != nil || body["sessionToken"] != testAgentSessionToken {
		t.Fatalf("body %s", sent[0].Body)
	}
	for _, printed := range []string{request.String(), fmt.Sprintf("%v", request), fmt.Sprintf("%+v", request), fmt.Sprintf("%#v", request)} {
		if strings.Contains(printed, testAgentSessionToken) || !strings.Contains(printed, "[REDACTED]") {
			t.Errorf("token printed: %s", printed)
		}
	}
	request.SessionToken = "ags_short"
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.Agents.Verify(ctx, request)
	expectLocalError(t, "session token", err, recorded())
	if !strings.Contains(err.Error(), "sessionToken has an invalid format") || strings.Contains(err.Error(), "ags_short") {
		t.Fatalf("error %v", err)
	}
}

func TestIdentityAgentVerificationsBySession(t *testing.T) {
	record := `{"verificationId":"agv_0123456789abcdef0123456789abcdef","classification":"verified_agent","sessionId":"` + testAgentSessionID + `"}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":[`+record+`],"pageInfo":{"hasMore":false,"nextCursor":null}}`)
	})
	ctx := context.Background()
	page, err := client.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{SessionID: testAgentSessionID})
	var view IdentityAgentVerificationRecord
	if err != nil || json.Unmarshal(page.Items[0], &view) != nil || view.SessionID == nil || *view.SessionID != testAgentSessionID {
		t.Fatalf("page %+v %v", page, err)
	}
	if sent := requests(); sent[0].URI != "/api/v1/identity/agents/verifications?sessionId="+testAgentSessionID {
		t.Fatalf("request %+v", sent[0])
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{SessionID: "session-1"})
	expectLocalError(t, "session id", err, recorded())
}

func TestIdentityAgentSessionRoutesAndValues(t *testing.T) {
	routes := IdentityRoutes()
	for name, want := range map[string]string{
		"openAgentSession":         "POST " + testAgentSessions,
		"introspectAgentSession":   "POST " + testAgentSessions + "/introspect",
		"refreshAgentSession":      "POST " + testAgentSessions + "/:sessionId/refresh",
		"endAgentSession":          "POST " + testAgentSessions + "/:sessionId/end",
		"listAgentMandateSessions": "GET " + testAgentMandates + "/:mandateId/sessions",
	} {
		if got := routes[name].Method + " " + routes[name].Path; got != want || routes[name].KeyRule() != "none" {
			t.Errorf("%s: %s", name, got)
		}
	}
	if !slices.Equal(routes["openAgentSession"].Required, []string{"agentProof", "surface", "mandateId", "subjectRef", "idempotencyKey"}) ||
		!slices.Equal(routes["openAgentSession"].Optional, []string{"ttlSeconds", "idleTimeoutSeconds", "context"}) ||
		!slices.Equal(routes["introspectAgentSession"].Required, []string{"sessionToken"}) ||
		!slices.Equal(routes["refreshAgentSession"].Optional, []string{"ttlSeconds"}) ||
		!slices.Equal(routes["endAgentSession"].Optional, []string{"endReason"}) ||
		!slices.Contains(routes["verifyAgent"].Optional, "sessionToken") || !slices.Contains(routes["listAgentVerifications"].Query, "sessionId") {
		t.Fatalf("route fields %+v", routes["openAgentSession"])
	}
	for name, test := range map[string]struct {
		got  []string
		want []string
	}{
		"statuses":        {IdentityAgentSessionStatuses(), []string{"active", "ended", "expired"}},
		"lookup statuses": {IdentityAgentSessionLookupStatuses(), []string{"active", "ended", "expired", "not_found"}},
		"end reasons":     {IdentityAgentSessionEndReasons(), []string{"logout", "mandate_revoked", "subject_erased", "expired", "idle_timeout", "ended_by_merchant"}},
		"requested":       {IdentityAgentSessionRequestedEndReasons(), []string{"logout", "ended_by_merchant"}},
		"bindings":        {IdentityAgentSessionBindings(), []string{"matched", "issuer_mismatch", "key_mismatch", "proof_failed", "proof_missing"}},
		"skip reasons":    {IdentityAgentConsumptionSkipReasons()[5:9], []string{"session_not_active", "session_binding_mismatch", "session_limit", "catalog_version_unsupported"}},
		"recommendation":  {IdentityAgentRecommendationReasonCodes()[5:7], []string{"session_not_active", "session_binding_mismatch"}},
		"open fields":     {IdentityAgentSessionOpenFields(), []string{"agentProof", "surface", "mandateId", "subjectRef", "idempotencyKey", "ttlSeconds", "idleTimeoutSeconds", "context"}},
		"introspect":      {IdentityAgentSessionIntrospectFields(), []string{"sessionToken", "agentProof"}},
		"open context":    {IdentityAgentSessionOpenContextFields(), []string{"toolName"}},
		"session errors": {IdentityAgentErrorCodes()[29:36], []string{
			"identity.agent_session.invalid_input", "identity.agent_session.invalid_payload", "identity.agent_session.invalid_token",
			"identity.agent_session.not_found", "identity.agent_session.unavailable", "identity.agent_session.invalid_cursor",
			"identity.agent_session.invalid_status_filter",
		}},
		"refresh":       {IdentityAgentSessionRefreshFields(), []string{"idempotencyKey", "ttlSeconds"}},
		"end":           {IdentityAgentSessionEndFields(), []string{"endReason"}},
		"verify fields": {IdentityAgentVerifyFields()[13:14], []string{"sessionToken"}},
		"auth actions":  {IdentityAgentActions()[70:], []string{"auth.login", "auth.token_refresh", "auth.logout", "auth.signup", "auth.password_reset", "auth.session_list"}},
	} {
		if !slices.Equal(test.got, test.want) {
			t.Errorf("%s: %v", name, test.got)
		}
	}
}
