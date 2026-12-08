package lunixi

// Contract source: api-gateway identity-agent.controller.ts / dtos/verify-agent.dto.ts
// (POST /api/v1/identity/agents/verify) and identity-agent-mandate.controller.ts /
// dtos/create-agent-mandate.dto.ts (/api/v1/identity/agent-mandates); the Node SDK's
// identity-agent.test.js. Every key, id, header and reference here is made up.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testAgentReservationID = "7c9d1e2f-3a4b-4c5d-8e6f-a0b1c2d3e4f5"
	testAgentDigest        = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
	testAgentMandateID     = "3b2e8f4a-1c5d-4e7f-9a0b-c1d2e3f4a5b6"
	testAgentMandates      = "/api/v1/identity/agent-mandates"

	testAgentVerification = `{"verificationId":"agv_0123456789abcdef0123456789abcdef","snapshotId":"idsnp_agv_0123456789abcdef0123456789abcdef",` +
		`"surface":"mcp","agent":{"classification":"verified_agent","declaredBy":"signature","inputModes":[],"humanEvidence":"not_measured",` +
		`"mandate":{"status":"valid","userConfirmed":false},"evidence":[],"reasonCodes":[],"observations":[]},` +
		`"mandateConsumption":{"requested":true,"performed":true,"outcome":"allowed","replayed":false,"status":"active","remainingTotal":"187500"},` +
		`"proof":{"verifiable":true,"token":"eyJhbGciOiJFUzI1NiJ9.e30.c2ln","alg":"ES256","kid":"kid-es-1"},` +
		`"computedAt":"2026-12-08T10:00:00.000Z","expiresAt":"2026-12-08T10:05:00.000Z","replayed":false}`

	testAgentMandate = `{"id":"` + testAgentMandateID + `","status":"active","subject":{"type":"account","hash":"h_0f0f0f"},` +
		`"agent":{"issuerId":"agent.example","actorId":"assistant-01"},"limits":{"perTransactionMax":"50000","totalMax":"200000","currency":"TRY","maxCount":10},` +
		`"usage":{"consumedTotal":"0","consumedCount":0,"remainingTotal":"200000"},"validUntil":"2027-01-08T00:00:00.000Z","signingAlg":"HS256","documentVerifiable":false}`
)

func testAgentSignature() *IdentityAgentHTTPSignature {
	return &IdentityAgentHTTPSignature{
		Signature:      "sig1=:ZmFrZS1zaWduYXR1cmUtZm9yLXRlc3Rz:",
		SignatureInput: `sig1=("@method" "@authority" "@path" "signature-agent");created=1765180800;expires=1765181100;nonce="n-test-1";keyid="kid-test";tag="web-bot-auth"`,
		SignatureAgent: `"https://agent.example"`,
		Method:         "post",
		Authority:      "shop.example.com",
		Path:           "/mcp?session=abc",
	}
}

func testAgentMandateRequest() IdentityAgentMandateCreateRequest {
	return IdentityAgentMandateCreateRequest{
		Subject:    IdentityAgentMandateSubject{Type: "account", ID: "customer-test-42"},
		Agent:      IdentityAgentMandateAgent{IssuerID: "agent.example"},
		Limits:     IdentityAgentMandateLimits{PerTransactionMax: "50000", TotalMax: "200000", Currency: "TRY"},
		ValidUntil: time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC),
	}
}

func TestIdentityAgentRoutesAndValues(t *testing.T) {
	routes := IdentityRoutes()
	if routes["verifyAgent"].Path != "/api/v1/identity/agents/verify" || routes["createAgentMandate"].Path != testAgentMandates ||
		routes["revokeAgentMandate"].Path != testAgentMandates+"/:mandateId/revoke" || routes["verifyAgent"].KeyRule() != "none" {
		t.Fatalf("routes %+v", routes)
	}
	if len(IdentityAgentErrorCodes()) != 49 || len(IdentityAgentSurfaces()) != 2 {
		t.Fatal("value sets")
	}
	if routes["commitAgentReservation"].Path != "/api/v1/identity/agents/reservations/:reservationId/commit" ||
		routes["releaseAgentReservation"].Path != "/api/v1/identity/agents/reservations/:reservationId/release" {
		t.Fatalf("reservation routes %+v", routes)
	}
}

func TestIdentityAgentActionCatalog(t *testing.T) {
	families, actions := IdentityAgentActionFamilies(), IdentityAgentActions()
	if IdentityAgentActionCatalogVersion != 2 || len(families) != 14 || len(actions) != 76 {
		t.Fatalf("catalog %d %d %d", IdentityAgentActionCatalogVersion, len(families), len(actions))
	}
	if families[0] != "account" || families[12] != "support" || families[13] != "auth" || actions[0] != "account.balance_read" ||
		actions[69] != "support.document_request" || actions[70] != "auth.login" || actions[75] != "auth.session_list" {
		t.Fatalf("order %v %v", families, actions)
	}
	seen := map[string]bool{}
	for _, code := range actions {
		family, _, found := strings.Cut(code, ".")
		if !found || !identityAgentActionCode.MatchString(code) || seen[code] || !slices.Contains(families, family) {
			t.Errorf("code %s", code)
		}
		seen[code] = true
	}
	if len(IdentityAgentActionNatures()) != 5 || IdentityAgentActionNatures()[4] != "access" || len(IdentityAgentActionLimitForms()) != 4 || len(IdentityAgentActionRisks()) != 3 {
		t.Fatal("attribute values")
	}
}

