package lunixi

// Contract source: api-gateway dtos/create-agent-mandate.dto.ts (integrity,
// actions[].requireBodyBound), dtos/agent-mandate-reservation.dto.ts (commit
// binding fields, challenge body recipientDisplay), identity-agent.controller.ts
// (GET reservations/:reservationId/receipt) and identity-service
// agent-confirmation.policy.ts (buildConfirmationContext,
// confirmationContextDigest, deriveConfirmationChallenge, parseRecipientDisplay).
// Every id, key, digest and recipient here is made up.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testConfirmationChallengeCases were computed with a throw-away copy of the
// backend's canonicalJson / confirmationContextDigest /
// deriveConfirmationChallenge. The shared vectors
// (testdata/identity-confirmation-challenge.json, a copy of
// contracts/vectors/identity-confirmation-challenge.json) are checked too.
var testConfirmationChallengeCases = []struct {
	name, serverNonce, context, contextDigest, challenge string
}{
	{
		name:        "transfer with recipient",
		serverNonce: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8",
		context: `{"typ":"agent_confirmation_context","v":1,"mandateId":"3f1c2a7e-0b4d-4e8a-9c21-5d6e7f8a9b01",` +
			`"reservationId":"7a2b9c4d-1e3f-4a5b-8c6d-0e1f2a3b4c5d","action":"transfer.fast","amount":"12500","currency":"TRY",` +
			`"recipientHash":"a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90",` +
			`"argumentsDigest":"sha256:9f2c0a7e5b1d4c3a8e6f0b2d4a6c8e0f1a3b5c7d9e1f3a5b7c9d1e3f5a7b9c1d",` +
			`"agentIssuerId":"agent.example.com","agentKeyId":"agent-key-2026-01","expiresAt":"2026-12-08T10:05:00.000Z"}`,
		contextDigest: "27af6174e22939b98abb0f4f21e974c9d0fde7d0cdb1c2e91611038e575a56c0",
		challenge:     "9sfNyAp2QghhByu6twblVE2W3RYCHWX2ak7NwwZxg3g",
	},
	{
		name:        "action without amount or recipient",
		serverNonce: "__________________________________________8",
		context: `{"typ":"agent_confirmation_context","v":1,"mandateId":"5e4d3c2b-1a09-4f8e-8d7c-6b5a4f3e2d1c",` +
			`"reservationId":"0c9d8e7f-6a5b-4c3d-9e2f-1a0b9c8d7e6f","action":"account.balance_read","amount":null,"currency":null,` +
			`"argumentsDigest":null,"agentIssuerId":"assistant.example.org","agentKeyId":null,"expiresAt":"2026-12-08T09:00:30.250Z"}`,
		contextDigest: "af96debbcd57b5fed51ae9e23680857227f73193bd6eba674e025efd039ad327",
		challenge:     "NcwtoU1OVV_2o66LVAf9ylMP7OB1PmkZbdHfM600X60",
	},
}

func testConfirmationAnswer(challenge, serverNonce, contextDigest, contextJSON string) json.RawMessage {
	return json.RawMessage(`{"challengeId":"` + testAgentChallengeID + `","challenge":"` + challenge + `","purpose":"reservation_commit",` +
		`"expiresAt":"2026-12-08T10:05:00.000Z","serverNonce":"` + serverNonce + `","contextDigest":"` + contextDigest + `",` +
		`"context":` + contextJSON + `,"statement":{"action":"transfer.fast","amount":"12500","currency":"TRY","agentPublisher":"agent.example.com"}}`)
}

