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
	"strings"
	"testing"
	"time"
)

const (
	testAgentMandateID = "3b2e8f4a-1c5d-4e7f-9a0b-c1d2e3f4a5b6"
	testAgentMandates  = "/api/v1/identity/agent-mandates"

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
	if len(IdentityAgentErrorCodes()) != 11 || len(IdentityAgentSurfaces()) != 2 {
		t.Fatal("value sets")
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
	request.Agent.ActorID = "assistant-01"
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
		Limits     map[string]json.RawMessage `json:"limits"`
		Scope      map[string][]string        `json:"scope"`
		ValidUntil string                     `json:"validUntil"`
	}
	if err = json.Unmarshal(sent[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if string(body.Limits["perTransactionMax"]) != `"50000"` || string(body.Limits["totalMax"]) != `"200000"` ||
		string(body.Limits["maxCount"]) != "10" || body.ValidUntil != "2027-01-08T00:00:00.000Z" ||
		body.Subject["type"] != "account" || body.Subject["id"] != "customer-test-42" || body.Scope["productContexts"][0] != "direct_api" {
		t.Fatalf("body %s", sent[0].Body)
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