func TestIdentityAgentVerifySendsTheForwardedSignature(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"code":"identity.agent_verify.verified","data":`+testAgentVerification+`}`)
	})
	consume := true
	result, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		AgentProof:     &IdentityAgentProof{HTTPSignature: testAgentSignature()},
		Surface:        "mcp",
		IdempotencyKey: "agk_test-0001",
		MandateID:      testAgentMandateID,
		Amount:         "12500",
		Currency:       "TRY",
		SubjectRef:     "customer-test-42",
		Context:        &IdentityAgentVerifyContext{ToolName: "start_payment", ProductContext: "direct_api", RecipientRef: "merchant-order-1"},
		Consume:        &consume,
	})
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Agent struct {
			Classification string `json:"classification"`
		} `json:"agent"`
	}
	if json.Unmarshal(result, &evidence) != nil || evidence.Agent.Classification != "verified_agent" {
		t.Fatalf("result %s", result)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/identity/agents/verify" || sent[0].Key != "" || sent[0].Signed {
		t.Fatalf("request %+v", sent)
	}
	var body struct {
		IdempotencyKey string          `json:"idempotencyKey"`
		Amount         json.RawMessage `json:"amount"`
		Consume        bool            `json:"consume"`
		AgentProof     struct {
			HTTPSignature map[string]string `json:"httpSignature"`
		} `json:"agentProof"`
		Context map[string]string `json:"context"`
	}
	if err = json.Unmarshal(sent[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.IdempotencyKey != "agk_test-0001" || string(body.Amount) != `"12500"` || !body.Consume ||
		body.AgentProof.HTTPSignature["method"] != "POST" || body.AgentProof.HTTPSignature["path"] != "/mcp?session=abc" ||
		body.Context["productContext"] != "direct_api" {
		t.Fatalf("body %s", sent[0].Body)
	}
}

func TestIdentityAgentVerifyWithoutProofIsAnAnswer(t *testing.T) {
	failed := strings.Replace(testAgentVerification, `"verified_agent"`, `"verification_failed"`, 1)
	failed = strings.Replace(failed, `"proof":{"verifiable":true,"token":"eyJhbGciOiJFUzI1NiJ9.e30.c2ln","alg":"ES256","kid":"kid-es-1"}`, `"proof":{"verifiable":false,"alg":"HS256"}`, 1)
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+failed+`}`)
	})
	result, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{Surface: "api", IdempotencyKey: "order-7f3a-0001"})
	if err != nil {
		t.Fatalf("verification_failed must be an answer, got %v", err)
	}
	if !strings.Contains(string(result), `"verification_failed"`) || strings.Contains(string(result), `"token"`) {
		t.Fatalf("result %s", result)
	}
	var body struct {
		AgentProof json.RawMessage `json:"agentProof"`
	}
	if json.Unmarshal(requests()[0].Body, &body) != nil || string(body.AgentProof) != "{}" {
		t.Fatalf("agentProof %s", body.AgentProof)
	}
}

func TestIdentityAgentVerifyRefusesBeforeSending(t *testing.T) {
	base := func(change func(*IdentityAgentVerifyRequest)) IdentityAgentVerifyRequest {
		request := IdentityAgentVerifyRequest{Surface: "mcp", IdempotencyKey: "agk_test-0002"}
		change(&request)
		return request
	}
	for name, test := range map[string]struct {
		request IdentityAgentVerifyRequest
		message string
	}{
		"surface":          {base(func(r *IdentityAgentVerifyRequest) { r.Surface = "browser" }), "surface must be one of api, mcp"},
		"short key":        {base(func(r *IdentityAgentVerifyRequest) { r.IdempotencyKey = "short" }), "idempotencyKey has an invalid format"},
		"no key":           {base(func(r *IdentityAgentVerifyRequest) { r.IdempotencyKey = "" }), "idempotencyKey is required"},
		"mandate alone":    {base(func(r *IdentityAgentVerifyRequest) { r.MandateID = testAgentMandateID }), "amount is required with mandateId"},
		"amount alone":     {base(func(r *IdentityAgentVerifyRequest) { r.Amount = "100" }), "amount and currency go together"},
		"decimal amount":   {base(func(r *IdentityAgentVerifyRequest) { r.Amount, r.Currency = "12.50", "TRY" }), "canonical string in minor units"},
		"zero amount":      {base(func(r *IdentityAgentVerifyRequest) { r.Amount, r.Currency = "0", "TRY" }), "canonical string in minor units"},
		"lower currency":   {base(func(r *IdentityAgentVerifyRequest) { r.Amount, r.Currency = "125", "try" }), "currency has an invalid format"},
		"mandate not uuid": {base(func(r *IdentityAgentVerifyRequest) { r.MandateID, r.Amount, r.Currency = "not-a-uuid", "1", "TRY" }), "mandateId must be a UUID"},
		"tool name": {base(func(r *IdentityAgentVerifyRequest) {
			r.Context = &IdentityAgentVerifyContext{ToolName: "bad name"}
		}), "context.toolName"},
		"product context": {base(func(r *IdentityAgentVerifyRequest) {
			r.Context = &IdentityAgentVerifyContext{ProductContext: "checkout"}
		}), "context.productContext must be one of"},
		"relative path": {base(func(r *IdentityAgentVerifyRequest) {
			r.AgentProof = &IdentityAgentProof{HTTPSignature: &IdentityAgentHTTPSignature{Method: "POST", Authority: "shop.example.com", Path: "mcp"}}
		}), "must start with"},
		"no method": {base(func(r *IdentityAgentVerifyRequest) {
			r.AgentProof = &IdentityAgentProof{HTTPSignature: &IdentityAgentHTTPSignature{Authority: "shop.example.com", Path: "/mcp"}}
		}), "agentProof.httpSignature.method is required"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.Agents.Verify(context.Background(), test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentErrorsNameTheFieldNotTheValue(t *testing.T) {
	client, recorded := newProductClient(t, 0, nil)
	secret := "sig1=:c2VjcmV0LXNpZ25hdHVyZQ==:"
	signature := testAgentSignature()
	signature.Signature = strings.Repeat(secret, 400)
	_, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		Surface: "mcp", IdempotencyKey: "agk_test-0003", AgentProof: &IdentityAgentProof{HTTPSignature: signature},
	})
	expectLocalError(t, "oversized signature", err, recorded())
	if !strings.Contains(err.Error(), "agentProof.httpSignature.signature") || strings.Contains(err.Error(), secret) {
		t.Fatalf("message %v", err)
	}
	_, err = client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		Surface: "mcp", IdempotencyKey: "agk_test-0004", SubjectRef: " customer-with-space ",
	})
	expectLocalError(t, "spaced subjectRef", err, recorded())
	if !strings.Contains(err.Error(), "subjectRef") || strings.Contains(err.Error(), "customer-with-space") {
		t.Fatalf("message %v", err)
	}
}

func TestIdentityAgentVerifyGatewayErrors(t *testing.T) {
	for status, code := range map[int]string{
		409: IdentityAgentErrorCodeVerifyIdempotencyConflict,
		503: IdentityAgentErrorCodeVerifyVerificationUnavailable,
	} {
		client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
			productJSON(w, status, `{"code":"`+code+`","message":"refused"}`)
		})
		_, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{Surface: "mcp", IdempotencyKey: "agk_test-0005"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != status || apiErr.Code != code {
			t.Fatalf("%d: %v", status, err)
		}
	}
}

func TestIdentityAgentMandateCreateSendsStringLimits(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"code":"identity.agent_mandate.created","data":`+testAgentMandate+`}`)
	})
	request := testAgentMandateRequest()
	request.Limits.MaxCount = 10
	request.Scope = &IdentityAgentMandateScope{ProductContexts: []string{"direct_api"}}
	mandate, err := client.Identity.AgentMandates.Create(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mandate), `"documentVerifiable":false`) || strings.Contains(string(mandate), "documentJws") {
		t.Fatalf("mandate %s", mandate)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].URI != testAgentMandates || sent[0].Key != "" {
		t.Fatalf("request %+v", sent)
	}
	var body struct {
		Subject    map[string]string          `json:"subject"`
		Agent      map[string]string          `json:"agent"`
		Limits     map[string]json.RawMessage `json:"limits"`
		Scope      map[string][]string        `json:"scope"`
		ValidUntil string                     `json:"validUntil"`
	}
	if err = json.Unmarshal(sent[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if string(body.Limits["perTransactionMax"]) != `"50000"` || string(body.Limits["totalMax"]) != `"200000"` ||
		string(body.Limits["maxCount"]) != "10" || body.ValidUntil != "2027-01-08T00:00:00.000Z" ||
		body.Subject["type"] != "account" || body.Subject["id"] != "customer-test-42" || body.Scope["productContexts"][0] != "direct_api" ||
		len(body.Agent) != 1 || body.Agent["issuerId"] != "agent.example" {
		t.Fatalf("body %s", sent[0].Body)
	}
	var view IdentityAgentMandateConfirmationView
	if json.Unmarshal(mandate, &view) != nil || view.Agent.ActorID == nil || *view.Agent.ActorID != "assistant-01" {
		t.Fatalf("a mandate created before the change still shows its actor: %s", mandate)
	}
}

func TestIdentityAgentMandateCreateRefusesActorID(t *testing.T) {
	request := testAgentMandateRequest()
	request.Agent.ActorID = "assistant-01"
	for name, call := range map[string]func(*Client) error{
		"create": func(c *Client) error {
			_, err := c.Identity.AgentMandates.Create(context.Background(), request)
			return err
		},
		"challenge": func(c *Client) error {
			_, err := c.Identity.AgentMandates.CreateConfirmationChallenge(context.Background(), request)
			return err
		},
	} {
		client, recorded := newProductClient(t, 0, nil)
		err := call(client)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), "agent.actorId is not supported: a mandate is granted to the publisher's agent (agent.issuerId)") ||
			strings.Contains(err.Error(), "assistant-01") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentMandateCreateRefusesBeforeSending(t *testing.T) {
	for name, test := range map[string]struct {
		change  func(*IdentityAgentMandateCreateRequest)
		message string
	}{
		"per transaction above total": {func(r *IdentityAgentMandateCreateRequest) { r.Limits.PerTransactionMax = "300000" }, "cannot exceed"},
		"decimal total":               {func(r *IdentityAgentMandateCreateRequest) { r.Limits.TotalMax = "2000.00" }, "limits.totalMax must be a canonical string"},
		"max count":                   {func(r *IdentityAgentMandateCreateRequest) { r.Limits.MaxCount = -1 }, "limits.maxCount"},
		"subject type":                {func(r *IdentityAgentMandateCreateRequest) { r.Subject.Type = "email" }, "subject.type must be account"},
		"no subject id":               {func(r *IdentityAgentMandateCreateRequest) { r.Subject.ID = "" }, "subject.id is required"},
		"product context": {func(r *IdentityAgentMandateCreateRequest) {
			r.Scope = &IdentityAgentMandateScope{ProductContexts: []string{"checkout"}}
		}, "scope.productContexts[0]"},
		"empty recipient": {func(r *IdentityAgentMandateCreateRequest) {
			r.Scope = &IdentityAgentMandateScope{RecipientRefs: []string{"order-1", ""}}
		}, "scope.recipientRefs[1]"},
		"issuer":         {func(r *IdentityAgentMandateCreateRequest) { r.Agent.IssuerID = "bad issuer" }, "agent.issuerId"},
		"no valid until": {func(r *IdentityAgentMandateCreateRequest) { r.ValidUntil = time.Time{} }, "validUntil is required"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request := testAgentMandateRequest()
		test.change(&request)
		_, err := client.Identity.AgentMandates.Create(context.Background(), request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentMandateGetListRevoke(t *testing.T) {
	page := 0
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case r.Method == "GET" && r.URL.Path == testAgentMandates:
			page++
			if page == 1 {
				productJSON(w, 200, `{"success":true,"data":[`+testAgentMandate+`],"pageInfo":{"hasMore":true,"nextCursor":"cur_test_2","totalCount":null}}`)
				return
			}
			productJSON(w, 200, `{"success":true,"data":[],"pageInfo":{"hasMore":false,"nextCursor":null,"totalCount":null}}`)
		case r.Method == "POST":
			productJSON(w, 200, `{"success":true,"data":`+strings.Replace(testAgentMandate, `"active"`, `"revoked"`, 1)+`}`)
		default:
			productJSON(w, 200, `{"success":true,"data":`+testAgentMandate+`}`)
		}
	})
	ctx := context.Background()
	mandates := client.Identity.AgentMandates
	one, err := mandates.Get(ctx, testAgentMandateID)
	if err != nil || !strings.Contains(string(one), testAgentMandateID) {
		t.Fatalf("get %s %v", one, err)
	}
	first, err := mandates.List(ctx, IdentityAgentMandateListFilters{Limit: 1, Status: "active"})
	if err != nil || len(first.Items) != 1 || first.NextCursor != "cur_test_2" || !first.HasMore {
		t.Fatalf("first page %+v %v", first, err)
	}
	second, err := mandates.List(ctx, IdentityAgentMandateListFilters{Limit: 1, Cursor: first.NextCursor})
	if err != nil || second.HasMore || len(second.Items) != 0 {
		t.Fatalf("second page %+v %v", second, err)
	}
	revoked, err := mandates.Revoke(ctx, testAgentMandateID, "user_request")
	if err != nil || !strings.Contains(string(revoked), `"revoked"`) {
		t.Fatalf("revoke %s %v", revoked, err)
	}
	if _, err = mandates.Revoke(ctx, testAgentMandateID, ""); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	want := []string{
		testAgentMandates + "/" + testAgentMandateID,
		testAgentMandates + "?limit=1&status=active",
		testAgentMandates + "?cursor=cur_test_2&limit=1",
		testAgentMandates + "/" + testAgentMandateID + "/revoke",
		testAgentMandates + "/" + testAgentMandateID + "/revoke",
	}
	if len(sent) != len(want) {
		t.Fatalf("%d requests", len(sent))
	}
	for i, uri := range want {
		if sent[i].URI != uri {
			t.Errorf("request %d: %s, want %s", i, sent[i].URI, uri)
		}
	}
	if string(sent[3].Body) != `{"reason":"user_request"}` || string(sent[4].Body) != `{}` {
		t.Fatalf("revoke bodies %s %s", sent[3].Body, sent[4].Body)
	}
	for name, call := range map[string]func() error{
		"get id": func() error { _, err := mandates.Get(ctx, "42"); return err },
		"limit":  func() error { _, err := mandates.List(ctx, IdentityAgentMandateListFilters{Limit: 101}); return err },
		"status": func() error {
			_, err := mandates.List(ctx, IdentityAgentMandateListFilters{Status: "deleted"})
			return err
		},
		"long reason": func() error { _, err := mandates.Revoke(ctx, testAgentMandateID, strings.Repeat("r", 257)); return err },
		"revoke id":   func() error { _, err := mandates.Revoke(ctx, "not-a-uuid", ""); return err },
		"long cursor": func() error {
			_, err := mandates.List(ctx, IdentityAgentMandateListFilters{Cursor: strings.Repeat("c", 513)})
			return err
		},
		"negative cap": func() error { _, err := mandates.List(ctx, IdentityAgentMandateListFilters{Limit: -1}); return err },
	} {
		if err := call(); !errors.Is(err, ErrConfiguration) {
			t.Errorf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
	if len(requests()) != len(want) {
		t.Fatal("a refused call was sent")
	}
}

func TestIdentityAgentMandateNotFoundIsAnAPIError(t *testing.T) {
	client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":false,"code":"identity.agent_mandate.not_found","message":"Agent mandate not found.","meta":{"statusCode":404}}`)
	})
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"get":    func() error { _, err := client.Identity.AgentMandates.Get(ctx, testAgentMandateID); return err },
		"revoke": func() error { _, err := client.Identity.AgentMandates.Revoke(ctx, testAgentMandateID, ""); return err },
		"list": func() error {
			_, err := client.Identity.AgentMandates.List(ctx, IdentityAgentMandateListFilters{})
			return err
		},
	} {
		var apiErr *APIError
		if err := call(); !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeMandateNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentVerifyReserveActionAndScopeContext(t *testing.T) {
	reservation := `{"requested":true,"performed":true,"outcome":"allowed","reservationId":"` + testAgentReservationID +
		`","expiresAt":"2026-12-08T10:05:00.000Z","reservationStatus":"reserved","replayed":false,"status":"active","availableTotal":"187500"}`
	answer := strings.Replace(testAgentVerification, `"proof":`, `"mandateReservation":`+reservation+`,"proof":`, 1)
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+answer+`}`)
	})
	reserve, lookback := true, 0
	result, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		AgentProof: &IdentityAgentProof{HTTPSignature: testAgentSignature()}, Surface: "mcp", IdempotencyKey: "agk_test-0101",
		MandateID: testAgentMandateID, Amount: "12500", Currency: "TRY", SubjectRef: "customer-test-42",
		Reserve: &reserve, ReserveTTLSeconds: 120, Action: "transfer.fast", ArgumentsDigest: testAgentDigest,
		Context: &IdentityAgentVerifyContext{ToolName: "create_transfer", RecipientRef: "TR000000000000000000000001",
			AccountRef: "account-001", InstrumentRef: "card-001", InstitutionRef: "institution-001", LookbackDays: &lookback},
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		MandateReservation *IdentityAgentMandateReservation `json:"mandateReservation"`
	}
	if json.Unmarshal(result, &decoded) != nil || decoded.MandateReservation == nil ||
		decoded.MandateReservation.ReservationID != testAgentReservationID || decoded.MandateReservation.AvailableTotal != "187500" {
		t.Fatalf("result %s", result)
	}
	var body map[string]json.RawMessage
	if err = json.Unmarshal(requests()[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if string(body["reserve"]) != "true" || string(body["reserveTtlSeconds"]) != "120" || string(body["action"]) != `"transfer.fast"` ||
		string(body["argumentsDigest"]) != `"`+testAgentDigest+`"` || body["consume"] != nil {
		t.Fatalf("body %s", requests()[0].Body)
	}
	var sentContext map[string]any
	if json.Unmarshal(body["context"], &sentContext) != nil || sentContext["accountRef"] != "account-001" || sentContext["instrumentRef"] != "card-001" ||
		sentContext["institutionRef"] != "institution-001" || sentContext["lookbackDays"] != float64(0) {
		t.Fatalf("context %s", body["context"])
	}
	var old struct {
		MandateReservation *IdentityAgentMandateReservation `json:"mandateReservation"`
	}
	if json.Unmarshal([]byte(testAgentVerification), &old) != nil || old.MandateReservation != nil {
		t.Fatal("an answer without mandateReservation must still decode")
	}
}

func TestIdentityAgentVerifyActionWithoutAmount(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+testAgentVerification+`}`)
	})
	if _, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		Surface: "api", IdempotencyKey: "agk_test-0102", MandateID: testAgentMandateID, Action: "account.balance_read",
	}); err != nil {
		t.Fatal(err)
	}
	if body := string(requests()[0].Body); strings.Contains(body, `"amount"`) || !strings.Contains(body, `"action":"account.balance_read"`) {
		t.Fatalf("body %s", body)
	}
}