func TestVerifyConfirmationChallengeInlineCases(t *testing.T) {
	for _, test := range testConfirmationChallengeCases {
		if !VerifyConfirmationChallenge(testConfirmationAnswer(test.challenge, test.serverNonce, test.contextDigest, test.context)) {
			t.Errorf("%s: a derived challenge must verify", test.name)
		}
	}
	first := testConfirmationChallengeCases[0]
	for name, answer := range map[string]json.RawMessage{
		"amount changed": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest,
			strings.Replace(first.context, `"12500"`, `"12501"`, 1)),
		"recipient hash dropped": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest,
			strings.Replace(first.context, `"recipientHash":"a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90",`, "", 1)),
		"other nonce": testConfirmationAnswer(first.challenge, testConfirmationChallengeCases[1].serverNonce, first.contextDigest, first.context),
		"other challenge": testConfirmationAnswer(testConfirmationChallengeCases[1].challenge, first.serverNonce, first.contextDigest,
			first.context),
		"upper-case digest":  testConfirmationAnswer(first.challenge, first.serverNonce, strings.ToUpper(first.contextDigest), first.context),
		"padded nonce":       testConfirmationAnswer(first.challenge, first.serverNonce+"=", first.contextDigest, first.context),
		"short nonce":        testConfirmationAnswer(first.challenge, "AAECAwQFBgcICQoLDA0ODw", first.contextDigest, first.context),
		"context not object": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest, `"context"`),
		"context version 2": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest,
			strings.Replace(first.context, `"v":1`, `"v":2`, 1)),
		"context version text": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest,
			strings.Replace(first.context, `"v":1`, `"v":"1"`, 1)),
		"number member": testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest,
			strings.Replace(first.context, `"amount":"12500"`, `"amount":12500`, 1)),
		"null context digest": json.RawMessage(`{"challenge":"` + first.challenge + `","serverNonce":"` + first.serverNonce +
			`","contextDigest":null,"context":` + first.context + `}`),
		"mandate challenge": json.RawMessage(testAgentChallenge),
		"not json":          json.RawMessage(`challenge`),
	} {
		if VerifyConfirmationChallenge(answer) {
			t.Errorf("%s: must not verify", name)
		}
	}
	// contextDigest is optional (as in the Node SDK): the challenge is still
	// checked against the recomputed digest.
	if !VerifyConfirmationChallenge(json.RawMessage(`{"challenge":"` + first.challenge + `","serverNonce":"` + first.serverNonce +
		`","context":` + first.context + `}`)) {
		t.Error("an answer without contextDigest must verify")
	}
	for _, test := range testConfirmationChallengeCases {
		digest, err := ConfirmationContextDigest(json.RawMessage(test.context))
		if err != nil || digest != test.contextDigest {
			t.Errorf("%s: digest %s %v", test.name, digest, err)
		}
		var typed IdentityAgentConfirmationContext
		if err = json.Unmarshal([]byte(test.context), &typed); err != nil {
			t.Fatal(err)
		}
		if digest, err = ConfirmationContextDigest(typed); err != nil || digest != test.contextDigest {
			t.Errorf("%s: typed digest %s %v", test.name, digest, err)
		}
		if challenge, err := DeriveConfirmationChallenge(test.serverNonce, test.contextDigest); err != nil || challenge != test.challenge {
			t.Errorf("%s: challenge %s %v", test.name, challenge, err)
		}
	}
	if _, err := ConfirmationContextDigest(json.RawMessage(`[]`)); !errors.Is(err, ErrConfiguration) {
		t.Errorf("a list is not a context: %v", err)
	}
	if _, err := DeriveConfirmationChallenge(first.serverNonce[:42], first.contextDigest); !errors.Is(err, ErrConfiguration) {
		t.Errorf("a short nonce: %v", err)
	}
	if _, err := DeriveConfirmationChallenge(first.serverNonce, strings.ToUpper(first.contextDigest)); !errors.Is(err, ErrConfiguration) {
		t.Errorf("an upper-case digest: %v", err)
	}
	// The key order and whitespace of the answer do not matter: the context
	// is canonicalized.
	spaced := strings.ReplaceAll(strings.Replace(first.context, `{"typ":"agent_confirmation_context","v":1,`, `{ "v": 1, "typ": "agent_confirmation_context", `, 1), `,"`, `, "`)
	if !VerifyConfirmationChallenge(testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest, spaced)) {
		t.Error("a reordered, spaced context must verify")
	}
}