func TestIdentityAgentVerifyRefusesBadReserveAndScopeFields(t *testing.T) {
	yes, no, negative, tooFar := true, false, -1, 3661
	base := func(change func(*IdentityAgentVerifyRequest)) IdentityAgentVerifyRequest {
		request := IdentityAgentVerifyRequest{Surface: "mcp", IdempotencyKey: "agk_test-0103"}
		change(&request)
		return request
	}
	for name, test := range map[string]struct {
		request IdentityAgentVerifyRequest
		message string
	}{
		"reserve with consume": {base(func(r *IdentityAgentVerifyRequest) { r.Reserve, r.Consume = &yes, &yes }), "reserve and consume cannot both be true"},
		"ttl without reserve":  {base(func(r *IdentityAgentVerifyRequest) { r.ReserveTTLSeconds = 60 }), "reserveTtlSeconds is accepted only with reserve"},
		"ttl with reserve false": {base(func(r *IdentityAgentVerifyRequest) { r.Reserve, r.ReserveTTLSeconds = &no, 60 }),
			"reserveTtlSeconds is accepted only with reserve"},
		"ttl too short":      {base(func(r *IdentityAgentVerifyRequest) { r.Reserve, r.ReserveTTLSeconds = &yes, 9 }), "reserveTtlSeconds must be an integer from 10 to 900"},
		"ttl too long":       {base(func(r *IdentityAgentVerifyRequest) { r.Reserve, r.ReserveTTLSeconds = &yes, 901 }), "reserveTtlSeconds must be an integer from 10 to 900"},
		"action upper case":  {base(func(r *IdentityAgentVerifyRequest) { r.Action = "Transfer.Fast" }), "action has an invalid format"},
		"action no family":   {base(func(r *IdentityAgentVerifyRequest) { r.Action = "transfer" }), "action has an invalid format"},
		"digest upper case":  {base(func(r *IdentityAgentVerifyRequest) { r.ArgumentsDigest = strings.ToUpper(testAgentDigest) }), "argumentsDigest has an invalid format"},
		"digest short":       {base(func(r *IdentityAgentVerifyRequest) { r.ArgumentsDigest = "sha256:abc" }), "argumentsDigest has an invalid format"},
		"mandate no action":  {base(func(r *IdentityAgentVerifyRequest) { r.MandateID = testAgentMandateID }), "amount is required with mandateId"},
		"amount no currency": {base(func(r *IdentityAgentVerifyRequest) { r.Action, r.Amount = "transfer.fast", "100" }), "amount and currency go together"},
		"lookback negative": {base(func(r *IdentityAgentVerifyRequest) { r.Context = &IdentityAgentVerifyContext{LookbackDays: &negative} }),
			"context.lookbackDays must be an integer from 0 to 3660"},
		"lookback too far": {base(func(r *IdentityAgentVerifyRequest) { r.Context = &IdentityAgentVerifyContext{LookbackDays: &tooFar} }),
			"context.lookbackDays"},
		"spaced account": {base(func(r *IdentityAgentVerifyRequest) {
			r.Context = &IdentityAgentVerifyContext{AccountRef: " account-001"}
		}),
			"context.accountRef has an invalid format"},
		"long instrument": {base(func(r *IdentityAgentVerifyRequest) {
			r.Context = &IdentityAgentVerifyContext{InstrumentRef: strings.Repeat("i", 257)}
		}), "context.instrumentRef is longer than 256"},
		"spaced institution": {base(func(r *IdentityAgentVerifyRequest) {
			r.Context = &IdentityAgentVerifyContext{InstitutionRef: "institution-001 "}
		}), "context.institutionRef"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.Agents.Verify(context.Background(), test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
	client, recorded := newProductClient(t, 0, nil)
	_, err := client.Identity.Agents.Verify(context.Background(), base(func(r *IdentityAgentVerifyRequest) {
		r.Context = &IdentityAgentVerifyContext{AccountRef: " TR000000000000000000000001"}
	}))
	expectLocalError(t, "account value", err, recorded())
	if strings.Contains(err.Error(), "TR000000000000000000000001") {
		t.Fatalf("message names the value: %v", err)
	}
	for name, action := range map[string]string{"catalog": "transfer.fast", "unknown family": "treasury.sweep", "custom": "custom:loyalty-boost.v2"} {
		client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
			productJSON(w, 200, `{"success":true,"data":`+testAgentVerification+`}`)
		})
		if _, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
			Surface: "api", IdempotencyKey: "agk_test-0104", Action: action, Reserve: &yes, ReserveTTLSeconds: 10,
		}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentCommitAndReleaseReservation(t *testing.T) {
	step := func(outcome string, applied bool, state string) string {
		return `{"mandateId":"` + testAgentMandateID + `","reservationId":"` + testAgentReservationID + `","outcome":"` + outcome +
			`","applied":` + map[bool]string{true: "true", false: "false"}[applied] + `,"replayed":false,"reservationStatus":"` + state +
			`","status":"active","consumedTotal":"12500","consumedCount":1,"availableTotal":"187500"}`
	}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/commit") {
			productJSON(w, 200, `{"success":true,"code":"identity.agent_mandate.reservation_committed","data":`+step("committed", true, "committed")+`}`)
			return
		}
		productJSON(w, 200, `{"success":true,"code":"identity.agent_mandate.release_rejected","data":`+step("reservation_committed", false, "committed")+`}`)
	})
	ctx := context.Background()
	committed, err := client.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{
		Amount: "12500", ArgumentsDigest: testAgentDigest, IdempotencyKey: "commit-test-0001",
	})
	if err != nil {
		t.Fatal(err)
	}
	var answer IdentityAgentReservationStep
	if json.Unmarshal(committed, &answer) != nil || !answer.Applied || answer.Outcome != "committed" || answer.ConsumedTotal != "12500" {
		t.Fatalf("commit %s", committed)
	}
	released, err := client.Identity.Agents.ReleaseReservation(ctx, " "+testAgentReservationID+" ", IdentityAgentReleaseReservationRequest{IdempotencyKey: "release-test-0001"})
	if err != nil {
		t.Fatalf("a refused release is an answer: %v", err)
	}
	if json.Unmarshal(released, &answer) != nil || answer.Applied || answer.Outcome != "reservation_committed" {
		t.Fatalf("release %s", released)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/identity/agents/reservations/"+testAgentReservationID+"/commit" ||
		sent[1].URI != "/api/v1/identity/agents/reservations/"+testAgentReservationID+"/release" || sent[0].Key != "" {
		t.Fatalf("requests %+v", sent)
	}
	if !sameJSON(sent[0].Body, `{"amount":"12500","argumentsDigest":"`+testAgentDigest+`","idempotencyKey":"commit-test-0001"}`) ||
		!sameJSON(sent[1].Body, `{"idempotencyKey":"release-test-0001"}`) {
		t.Fatalf("bodies %s %s", sent[0].Body, sent[1].Body)
	}
	if _, err = client.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{IdempotencyKey: "commit-test-0002"}); err != nil {
		t.Fatal(err)
	}
	if body := string(requests()[2].Body); body != `{"idempotencyKey":"commit-test-0002"}` {
		t.Fatalf("commit without amount %s", body)
	}
	agents := client.Identity.Agents
	for name, call := range map[string]func() error{
		"commit id": func() error {
			_, err := agents.CommitReservation(ctx, "not-a-uuid", IdentityAgentCommitReservationRequest{IdempotencyKey: "commit-test-0003"})
			return err
		},
		"release id": func() error {
			_, err := agents.ReleaseReservation(ctx, "", IdentityAgentReleaseReservationRequest{IdempotencyKey: "release-test-0003"})
			return err
		},
		"commit key": func() error {
			_, err := agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{IdempotencyKey: "short"})
			return err
		},
		"release no key": func() error {
			_, err := agents.ReleaseReservation(ctx, testAgentReservationID, IdentityAgentReleaseReservationRequest{})
			return err
		},
		"decimal amount": func() error {
			_, err := agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{Amount: "125.00", IdempotencyKey: "commit-test-0004"})
			return err
		},
		"zero amount": func() error {
			_, err := agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{Amount: "0", IdempotencyKey: "commit-test-0005"})
			return err
		},
		"bad digest": func() error {
			_, err := agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{ArgumentsDigest: "md5:00", IdempotencyKey: "commit-test-0006"})
			return err
		},
	} {
		if err := call(); !errors.Is(err, ErrConfiguration) {
			t.Errorf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
	if len(requests()) != 3 {
		t.Fatal("a refused call was sent")
	}
}

func TestIdentityAgentReservationNotFoundIsAnAPIError(t *testing.T) {
	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"http 404":          {404, `{"success":false,"code":"identity.agent_mandate.reservation_not_found","message":"Agent mandate reservation not found."}`},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_mandate.reservation_not_found","meta":{"statusCode":404}}`},
	} {
		client, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		ctx := context.Background()
		for call, run := range map[string]func() error{
			"commit": func() error {
				_, err := client.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{IdempotencyKey: "commit-test-0007"})
				return err
			},
			"release": func() error {
				_, err := client.Identity.Agents.ReleaseReservation(ctx, testAgentReservationID, IdentityAgentReleaseReservationRequest{IdempotencyKey: "release-test-0007"})
				return err
			},
		} {
			var apiErr *APIError
			if err := run(); !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeReservationNotFound {
				t.Errorf("%s %s: %v", name, call, err)
			}
		}
	}
}