// TestVerifyConfirmationChallengeSharedVectors reads the shared vectors
// (testdata/identity-confirmation-challenge.json, a byte-identical copy of
// contracts/vectors/identity-confirmation-challenge.json in the SDK monorepo;
// the copy is compared with the original when the monorepo is present):
// every vector's canonical JSON, digest and challenge are reproduced and it
// verifies (with and without contextDigest); every rejected answer does not.
func TestVerifyConfirmationChallengeSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "identity-confirmation-challenge.json"))
	if err != nil {
		t.Fatalf("testdata/identity-confirmation-challenge.json: %v", err)
	}
	if shared, err := os.ReadFile(filepath.Join("..", "contracts", "vectors", "identity-confirmation-challenge.json")); err == nil && !bytes.Equal(raw, shared) {
		t.Fatal("testdata/identity-confirmation-challenge.json differs from contracts/vectors/identity-confirmation-challenge.json")
	}
	var file struct {
		Vectors []struct {
			Name          string          `json:"name"`
			ServerNonce   string          `json:"serverNonce"`
			Context       json.RawMessage `json:"context"`
			Canonical     string          `json:"canonical"`
			ContextDigest string          `json:"contextDigest"`
			Challenge     string          `json:"challenge"`
		} `json:"vectors"`
		Rejected []json.RawMessage `json:"rejected"`
	}
	if err = json.Unmarshal(raw, &file); err != nil || len(file.Vectors) < 3 || len(file.Rejected) < 3 {
		t.Fatalf("vectors: %v", err)
	}
	for _, vector := range file.Vectors {
		var canonical bytes.Buffer
		if err := identityDigestRaw(&canonical, vector.Context); err != nil || canonical.String() != vector.Canonical {
			t.Errorf("%s: canonical %s %v", vector.Name, canonical.String(), err)
		}
		if digest, err := ConfirmationContextDigest(vector.Context); err != nil || digest != vector.ContextDigest {
			t.Errorf("%s: digest %s %v", vector.Name, digest, err)
		}
		if challenge, err := DeriveConfirmationChallenge(vector.ServerNonce, vector.ContextDigest); err != nil || challenge != vector.Challenge {
			t.Errorf("%s: challenge %s %v", vector.Name, challenge, err)
		}
		if !VerifyConfirmationChallenge(testConfirmationAnswer(vector.Challenge, vector.ServerNonce, vector.ContextDigest, string(vector.Context))) {
			t.Errorf("%s: does not verify", vector.Name)
		}
		withoutDigest := json.RawMessage(`{"challenge":"` + vector.Challenge + `","serverNonce":"` + vector.ServerNonce +
			`","context":` + string(vector.Context) + `}`)
		if !VerifyConfirmationChallenge(withoutDigest) {
			t.Errorf("%s: does not verify without contextDigest", vector.Name)
		}
	}
	for _, rejected := range file.Rejected {
		if VerifyConfirmationChallenge(rejected) {
			t.Errorf("rejected answer verifies: %s", rejected)
		}
	}
}

func TestIdentityAgentReservationChallengeStatement(t *testing.T) {
	first := testConfirmationChallengeCases[0]
	answer := strings.Replace(string(testConfirmationAnswer(first.challenge, first.serverNonce, first.contextDigest, first.context)),
		`"agentPublisher"`, `"recipient":"TR** **** **** **** **** **26","agentPublisher"`, 1)
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+answer+`}`)
	})
	ctx := context.Background()
	result, err := client.Identity.Agents.CreateReservationConfirmationChallenge(ctx, testAgentReservationID,
		IdentityAgentReservationChallengeRequest{RecipientDisplay: " TR** **** **** **** **** **26 "})
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyConfirmationChallenge(result) {
		t.Fatal("the answer must verify")
	}
	var challenge IdentityAgentConfirmationChallenge
	if err = json.Unmarshal(result, &challenge); err != nil {
		t.Fatal(err)
	}
	if challenge.ServerNonce != first.serverNonce || challenge.ContextDigest != first.contextDigest || challenge.Context == nil ||
		challenge.Context.V != 1 || *challenge.Context.Amount != "12500" || challenge.Context.RecipientHash == "" ||
		*challenge.Context.AgentKeyID != "agent-key-2026-01" || challenge.Statement == nil ||
		challenge.Statement.Recipient != "TR** **** **** **** **** **26" || challenge.Statement.AgentPublisher != "agent.example.com" {
		t.Fatalf("challenge %+v", challenge)
	}
	if _, err = client.Identity.Agents.CreateReservationConfirmationChallenge(ctx, testAgentReservationID); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if len(sent) != 2 || !sameJSON(sent[0].Body, `{"recipientDisplay":" TR** **** **** **** **** **26 "}`) || len(sent[1].Body) != 0 {
		t.Fatalf("bodies %q %q", sent[0].Body, sent[1].Body)
	}
	for name, test := range map[string]struct {
		display, message string
	}{
		"blank":      {" \t ", "recipientDisplay must be 1 to 128 characters"},
		"too long":   {strings.Repeat("*", 129), "recipientDisplay must be 1 to 128 characters"},
		"padded":     {" " + strings.Repeat("*", 128), "recipientDisplay must be 1 to 128 characters"},
		"control":    {"A***\u0007Y****", "recipientDisplay has an invalid format"},
		"separator":  {"A***\u2028Y****", "recipientDisplay has an invalid format"},
		"not masked": {"TR33 0006 1005 1978 6457 8413 26", "recipientDisplay must be masked: at most 6 digits"},
		"wide digit": {"**** **** \u0661\u0662\u0663\u0664\u0665\u0666\u0667", "recipientDisplay must be masked: at most 6 digits"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		_, err := local.Identity.Agents.CreateReservationConfirmationChallenge(ctx, testAgentReservationID,
			IdentityAgentReservationChallengeRequest{RecipientDisplay: test.display})
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "TR33") {
			t.Errorf("%s: %v", name, err)
		}
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.Agents.CreateReservationConfirmationChallenge(ctx, testAgentReservationID,
		IdentityAgentReservationChallengeRequest{}, IdentityAgentReservationChallengeRequest{})
	expectLocalError(t, "two requests", err, recorded())
	if display, err := identityAgentRecipientDisplay(strings.Repeat("\u00e9", 128)); err != nil || display != strings.Repeat("\u00e9", 128) {
		t.Errorf("128 characters must pass: %v", err)
	}
	if _, err := identityAgentRecipientDisplay("ab" + strings.Repeat("😀", 64)); err == nil {
		t.Error("130 UTF-16 code units must be refused")
	}
}