func testAgentScopedMandateRequest() IdentityAgentMandateCreateRequest {
	yes, no := true, false
	request := testAgentMandateRequest()
	request.Actions = []IdentityAgentMandateAction{
		{Code: "transfer.fast", Limits: &IdentityAgentMandateActionLimits{PerTransactionMax: "25000", TotalMax: "100000", MaxCount: 20,
			AllowList: &IdentityAgentActionAllowList{RecipientRefs: []string{"TR000000000000000000000001"}}}, RequiresConfirmation: &yes},
		{Code: "account.transactions_read", Limits: &IdentityAgentMandateActionLimits{
			DataScope: &IdentityAgentActionDataScope{AccountRefs: []string{"account-001"}, LookbackDays: 90}}},
		{Code: "custom:loyalty-boost", Attributes: &IdentityAgentActionAttributes{Nature: "setting_change", LimitForms: []string{"count"},
			Risk: "low", Reversible: &no}},
	}
	request.Tools = []string{"create_transfer", "read_transactions"}
	request.Audience = "mcp.example.com"
	request.Velocity = []IdentityAgentMandateVelocity{{WindowSeconds: 86400, MaxAmount: "100000", MaxCount: 10}, {WindowSeconds: 3600, MaxCount: 3}}
	request.ConfirmationAbove = "0"
	return request
}