func TestIdentityAgentCommitBindingFields(t *testing.T) {
	step := `{"mandateId":"` + testAgentMandateID + `","reservationId":"` + testAgentReservationID + `","outcome":"recipient_mismatch",` +
		`"applied":false,"replayed":false,"reservationStatus":"reserved","status":"active","consumedTotal":"0","consumedCount":0,` +
		`"availableTotal":"200000","userConfirmed":true}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+step+`}`)
	})
	ctx := context.Background()
	result, err := client.Identity.Agents.CommitReservation(ctx, testAgentReservationID, IdentityAgentCommitReservationRequest{
		Amount: "12500", IdempotencyKey: "commit-test-0201", Currency: "TRY", Action: "transfer.fast",
		RecipientRef: "beneficiary-42", AgentKeyID: "agent-key-2026-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	var answer IdentityAgentReservationStep
	if json.Unmarshal(result, &answer) != nil || answer.Applied || answer.Outcome != "recipient_mismatch" {
		t.Fatalf("answer %s", result)
	}
	if !sameJSON(requests()[0].Body, `{"amount":"12500","idempotencyKey":"commit-test-0201","currency":"TRY","action":"transfer.fast",`+
		`"recipientRef":"beneficiary-42","agentKeyId":"agent-key-2026-01"}`) {
		t.Fatalf("body %s", requests()[0].Body)
	}
	for name, test := range map[string]struct {
		request IdentityAgentCommitReservationRequest
		message string
	}{
		"currency":       {IdentityAgentCommitReservationRequest{Currency: "try"}, "currency has an invalid format"},
		"action":         {IdentityAgentCommitReservationRequest{Action: "Transfer.Fast"}, "action has an invalid format"},
		"recipient":      {IdentityAgentCommitReservationRequest{RecipientRef: " beneficiary-42"}, "recipientRef has an invalid format"},
		"long recipient": {IdentityAgentCommitReservationRequest{RecipientRef: strings.Repeat("r", 257)}, "recipientRef is longer than 256"},
		"key space":      {IdentityAgentCommitReservationRequest{AgentKeyID: "agent key"}, "agentKeyId has an invalid format"},
		"long key":       {IdentityAgentCommitReservationRequest{AgentKeyID: strings.Repeat("k", 129)}, "agentKeyId has an invalid format"},
	} {
		local, recorded := newProductClient(t, 0, nil)
		test.request.IdempotencyKey = "commit-test-0202"
		_, err := local.Identity.Agents.CommitReservation(ctx, testAgentReservationID, test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "beneficiary") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentMandateCreateSendsIntegrity(t *testing.T) {
	view := strings.TrimSuffix(testAgentMandate, "}") + `,"actions":[{"code":"transfer.fast","requireBodyBound":false}],` +
		`"actionCatalogVersion":2,"integrity":{"requireBodyBound":true}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+view+`}`)
	})
	yes, no := true, false
	request := testAgentMandateRequest()
	request.Integrity = &IdentityAgentMandateIntegrity{RequireBodyBound: true}
	request.Actions = []IdentityAgentMandateAction{{Code: "transfer.fast", RequireBodyBound: &no}, {Code: "payment.card", RequireBodyBound: &yes},
		{Code: "account.balance_read"}}
	mandate, err := client.Identity.AgentMandates.Create(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	var scope IdentityAgentMandateScopeView
	if err = json.Unmarshal(mandate, &scope); err != nil || scope.Integrity == nil || !scope.Integrity.RequireBodyBound ||
		scope.Actions[0].RequireBodyBound == nil || *scope.Actions[0].RequireBodyBound {
		t.Fatalf("view %+v %v", scope, err)
	}
	var old IdentityAgentMandateScopeView
	if err = json.Unmarshal([]byte(testAgentMandate), &old); err != nil || old.Integrity != nil {
		t.Fatalf("a mandate without integrity: %+v %v", old, err)
	}
	var body struct {
		Integrity json.RawMessage              `json:"integrity"`
		Actions   []map[string]json.RawMessage `json:"actions"`
	}
	if err = json.Unmarshal(requests()[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if string(body.Integrity) != `{"requireBodyBound":true}` || string(body.Actions[0]["requireBodyBound"]) != "false" ||
		string(body.Actions[1]["requireBodyBound"]) != "true" || body.Actions[2]["requireBodyBound"] != nil {
		t.Fatalf("body %s", requests()[0].Body)
	}
	if _, err = client.Identity.AgentMandates.Create(context.Background(), testAgentMandateRequest()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(requests()[1].Body), "integrity") {
		t.Fatalf("no integrity must send none: %s", requests()[1].Body)
	}
	request.Integrity = &IdentityAgentMandateIntegrity{}
	if _, err = client.Identity.AgentMandates.Create(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(requests()[2].Body), `"integrity":{"requireBodyBound":false}`) {
		t.Fatalf("an explicit false must be sent: %s", requests()[2].Body)
	}
}

func TestIdentityAgentReservationReceipt(t *testing.T) {
	receipt := `{"reservationId":"` + testAgentReservationID + `","mandateId":"` + testAgentMandateID + `","receipt":{"typ":"agent_transaction_receipt",` +
		`"v":1,"merchantId":"merchant-test-1","mandateId":"` + testAgentMandateID + `","reservationId":"` + testAgentReservationID + `",` +
		`"agentVerification":{"verificationId":"agv_0123456789abcdef0123456789abcdef","issuerId":"agent.example.com","keyId":"agent-key-2026-01",` +
		`"bodyBound":true,"signatureDigest":"sha256:` + strings.Repeat("ab", 32) + `"},"reservation":{"action":"transfer.fast","toolName":"create_transfer",` +
		`"amount":"12500","currency":"TRY","recipientHash":null,"argumentsDigest":null,"reservedAt":"2026-12-08T10:00:00.000Z",` +
		`"expiresAt":"2026-12-08T10:05:00.000Z"},"confirmation":{"method":"passkey","credentialIdHash":"h_c1","challengeId":"` + testAgentChallengeID +
		`","challenge":"9sfNyAp2QghhByu6twblVE2W3RYCHWX2ak7NwwZxg3g","contextDigest":"` + testConfirmationChallengeCases[0].contextDigest +
		`","statementDigest":"` + strings.Repeat("cd", 32) + `","confirmedAt":"2026-12-08T10:01:00.000Z"},"committedAt":"2026-12-08T10:02:00.000Z"},` +
		`"receiptDigest":"` + strings.Repeat("ef", 32) + `","signingAlg":"ES256","verifiable":true,"receiptJws":"eyJhbGciOiJFUzI1NiJ9.e30.c2ln",` +
		`"signingKid":"kid-es-1","createdAt":"2026-12-08T10:02:00.000Z"}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+receipt+`}`)
	})
	ctx := context.Background()
	result, err := client.Identity.Agents.GetReservationReceipt(ctx, " "+testAgentReservationID+" ")
	if err != nil {
		t.Fatal(err)
	}
	var view IdentityAgentTransactionReceiptView
	if err = json.Unmarshal(result, &view); err != nil || view.Receipt == nil || !view.Verifiable || view.SigningKID != "kid-es-1" ||
		view.Receipt.Confirmation == nil || *view.Receipt.Confirmation.ContextDigest != testConfirmationChallengeCases[0].contextDigest ||
		!*view.Receipt.AgentVerification.BodyBound || view.Receipt.Reservation.RecipientHash != nil || *view.SigningAlg != "ES256" {
		t.Fatalf("receipt %+v %v", view, err)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "GET" || sent[0].URI != "/api/v1/identity/agents/reservations/"+testAgentReservationID+"/receipt" ||
		len(sent[0].Body) != 0 {
		t.Fatalf("requests %+v", sent)
	}
	var erased IdentityAgentTransactionReceiptView
	if err = json.Unmarshal([]byte(`{"reservationId":"`+testAgentReservationID+`","mandateId":"`+testAgentMandateID+`","receipt":null,`+
		`"receiptDigest":"`+strings.Repeat("ef", 32)+`","signingAlg":"HS256","verifiable":false,"createdAt":"2026-12-08T10:02:00.000Z",`+
		`"subjectErasedAt":"2026-12-09T00:00:00.000Z"}`), &erased); err != nil || erased.Receipt != nil || erased.ReceiptJWS != "" ||
		erased.SubjectErasedAt == "" {
		t.Fatalf("erased %+v %v", erased, err)
	}
	local, recorded := newProductClient(t, 0, nil)
	_, err = local.Identity.Agents.GetReservationReceipt(ctx, "reservation-1")
	expectLocalError(t, "reservation id", err, recorded())
	for name, reply := range map[string]struct {
		body string
		code string
	}{
		"no receipt":     {`{"success":false,"code":"identity.agent_mandate.receipt_not_found"}`, IdentityAgentErrorCodeReceiptNotFound},
		"no reservation": {`{"success":false,"code":"identity.agent_mandate.reservation_not_found"}`, IdentityAgentErrorCodeReservationNotFound},
	} {
		refusing, _ := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) { productJSON(w, 404, reply.body) })
		_, err := refusing.Identity.Agents.GetReservationReceipt(ctx, testAgentReservationID)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != reply.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentBindingValues(t *testing.T) {
	routes := IdentityRoutes()
	if routes["getAgentReservationReceipt"].Method != "GET" ||
		routes["getAgentReservationReceipt"].Path != "/api/v1/identity/agents/reservations/:reservationId/receipt" {
		t.Fatalf("receipt route %+v", routes["getAgentReservationReceipt"])
	}
	reasons, outcomes, recommendation := IdentityAgentMandateReasonCodes(), IdentityAgentReservationOutcomes(), IdentityAgentRecommendationReasonCodes()
	if reasons[26] != "body_not_bound" || recommendation[7] != "body_not_bound" ||
		strings.Join(outcomes[10:14], ",") != "currency_mismatch,action_mismatch,recipient_mismatch,agent_key_mismatch" {
		t.Fatalf("codes %v %v %v", reasons, outcomes, recommendation)
	}
	commit := IdentityAgentReservationCommitFields()
	if strings.Join(commit[len(commit)-4:], ",") != "currency,action,recipientRef,agentKeyId" ||
		strings.Join(IdentityAgentReservationChallengeFields(), ",") != "recipientDisplay" ||
		strings.Join(IdentityAgentMandateIntegrityFields(), ",") != "requireBodyBound" {
		t.Fatal("field lists")
	}
}