func TestIdentityAgentMandateCreateSendsActionScope(t *testing.T) {
	view := strings.TrimSuffix(testAgentMandate, "}") + `,"actions":[{"code":"transfer.fast","limits":{"perTransactionMax":"25000","totalMax":"100000",` +
		`"maxCount":20,"allowList":{"recipientHashes":["h_r1"]}},"requiresConfirmation":true}],"tools":["create_transfer"],` +
		`"audience":"mcp.example.com","velocity":[{"windowSeconds":86400,"maxAmount":"100000"}],"confirmationAbove":"0",` +
		`"actionCatalogVersion":1,"actionUsage":{"transfer.fast":{"consumedTotal":"12500","consumedCount":1}}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+view+`}`)
	})
	mandate, err := client.Identity.AgentMandates.Create(context.Background(), testAgentScopedMandateRequest())
	if err != nil {
		t.Fatal(err)
	}
	var scope IdentityAgentMandateScopeView
	if err = json.Unmarshal(mandate, &scope); err != nil {
		t.Fatal(err)
	}
	if len(scope.Actions) != 1 || scope.Actions[0].Limits.AllowList.RecipientHashes[0] != "h_r1" || scope.ConfirmationAbove != "0" ||
		scope.ActionCatalogVersion != 1 || scope.ActionUsage["transfer.fast"].ConsumedTotal != "12500" || scope.Velocity[0].MaxAmount != "100000" {
		t.Fatalf("view %+v", scope)
	}
	var old IdentityAgentMandateScopeView
	if err = json.Unmarshal([]byte(testAgentMandate), &old); err != nil || old.Actions != nil || old.ActionUsage != nil || old.ConfirmationAbove != "" {
		t.Fatalf("an old mandate must still decode: %+v %v", old, err)
	}
	var body struct {
		Actions           []map[string]json.RawMessage `json:"actions"`
		Tools             []string                     `json:"tools"`
		Audience          string                       `json:"audience"`
		Velocity          []map[string]json.RawMessage `json:"velocity"`
		ConfirmationAbove json.RawMessage              `json:"confirmationAbove"`
	}
	if err = json.Unmarshal(requests()[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Actions) != 3 || string(body.Actions[0]["limits"]) != `{"allowList":{"recipientRefs":["TR000000000000000000000001"]},"maxCount":20,"perTransactionMax":"25000","totalMax":"100000"}` ||
		string(body.Actions[0]["requiresConfirmation"]) != "true" ||
		string(body.Actions[1]["limits"]) != `{"dataScope":{"accountRefs":["account-001"],"lookbackDays":90}}` ||
		string(body.Actions[2]["attributes"]) != `{"limitForms":["count"],"nature":"setting_change","reversible":false,"risk":"low"}` ||
		len(body.Tools) != 2 || body.Audience != "mcp.example.com" || string(body.ConfirmationAbove) != `"0"` ||
		string(body.Velocity[0]["maxAmount"]) != `"100000"` || string(body.Velocity[1]["windowSeconds"]) != "3600" || body.Velocity[1]["maxAmount"] != nil {
		t.Fatalf("body %s", requests()[0].Body)
	}
}

func TestIdentityAgentMandateCreateRefusesBadActionScope(t *testing.T) {
	for name, test := range map[string]struct {
		change  func(*IdentityAgentMandateCreateRequest)
		message string
	}{
		"empty actions":    {func(r *IdentityAgentMandateCreateRequest) { r.Actions = []IdentityAgentMandateAction{} }, "actions must be a list of 1 to 50"},
		"too many actions": {func(r *IdentityAgentMandateCreateRequest) { r.Actions = make([]IdentityAgentMandateAction, 51) }, "actions must be a list of 1 to 50"},
		"action code":      {func(r *IdentityAgentMandateCreateRequest) { r.Actions[0].Code = "Transfer" }, "actions[0].code has an invalid format"},
		"no action code":   {func(r *IdentityAgentMandateCreateRequest) { r.Actions[1].Code = "" }, "actions[1].code is required"},
		"duplicate code":   {func(r *IdentityAgentMandateCreateRequest) { r.Actions[1].Code = "transfer.fast" }, "actions[1].code is given twice"},
		"nature":           {func(r *IdentityAgentMandateCreateRequest) { r.Actions[2].Attributes.Nature = "payment" }, "actions[2].attributes.nature must be one of"},
		"limit form":       {func(r *IdentityAgentMandateCreateRequest) { r.Actions[2].Attributes.LimitForms = []string{"time"} }, "actions[2].attributes.limitForms[0]"},
		"no limit forms":   {func(r *IdentityAgentMandateCreateRequest) { r.Actions[2].Attributes.LimitForms = []string{} }, "actions[2].attributes.limitForms must be a list of 1 to 4"},
		"risk":             {func(r *IdentityAgentMandateCreateRequest) { r.Actions[2].Attributes.Risk = "critical" }, "actions[2].attributes.risk"},
		"decimal per transaction": {func(r *IdentityAgentMandateCreateRequest) { r.Actions[0].Limits.PerTransactionMax = "250.00" },
			"actions[0].limits.perTransactionMax must be a canonical string"},
		"per transaction above total": {func(r *IdentityAgentMandateCreateRequest) { r.Actions[0].Limits.PerTransactionMax = "200000" },
			"actions[0].limits.perTransactionMax cannot exceed"},
		"action max count": {func(r *IdentityAgentMandateCreateRequest) { r.Actions[0].Limits.MaxCount = 1000001 }, "actions[0].limits.maxCount"},
		"empty data scope": {func(r *IdentityAgentMandateCreateRequest) {
			r.Actions[1].Limits.DataScope = &IdentityAgentActionDataScope{}
		},
			"actions[1].limits.dataScope needs accountRefs or lookbackDays"},
		"lookback zero is none": {func(r *IdentityAgentMandateCreateRequest) {
			r.Actions[1].Limits.DataScope = &IdentityAgentActionDataScope{LookbackDays: 3661}
		}, "actions[1].limits.dataScope.lookbackDays must be an integer from 1 to 3660"},
		"empty account refs": {func(r *IdentityAgentMandateCreateRequest) { r.Actions[1].Limits.DataScope.AccountRefs = []string{} },
			"actions[1].limits.dataScope.accountRefs must be a list of 1 to 50"},
		"empty allow list": {func(r *IdentityAgentMandateCreateRequest) {
			r.Actions[0].Limits.AllowList = &IdentityAgentActionAllowList{}
		},
			"actions[0].limits.allowList needs"},
		"spaced institution": {func(r *IdentityAgentMandateCreateRequest) {
			r.Actions[0].Limits.AllowList.InstitutionRefs = []string{"institution-001 "}
		}, "actions[0].limits.allowList.institutionRefs[0]"},
		"too many instruments": {func(r *IdentityAgentMandateCreateRequest) {
			r.Actions[0].Limits.AllowList.InstrumentRefs = slices.Repeat([]string{"card-001"}, 51)
		}, "actions[0].limits.allowList.instrumentRefs must be a list of 1 to 50"},
		"empty tools":       {func(r *IdentityAgentMandateCreateRequest) { r.Tools = []string{} }, "tools must be a list of 1 to 50"},
		"tool name":         {func(r *IdentityAgentMandateCreateRequest) { r.Tools = []string{"bad tool"} }, "tools[0] has an invalid format"},
		"long audience":     {func(r *IdentityAgentMandateCreateRequest) { r.Audience = strings.Repeat("a", 261) }, "audience is longer than 260"},
		"empty velocity":    {func(r *IdentityAgentMandateCreateRequest) { r.Velocity = []IdentityAgentMandateVelocity{} }, "velocity must be a list of 1 to 5"},
		"too much velocity": {func(r *IdentityAgentMandateCreateRequest) { r.Velocity = make([]IdentityAgentMandateVelocity, 6) }, "velocity must be a list of 1 to 5"},
		"short window":      {func(r *IdentityAgentMandateCreateRequest) { r.Velocity[0].WindowSeconds = 59 }, "velocity[0].windowSeconds must be an integer from 60 to 2678400"},
		"long window":       {func(r *IdentityAgentMandateCreateRequest) { r.Velocity[0].WindowSeconds = 2678401 }, "velocity[0].windowSeconds"},
		"same window":       {func(r *IdentityAgentMandateCreateRequest) { r.Velocity[1].WindowSeconds = 86400 }, "velocity[1].windowSeconds is given twice"},
		"empty window rule": {func(r *IdentityAgentMandateCreateRequest) { r.Velocity[1].MaxCount = 0 }, "velocity[1] needs maxAmount or maxCount"},
		"velocity amount":   {func(r *IdentityAgentMandateCreateRequest) { r.Velocity[0].MaxAmount = "0" }, "velocity[0].maxAmount must be a canonical string"},
		"negative confirmation": {func(r *IdentityAgentMandateCreateRequest) { r.ConfirmationAbove = "-1" },
			"confirmationAbove must be a non-negative canonical string"},
		"decimal confirmation": {func(r *IdentityAgentMandateCreateRequest) { r.ConfirmationAbove = "100.5" }, "confirmationAbove"},
		"leading zero":         {func(r *IdentityAgentMandateCreateRequest) { r.ConfirmationAbove = "007" }, "confirmationAbove"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request := testAgentScopedMandateRequest()
		test.change(&request)
		_, err := client.Identity.AgentMandates.Create(context.Background(), request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

const (
	testAgentKeyID          = "5d6e7f80-91a2-4b3c-8d4e-5f60718293a4"
	testAgentChallengeID    = "9a8b7c6d-5e4f-4a3b-9c2d-1e0f2a3b4c5d"
	testAgentVerificationID = "agv_0123456789abcdef0123456789abcdef"
	testAgentKeys           = "/api/v1/identity/agent-confirmation-keys"
	testAgentChallenge      = `{"challengeId":"` + testAgentChallengeID + `","challenge":"Y2hhbGxlbmdlLXRlc3Q","purpose":"mandate_create","expiresAt":"2026-12-08T10:05:00.000Z"}`
	testAgentKey            = `{"id":"` + testAgentKeyID + `","status":"active","subject":{"type":"account","hash":"h_0f0f0f"},"credentialIdHash":"h_c1",` +
		`"algorithm":"ES256","rpId":"shop.example.com","createdBy":"api_key","createdAt":"2026-12-08T10:00:00.000Z","lastUsedAt":null,"revokedAt":null}`
	testAgentConfirmationJSON = `{"authenticatorData":"AAAAAAAAAAAAAAAAAAAA","challengeId":"` + testAgentChallengeID + `","clientDataJSON":"eyJ0eXBlIjoid2ViYXV0aG4uZ2V0In0",` +
		`"credentialId":"Y3JlZC10ZXN0LTAx","signature":"c2lnbmF0dXJlLXRlc3Q","type":"webauthn"}`
)

func testAgentConfirmation() *IdentityAgentConfirmation {
	return &IdentityAgentConfirmation{
		ChallengeID: testAgentChallengeID, CredentialID: "Y3JlZC10ZXN0LTAx", ClientDataJSON: "eyJ0eXBlIjoid2ViYXV0aG4uZ2V0In0",
		AuthenticatorData: "AAAAAAAAAAAAAAAAAAAA", Signature: "c2lnbmF0dXJlLXRlc3Q",
	}
}

func testAgentKeyRequest() IdentityAgentConfirmationKeyRegisterRequest {
	return IdentityAgentConfirmationKeyRegisterRequest{
		Subject: IdentityAgentMandateSubject{Type: "account", ID: "customer-test-42"}, CredentialID: "Y3JlZC10ZXN0LTAx",
		PublicKey: IdentityAgentConfirmationPublicKey{Kty: "EC", Crv: "P-256", X: "eC1jb29yZGluYXRlLXRlc3Q", Y: "eS1jb29yZGluYXRlLXRlc3Q"},
		Algorithm: "ES256", RPID: "shop.example.com",
	}
}

func TestIdentityAgentContentDigestVectors(t *testing.T) {
	for body, want := range map[string]string{
		"":                  "sha-256=:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=:",
		`{"hello":"world"}`: "sha-256=:k6I5cakU5erL8KjSUVTNownDwccvu5kU1Hxg88toFYg=:",
	} {
		if got := ContentDigest(body); got != want {
			t.Errorf("string %q: %s", body, got)
		}
		if got := ContentDigest([]byte(body)); got != want {
			t.Errorf("bytes %q: %s", body, got)
		}
		if !identityAgentBodyDigest.MatchString(want) {
			t.Errorf("pattern %s", want)
		}
	}
	if ContentDigest(`{"name":"çay"}`) != ContentDigest([]byte(`{"name":"çay"}`)) {
		t.Fatal("a string is hashed as its UTF-8 bytes")
	}
}

func TestIdentityAgentVerifySendsContentAndBodyDigest(t *testing.T) {
	answer := strings.TrimSuffix(testAgentVerification, "}") +
		`,"bodyBound":true,"bodyDigestAlgorithm":"sha-256","recommendation":{"decision":"allow","reasonCodes":[],"policy":"observe","policyVersion":2,` +
		`"wouldDecide":"deny","wouldDecideReasonCodes":["mandate_not_provided"]}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+answer+`}`)
	})
	digest := ContentDigest(`{"amount":"12500"}`)
	signature := testAgentSignature()
	signature.ContentDigest, signature.BodyDigest = digest, digest
	result, err := client.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
		AgentProof: &IdentityAgentProof{HTTPSignature: signature}, Surface: "api", IdempotencyKey: "agk_test-0201",
	})
	if err != nil {
		t.Fatal(err)
	}
	var view IdentityAgentVerifyResultView
	if json.Unmarshal(result, &view) != nil || !view.BodyBound || view.BodyDigestAlgorithm != "sha-256" || view.Recommendation == nil ||
		view.Recommendation.Decision != "allow" || view.Recommendation.WouldDecide != "deny" || view.Recommendation.PolicyVersion != 2 {
		t.Fatalf("view %+v", view)
	}
	var body struct {
		AgentProof struct {
			HTTPSignature map[string]string `json:"httpSignature"`
		} `json:"agentProof"`
	}
	if err = json.Unmarshal(requests()[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.AgentProof.HTTPSignature["contentDigest"] != digest || body.AgentProof.HTTPSignature["bodyDigest"] != digest {
		t.Fatalf("signature %v", body.AgentProof.HTTPSignature)
	}
	for name, test := range map[string]struct {
		change  func(*IdentityAgentHTTPSignature)
		message string
	}{
		"md5":         {func(s *IdentityAgentHTTPSignature) { s.BodyDigest = "md5=:AAAA:" }, "agentProof.httpSignature.bodyDigest has an invalid format"},
		"space":       {func(s *IdentityAgentHTTPSignature) { s.BodyDigest = "sha-256=:a b:" }, "agentProof.httpSignature.bodyDigest has an invalid format"},
		"long body":   {func(s *IdentityAgentHTTPSignature) { s.BodyDigest = "sha-512=:" + strings.Repeat("A", 160) + ":" }, "bodyDigest is longer than 160"},
		"long header": {func(s *IdentityAgentHTTPSignature) { s.ContentDigest = strings.Repeat("a", 8193) }, "contentDigest is longer than 8192"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		signature := testAgentSignature()
		test.change(signature)
		_, err := local.Identity.Agents.Verify(context.Background(), IdentityAgentVerifyRequest{
			AgentProof: &IdentityAgentProof{HTTPSignature: signature}, Surface: "api", IdempotencyKey: "agk_test-0202",
		})
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentCommitWithConfirmation(t *testing.T) {
	step := `{"mandateId":"` + testAgentMandateID + `","reservationId":"` + testAgentReservationID + `","outcome":"confirmation_invalid","applied":false,` +
		`"replayed":false,"reservationStatus":"reserved","status":"active","consumedTotal":"0","consumedCount":0,"availableTotal":"187500",` +
		`"confirmationRequired":true,"confirmationReason":"challenge_expired"}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+step+`}`)
	})
	ctx := context.Background()
	result, err := client.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{
		IdempotencyKey: "commit-test-0101", Confirmation: testAgentConfirmation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var answer IdentityAgentReservationStep
	if json.Unmarshal(result, &answer) != nil || answer.Applied || answer.Outcome != "confirmation_invalid" || !answer.ConfirmationRequired ||
		answer.ConfirmationReason != "challenge_expired" {
		t.Fatalf("answer %s", result)
	}
	if body := string(requests()[0].Body); !sameJSON([]byte(body), `{"confirmation":`+testAgentConfirmationJSON+`,"idempotencyKey":"commit-test-0101"}`) {
		t.Fatalf("body %s", body)
	}
	for name, test := range map[string]struct {
		change  func(*IdentityAgentConfirmation)
		message string
	}{
		"type":         {func(c *IdentityAgentConfirmation) { c.Type = "passkey" }, "confirmation.type must be webauthn"},
		"challenge":    {func(c *IdentityAgentConfirmation) { c.ChallengeID = "challenge-1" }, "confirmation.challengeId must be a UUID"},
		"padding":      {func(c *IdentityAgentConfirmation) { c.CredentialID = "Y3JlZA==" }, "confirmation.credentialId has an invalid format"},
		"client data":  {func(c *IdentityAgentConfirmation) { c.ClientDataJSON = strings.Repeat("a", 4097) }, "confirmation.clientDataJSON is longer than 4096"},
		"auth data":    {func(c *IdentityAgentConfirmation) { c.AuthenticatorData = strings.Repeat("a", 2049) }, "confirmation.authenticatorData is longer than 2048"},
		"signature":    {func(c *IdentityAgentConfirmation) { c.Signature = strings.Repeat("a", 1025) }, "confirmation.signature is longer than 1024"},
		"no signature": {func(c *IdentityAgentConfirmation) { c.Signature = "" }, "confirmation.signature is required"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		confirmation := testAgentConfirmation()
		test.change(confirmation)
		_, err := local.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{
			IdempotencyKey: "commit-test-0102", Confirmation: confirmation,
		})
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentReservationConfirmationChallenge(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+strings.Replace(testAgentChallenge, "mandate_create", "reservation_commit", 1)+`}`)
	})
	ctx := context.Background()
	result, err := client.Identity.Agents.CreateReservationConfirmationChallenge(ctx, " "+testAgentReservationID+" ")
	if err != nil {
		t.Fatal(err)
	}
	var challenge IdentityAgentConfirmationChallenge
	if json.Unmarshal(result, &challenge) != nil || challenge.ChallengeID != testAgentChallengeID || challenge.Purpose != "reservation_commit" {
		t.Fatalf("challenge %s", result)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/identity/agents/reservations/"+testAgentReservationID+"/confirmation-challenge" {
		t.Fatalf("requests %+v", sent)
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.Agents.CreateReservationConfirmationChallenge(ctx, "reservation-1")
	expectLocalError(t, "reservation id", err, recorded())
	for name, reply := range map[string]struct {
		status int
		body   string
		want   int
		code   string
	}{
		"not open": {409, `{"code":"identity.agent_mandate.reservation_not_open","message":"Reservation is not open."}`, 409,
			IdentityAgentErrorCodeReservationNotOpen},
		"http 404": {404, `{"success":false,"code":"identity.agent_mandate.reservation_not_found"}`, 404, IdentityAgentErrorCodeReservationNotFound},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_mandate.reservation_not_found","meta":{"statusCode":404}}`, 404,
			IdentityAgentErrorCodeReservationNotFound},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		_, err := refusing.Identity.Agents.CreateReservationConfirmationChallenge(ctx, testAgentReservationID)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != reply.want || apiErr.Code != reply.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentMandateConfirmationChallengeAndConfirmedCreate(t *testing.T) {
	confirmed := strings.TrimSuffix(testAgentMandate, "}") +
		`,"userConfirmation":{"method":"passkey","confirmed":true,"confirmedAt":"2026-12-08T10:01:00.000Z","credentialIdHash":"h_c1"}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/confirmation-challenges") {
			productJSON(w, 200, `{"success":true,"data":`+testAgentChallenge+`}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":`+confirmed+`}`)
	})
	ctx := context.Background()
	request := testAgentScopedMandateRequest()
	if _, err := client.Identity.AgentMandates.CreateConfirmationChallenge(ctx, request); err != nil {
		t.Fatal(err)
	}
	request.Confirmation = testAgentConfirmation()
	created, err := client.Identity.AgentMandates.Create(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	var view IdentityAgentMandateConfirmationView
	if json.Unmarshal(created, &view) != nil || !view.UserConfirmation.Confirmed || view.UserConfirmation.Method != "passkey" ||
		view.Subject.Hash == nil || view.SubjectErasedAt != "" {
		t.Fatalf("view %+v", view)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].Method != "POST" || sent[0].URI != testAgentMandates+"/confirmation-challenges" || sent[1].URI != testAgentMandates {
		t.Fatalf("requests %+v", sent)
	}
	var challengeBody, createBody map[string]json.RawMessage
	if json.Unmarshal(sent[0].Body, &challengeBody) != nil || json.Unmarshal(sent[1].Body, &createBody) != nil {
		t.Fatal("bodies")
	}
	if string(createBody["confirmation"]) != testAgentConfirmationJSON {
		t.Fatalf("confirmation %s", createBody["confirmation"])
	}
	delete(createBody, "confirmation")
	again, _ := json.Marshal(createBody)
	if !sameJSON(again, string(sent[0].Body)) {
		t.Fatalf("the challenge body differs from the create body:\n%s\n%s", sent[0].Body, again)
	}
	if _, err = client.Identity.AgentMandates.CreateConfirmationChallenge(ctx, request); err != nil {
		t.Fatal(err)
	}
	if third := requests()[2]; string(third.Body) != string(sent[0].Body) {
		t.Fatalf("confirmation is not sent with the challenge: %s", third.Body)
	}
	local, recorded := newProductClient(t, 0, nil)
	request.Confirmation = &IdentityAgentConfirmation{ChallengeID: "1"}
	_, err = local.Identity.AgentMandates.Create(ctx, request)
	expectLocalError(t, "bad confirmation", err, recorded())
	refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 400, `{"code":"identity.agent_mandate.confirmation_invalid","message":"refused","details":{"reason":"signature_invalid"}}`)
	})
	request.Confirmation = testAgentConfirmation()
	_, err = refusing.Identity.AgentMandates.Create(ctx, request)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 || apiErr.Code != IdentityAgentErrorCodeMandateConfirmationInvalid {
		t.Fatalf("create %v", err)
	}
}

func TestIdentityAgentMandateListReservations(t *testing.T) {
	row := `{"id":"` + testAgentReservationID + `","status":"reserved","releaseReason":null,"action":"transfer.fast","toolName":null,"amount":"12500",` +
		`"currency":"TRY","confirmationRequired":true,"userConfirmed":false,"createdAt":"2026-12-08T10:00:00.000Z","expiresAt":"2026-12-08T10:05:00.000Z",` +
		`"committedAt":null,"releasedAt":null}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":[`+row+`],"pageInfo":{"hasMore":true,"nextCursor":"cur_test_3","totalCount":null}}`)
	})
	ctx := context.Background()
	page, err := client.Identity.AgentMandates.ListReservations(ctx, testAgentMandateID, IdentityAgentReservationListFilters{Limit: 10, Status: "reserved"})
	if err != nil || len(page.Items) != 1 || page.NextCursor != "cur_test_3" || !page.HasMore {
		t.Fatalf("page %+v %v", page, err)
	}
	var view IdentityAgentReservationView
	if json.Unmarshal(page.Items[0], &view) != nil || view.Amount == nil || *view.Amount != "12500" || !view.ConfirmationRequired {
		t.Fatalf("row %s", page.Items[0])
	}
	if sent := requests(); sent[0].Method != "GET" || sent[0].URI != testAgentMandates+"/"+testAgentMandateID+"/reservations?limit=10&status=reserved" {
		t.Fatalf("request %+v", sent[0])
	}
	for name, filters := range map[string]IdentityAgentReservationListFilters{
		"rejected status": {Status: "rejected"},
		"limit":           {Limit: 101},
		"cursor":          {Cursor: strings.Repeat("c", 513)},
	} {
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.AgentMandates.ListReservations(ctx, testAgentMandateID, filters)
		expectLocalError(t, name, err, recorded())
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.AgentMandates.ListReservations(ctx, "mandate-1", IdentityAgentReservationListFilters{})
	expectLocalError(t, "mandate id", err, recorded())
	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"http 404":          {404, `{"success":false,"code":"identity.agent_mandate.not_found"}`},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_mandate.not_found","meta":{"statusCode":404}}`},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		_, err := refusing.Identity.AgentMandates.ListReservations(ctx, testAgentMandateID, IdentityAgentReservationListFilters{})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeMandateNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentVerificationsAndPolicy(t *testing.T) {
	record := `{"verificationId":"` + testAgentVerificationID + `","classification":"verified_agent","bodyBound":true,"bodyDigestAlgorithm":"sha-256",` +
		`"agent":{"issuerId":"agent.example","actorId":null,"keyId":null,"family":null},"mandate":{"mandateId":null,"status":"none","reason":null,"confirmationRequired":false},` +
		`"recommendation":null,"subjectErased":false}`
	policy := `{"policy":{"preset":"observe","version":3,"changedBy":"user_1","changedAt":"2026-12-08T09:00:00.000Z"},"history":[]}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch r.URL.Path {
		case "/api/v1/identity/agents/verifications":
			productJSON(w, 200, `{"success":true,"data":[`+record+`],"pageInfo":{"hasMore":false,"nextCursor":null}}`)
		case "/api/v1/identity/agents/policy":
			productJSON(w, 200, `{"success":true,"data":`+policy+`}`)
		default:
			productJSON(w, 200, `{"success":true,"data":`+record+`}`)
		}
	})
	ctx := context.Background()
	agents := client.Identity.Agents
	page, err := agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{
		Limit: 5, Classification: "verified_agent", MandateID: testAgentMandateID, Action: "transfer.fast", Recommendation: "deny",
		CreatedFrom: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), CreatedTo: time.Date(2026, 12, 8, 23, 59, 59, 0, time.UTC),
	})
	if err != nil || len(page.Items) != 1 || page.HasMore {
		t.Fatalf("page %+v %v", page, err)
	}
	var row IdentityAgentVerificationRecord
	if json.Unmarshal(page.Items[0], &row) != nil || row.VerificationID != testAgentVerificationID || !row.BodyBound || row.Recommendation != nil {
		t.Fatalf("row %s", page.Items[0])
	}
	one, err := agents.GetVerification(ctx, testAgentVerificationID)
	if err != nil || !strings.Contains(string(one), testAgentVerificationID) {
		t.Fatalf("get %s %v", one, err)
	}
	answer, err := agents.GetPolicy(ctx)
	var view IdentityAgentPolicyView
	if err != nil || json.Unmarshal(answer, &view) != nil || view.Policy == nil || view.Policy.Preset != "observe" || view.Policy.Version != 3 {
		t.Fatalf("policy %s %v", answer, err)
	}
	sent := requests()
	want := []string{
		"/api/v1/identity/agents/verifications?action=transfer.fast&classification=verified_agent&createdFrom=2026-12-01T00%3A00%3A00.000Z" +
			"&createdTo=2026-12-08T23%3A59%3A59.000Z&limit=5&mandateId=" + testAgentMandateID + "&recommendation=deny",
		"/api/v1/identity/agents/verifications/" + testAgentVerificationID,
		"/api/v1/identity/agents/policy",
	}
	for i, uri := range want {
		if sent[i].Method != "GET" || sent[i].URI != uri {
			t.Errorf("request %d: %s %s, want %s", i, sent[i].Method, sent[i].URI, uri)
		}
	}
	for name, call := range map[string]func(*Client) error{
		"verification id": func(c *Client) error { _, err := c.Identity.Agents.GetVerification(ctx, "agv_XYZ"); return err },
		"classification": func(c *Client) error {
			_, err := c.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{Classification: "human"})
			return err
		},
		"recommendation": func(c *Client) error {
			_, err := c.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{Recommendation: "review"})
			return err
		},
		"mandate id": func(c *Client) error {
			_, err := c.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{MandateID: "mandate-1"})
			return err
		},
		"action": func(c *Client) error {
			_, err := c.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{Action: "Transfer"})
			return err
		},
		"limit": func(c *Client) error {
			_, err := c.Identity.Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{Limit: 101})
			return err
		},
	} {
		local, recorded := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(local), recorded())
	}
	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"http 404":          {404, `{"success":false,"code":"identity.agent_verification.not_found"}`},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_verification.not_found","meta":{"statusCode":404}}`},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		_, err := refusing.Identity.Agents.GetVerification(ctx, testAgentVerificationID)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeVerificationNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentConfirmationKeys(t *testing.T) {
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/query"):
			productJSON(w, 200, `{"success":true,"data":[`+testAgentKey+`],"pageInfo":{"hasMore":true,"nextCursor":"cur_key_2"}}`)
		case strings.HasSuffix(r.URL.Path, "/revoke"):
			productJSON(w, 200, `{"success":true,"data":`+strings.Replace(testAgentKey, `"active"`, `"revoked"`, 1)+`}`)
		default:
			productJSON(w, 200, `{"success":true,"data":`+testAgentKey+`}`)
		}
	})
	ctx := context.Background()
	keys := client.Identity.AgentConfirmationKeys
	registered, err := keys.Register(ctx, testAgentKeyRequest())
	var key IdentityAgentConfirmationKey
	if err != nil || json.Unmarshal(registered, &key) != nil || key.ID != testAgentKeyID || key.RPID != "shop.example.com" || key.LastUsedAt != nil {
		t.Fatalf("register %s %v", registered, err)
	}
	page, err := keys.List(ctx, IdentityAgentConfirmationKeyListRequest{Subject: IdentityAgentMandateSubject{ID: "customer-test-42"}, Status: "active", Limit: 1})
	if err != nil || len(page.Items) != 1 || page.NextCursor != "cur_key_2" {
		t.Fatalf("list %+v %v", page, err)
	}
	revoked, err := keys.Revoke(ctx, testAgentKeyID)
	if err != nil || !strings.Contains(string(revoked), `"revoked"`) {
		t.Fatalf("revoke %s %v", revoked, err)
	}
	sent := requests()
	if len(sent) != 3 || sent[0].Method != "POST" || sent[0].URI != testAgentKeys || sent[1].URI != testAgentKeys+"/query" ||
		sent[2].URI != testAgentKeys+"/"+testAgentKeyID+"/revoke" || sent[2].Method != "POST" {
		t.Fatalf("requests %+v", sent)
	}
	if !sameJSON(sent[0].Body, `{"algorithm":"ES256","credentialId":"Y3JlZC10ZXN0LTAx","publicKey":{"crv":"P-256","kty":"EC","x":"eC1jb29yZGluYXRlLXRlc3Q",`+
		`"y":"eS1jb29yZGluYXRlLXRlc3Q"},"rpId":"shop.example.com","subject":{"id":"customer-test-42","type":"account"}}`) {
		t.Fatalf("register body %s", sent[0].Body)
	}
	if !sameJSON(sent[1].Body, `{"limit":1,"status":"active","subject":{"id":"customer-test-42","type":"account"}}`) {
		t.Fatalf("list body %s", sent[1].Body)
	}
	for name, test := range map[string]struct {
		change  func(*IdentityAgentConfirmationKeyRegisterRequest)
		message string
	}{
		"subject type":    {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.Subject.Type = "email" }, "subject.type must be account"},
		"subject id":      {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.Subject.ID = "" }, "subject.id is required"},
		"credential":      {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.CredentialID = "Y3Jl+ZA==" }, "credentialId has an invalid format"},
		"long credential": {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.CredentialID = strings.Repeat("a", 1365) }, "credentialId is longer than 1364"},
		"kty":             {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.PublicKey.Kty = "oct" }, "publicKey.kty must be one of EC, RSA, OKP"},
		"crv":             {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.PublicKey.Crv = "P-384" }, "publicKey.crv must be one of P-256, Ed25519"},
		"x":               {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.PublicKey.X = strings.Repeat("a", 701) }, "publicKey.x is longer than 700"},
		"use":             {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.PublicKey.Use = "enc" }, "publicKey.use must be one of sig"},
		"algorithm":       {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.Algorithm = "PS256" }, "algorithm must be one of ES256, RS256, EdDSA"},
		"rp id":           {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.RPID = strings.Repeat("a", 254) }, "rpId is longer than 253"},
		"no rp id":        {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.RPID = "" }, "rpId is required"},
		"spaced subject":  {func(r *IdentityAgentConfirmationKeyRegisterRequest) { r.Subject.ID = " customer-test-42" }, "subject.id has an invalid format"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		request := testAgentKeyRequest()
		test.change(&request)
		_, err := local.Identity.AgentConfirmationKeys.Register(ctx, request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "customer-test-42") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, call := range map[string]func(*Client) error{
		"list subject": func(c *Client) error {
			_, err := c.Identity.AgentConfirmationKeys.List(ctx, IdentityAgentConfirmationKeyListRequest{Status: "active"})
			return err
		},
		"list status": func(c *Client) error {
			_, err := c.Identity.AgentConfirmationKeys.List(ctx, IdentityAgentConfirmationKeyListRequest{Subject: IdentityAgentMandateSubject{ID: "c-1"}, Status: "expired"})
			return err
		},
		"list limit": func(c *Client) error {
			_, err := c.Identity.AgentConfirmationKeys.List(ctx, IdentityAgentConfirmationKeyListRequest{Subject: IdentityAgentMandateSubject{ID: "c-1"}, Limit: -1})
			return err
		},
		"revoke id": func(c *Client) error { _, err := c.Identity.AgentConfirmationKeys.Revoke(ctx, "key-1"); return err },
	} {
		local, recorded := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(local), recorded())
	}
	for name, reply := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"http 404":          {404, `{"success":false,"code":"identity.agent_confirmation_key.not_found"}`, IdentityAgentErrorCodeConfirmationKeyNotFound},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_confirmation_key.not_found","meta":{"statusCode":404}}`, IdentityAgentErrorCodeConfirmationKeyNotFound},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		_, err := refusing.Identity.AgentConfirmationKeys.Revoke(ctx, testAgentKeyID)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != reply.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentConfirmationValueSets(t *testing.T) {
	for name, test := range map[string]struct {
		got  []string
		want []string
	}{
		"decisions":   {IdentityAgentRecommendationDecisions(), []string{"allow", "deny", "require_confirmation"}},
		"presets":     {IdentityAgentPolicyPresets(), []string{"strict", "balanced", "observe"}},
		"algorithms":  {IdentityAgentConfirmationAlgorithms(), []string{"ES256", "RS256", "EdDSA"}},
		"key status":  {IdentityAgentConfirmationKeyStatuses(), []string{"active", "revoked"}},
		"digest algs": {IdentityAgentContentDigestAlgorithms(), []string{"sha-256", "sha-512"}},
		"outcomes":    {IdentityAgentReservationOutcomes()[7:10], []string{"confirmation_required", "confirmation_invalid", "confirmed"}},
	} {
		if !slices.Equal(test.got, test.want) {
			t.Errorf("%s: %v", name, test.got)
		}
	}
	if len(IdentityAgentConfirmationReasonCodes()) != 17 || len(IdentityAgentContentDigestReasonCodes()) != 7 ||
		len(IdentityAgentRecommendationReasonCodes()) != 9 || !slices.Contains(IdentityAgentMandateReasonCodes(), "confirmation_required") ||
		!slices.Contains(IdentityAgentReservationCommitFields(), "confirmation") || !slices.Contains(IdentityAgentMandateCreateFields(), "confirmation") ||
		!slices.Equal(IdentityAgentHTTPSignatureFields()[7:], []string{"contentDigest", "bodyDigest"}) || len(IdentityAgentConfirmationFields()) != 6 ||
		len(IdentityAgentConfirmationKeyRegisterFields()) != 5 || len(IdentityAgentConfirmationKeyPublicKeyFields()) != 9 {
		t.Fatal("value sets")
	}
	routes := IdentityRoutes()
	for name, want := range map[string]string{
		"registerAgentConfirmationKey":                "POST " + testAgentKeys,
		"listAgentConfirmationKeys":                   "POST " + testAgentKeys + "/query",
		"revokeAgentConfirmationKey":                  "POST " + testAgentKeys + "/:keyId/revoke",
		"createAgentMandateConfirmationChallenge":     "POST " + testAgentMandates + "/confirmation-challenges",
		"listAgentMandateReservations":                "GET " + testAgentMandates + "/:mandateId/reservations",
		"createAgentReservationConfirmationChallenge": "POST /api/v1/identity/agents/reservations/:reservationId/confirmation-challenge",
		"listAgentVerifications":                      "GET /api/v1/identity/agents/verifications",
		"getAgentVerification":                        "GET /api/v1/identity/agents/verifications/:verificationId",
		"getAgentPolicy":                              "GET /api/v1/identity/agents/policy",
	} {
		if got := routes[name].Method + " " + routes[name].Path; got != want || routes[name].KeyRule() != "none" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestIdentityAgentConfirmReservation(t *testing.T) {
	step := func(outcome string, applied, confirmed bool, state string) string {
		return `{"mandateId":"` + testAgentMandateID + `","reservationId":"` + testAgentReservationID + `","outcome":"` + outcome +
			`","applied":` + map[bool]string{true: "true", false: "false"}[applied] + `,"replayed":false,"reservationStatus":"` + state +
			`","status":"active","consumedTotal":"0","consumedCount":0,"availableTotal":"187500","userConfirmed":` +
			map[bool]string{true: "true", false: "false"}[confirmed] + `}`
	}
	answers := []string{step("confirmed", true, true, "reserved"), step("confirmed", false, true, "reserved"), step("committed", true, true, "committed")}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, len(answers)-1)]+`}`)
	})
	ctx := context.Background()
	agents := client.Identity.Agents
	var answer IdentityAgentReservationStep
	first, err := agents.ConfirmReservation(ctx, testAgentReservationID, IdentityAgentConfirmReservationRequest{
		Confirmation: testAgentConfirmation(), IdempotencyKey: "confirm-test-0001",
	})
	if err != nil || json.Unmarshal(first, &answer) != nil || answer.Outcome != "confirmed" || !answer.Applied || !answer.UserConfirmed ||
		answer.ReservationStatus != "reserved" {
		t.Fatalf("confirm %s %v", first, err)
	}
	again, err := agents.ConfirmReservation(ctx, testAgentReservationID, IdentityAgentConfirmReservationRequest{
		Confirmation: testAgentConfirmation(), IdempotencyKey: "confirm-test-0002",
	})
	answer = IdentityAgentReservationStep{}
	if err != nil || json.Unmarshal(again, &answer) != nil || answer.Outcome != "confirmed" || answer.Applied || !answer.UserConfirmed {
		t.Fatalf("already confirmed %s %v", again, err)
	}
	if _, err = agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{
		Amount: "12500", IdempotencyKey: "commit-test-0201",
	}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if len(sent) != 3 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/identity/agents/reservations/"+testAgentReservationID+"/confirm" ||
		sent[0].Key != "" {
		t.Fatalf("requests %+v", sent)
	}
	if !sameJSON(sent[0].Body, `{"confirmation":`+testAgentConfirmationJSON+`,"idempotencyKey":"confirm-test-0001"}`) {
		t.Fatalf("body %s", sent[0].Body)
	}
	if !sameJSON(sent[2].Body, `{"amount":"12500","idempotencyKey":"commit-test-0201"}`) {
		t.Fatalf("commit after confirm %s", sent[2].Body)
	}
	for name, test := range map[string]struct {
		id      string
		request IdentityAgentConfirmReservationRequest
		message string
	}{
		"no confirmation": {testAgentReservationID, IdentityAgentConfirmReservationRequest{IdempotencyKey: "confirm-test-0003"}, "confirmation is required"},
		"no key":          {testAgentReservationID, IdentityAgentConfirmReservationRequest{Confirmation: testAgentConfirmation()}, "idempotencyKey is required"},
		"short key": {testAgentReservationID, IdentityAgentConfirmReservationRequest{Confirmation: testAgentConfirmation(), IdempotencyKey: "short"},
			"idempotencyKey has an invalid format"},
		"no signature": {testAgentReservationID, IdentityAgentConfirmReservationRequest{
			Confirmation:   &IdentityAgentConfirmation{ChallengeID: testAgentChallengeID, CredentialID: "Y3Jl", ClientDataJSON: "eyJ0", AuthenticatorData: "YXV0"},
			IdempotencyKey: "confirm-test-0004"}, "confirmation.signature is required"},
		"type": {testAgentReservationID, IdentityAgentConfirmReservationRequest{
			Confirmation: &IdentityAgentConfirmation{Type: "passkey"}, IdempotencyKey: "confirm-test-0005"}, "confirmation.type must be webauthn"},
		"id": {"reservation-1", IdentityAgentConfirmReservationRequest{Confirmation: testAgentConfirmation(), IdempotencyKey: "confirm-test-0006"},
			"reservationId must be a UUID"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.Agents.ConfirmReservation(ctx, test.id, test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"http 404":          {404, `{"success":false,"code":"identity.agent_mandate.reservation_not_found"}`},
		"200 success:false": {200, `{"success":false,"code":"identity.agent_mandate.reservation_not_found","meta":{"statusCode":404}}`},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, reply.status, reply.body) })
		_, err := refusing.Identity.Agents.ConfirmReservation(ctx, testAgentReservationID, IdentityAgentConfirmReservationRequest{
			Confirmation: testAgentConfirmation(), IdempotencyKey: "confirm-test-0007",
		})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeReservationNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	route := IdentityRoutes()["confirmAgentReservation"]
	if route.Method != "POST" || route.Path != "/api/v1/identity/agents/reservations/:reservationId/confirm" || route.KeyRule() != "none" ||
		!slices.Equal(route.Required, []string{"confirmation", "idempotencyKey"}) ||
		!slices.Equal(IdentityAgentReservationConfirmFields(), []string{"confirmation", "idempotencyKey"}) {
		t.Fatalf("route %+v", route)
	}
}

// sameJSON compares two JSON documents by value: the order of object keys on
// the wire is not part of the contract.
func sameJSON(got []byte, want string) bool {
	var a, b any
	if json.Unmarshal(got, &a) != nil || json.Unmarshal([]byte(want), &b) != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}
