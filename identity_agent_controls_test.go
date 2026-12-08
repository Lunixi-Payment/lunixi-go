package lunixi

// Contract source: api-gateway identity-agent-mandate.controller.ts
// (revoke-all, :id/chain, :id/delegations), identity-agent.controller.ts
// (policy/emergency-stop, issuers/:issuerId/history, endpoint-domains,
// publisher-directory), dtos/create-agent-mandate.dto.ts, agent-policy.dto.ts,
// agent-registry.dto.ts and verify-agent.dto.ts (include); identity-service
// agent-endpoint-domain.policy.ts (parseAgentEndpointDomain). Every id,
// reference and domain here is made up.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const testAgentChildMandateID = "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d"

func TestIdentityAgentControlRoutesAndValues(t *testing.T) {
	routes := IdentityRoutes()
	for name, want := range map[string]string{
		"revokeAllAgentMandates":              "POST " + testAgentMandates + "/revoke-all",
		"searchAgentMandates":                 "POST " + testAgentMandates + "/search",
		"createAgentMandateDelegation":        "POST " + testAgentMandates + "/:mandateId/delegations",
		"getAgentMandateChain":                "GET " + testAgentMandates + "/:mandateId/chain",
		"getAgentEmergencyStop":               "GET /api/v1/identity/agents/policy/emergency-stop",
		"setAgentEmergencyStop":               "PUT /api/v1/identity/agents/policy/emergency-stop",
		"getAgentIssuerHistory":               "GET /api/v1/identity/agents/issuers/:issuerId/history",
		"listAgentEndpointDomains":            "GET /api/v1/identity/agents/endpoint-domains",
		"addAgentEndpointDomain":              "POST /api/v1/identity/agents/endpoint-domains",
		"removeAgentEndpointDomain":           "DELETE /api/v1/identity/agents/endpoint-domains/:domainId",
		"listAgentPublisherDirectory":         "GET /api/v1/identity/agents/publisher-directory",
		"enableAgentPublisherDirectoryEntry":  "POST /api/v1/identity/agents/publisher-directory/:directoryId/enable",
		"disableAgentPublisherDirectoryEntry": "DELETE /api/v1/identity/agents/publisher-directory/:directoryId",
	} {
		if got := routes[name].Method + " " + routes[name].Path; got != want || routes[name].KeyRule() != "none" {
			t.Errorf("%s: %s", name, got)
		}
	}
	if !slices.Contains(routes["listAgentMandates"].Query, "parentMandateId") || !slices.Contains(routes["verifyAgent"].Optional, "include") ||
		slices.Contains(routes["createAgentMandate"].Required, "limits") || !slices.Contains(routes["createAgentMandate"].Optional, "delegation") {
		t.Fatal("route fields")
	}
	reasons, outcomes, skips, recommendation := IdentityAgentMandateReasonCodes(), IdentityAgentReservationOutcomes(),
		IdentityAgentConsumptionSkipReasons(), IdentityAgentRecommendationReasonCodes()
	for name, test := range map[string]struct{ got, want []string }{
		"reasons":        {reasons[27:], []string{"agent_operations_suspended", "issuer_inactive", "parent_not_active", "amount_not_allowed"}},
		"outcomes":       {outcomes[14:], []string{"agent_operations_suspended", "issuer_inactive", "parent_not_active"}},
		"skips":          {skips[9:], []string{"agent_operations_suspended"}},
		"recommendation": {recommendation[8:], []string{"agent_operations_suspended"}},
		"release":        {IdentityAgentReservationReleaseReasons(), []string{"requested", "expired", "subject_erased", "mandate_revoked"}},
		"include":        {IdentityAgentVerifyIncludeValues(), []string{"trust", "agentHistory"}},
		"publisher":      {IdentityAgentTrustPublisherStates(), []string{"verified", "unverified", "failed"}},
		"selectors":      {IdentityAgentRevokeAllSelectors(), []string{"subject", "issuer"}},
		"revoke all":     {IdentityAgentRevokeAllFields(), []string{"subjectRef", "issuerId", "reason"}},
		"search":         {IdentityAgentMandateSearchFields(), []string{"subjectRef", "status", "issuerId", "limit", "cursor"}},
		"stop":           {IdentityAgentEmergencyStopFields(), []string{"suspended", "reason"}},
		"domain":         {IdentityAgentEndpointDomainFields(), []string{"domain"}},
		"delegation":     {IdentityAgentMandateDelegationFields(), []string{"allowed", "maxDepth"}},
		"directory":      {IdentityAgentPublisherDirectoryStatuses(), []string{"listed", "suspended"}},
		"verify fields":  {IdentityAgentVerifyFields()[14:], []string{"include"}},
		"create fields":  {IdentityAgentMandateCreateFields()[11:], []string{"integrity", "delegation", "confirmation"}},
		"delegation create": {IdentityAgentDelegationCreateFields()[12:],
			[]string{"delegation", "agentProof", "idempotencyKey"}},
		"errors": {IdentityAgentErrorCodes()[36:], []string{
			"identity.agent_mandate.delegation_refused", "identity.agent_policy.invalid_input", "identity.agent_history.invalid_input",
			"identity.agent_history.issuer_not_found", "identity.agent_registry.invalid_input", "identity.agent_endpoint_domain.invalid_input",
			"identity.agent_endpoint_domain.limit_reached", "identity.agent_endpoint_domain.not_found",
			"identity.agent_publisher_directory.invalid_input", "identity.agent_publisher_directory.not_found",
			"identity.agent_publisher_directory.not_enabled", "identity.agent_publisher_directory.entry_suspended",
			"identity.agent_publisher_directory.issuer_conflict",
		}},
	} {
		if !slices.Equal(test.got, test.want) {
			t.Errorf("%s: %v", name, test.got)
		}
	}
	if slices.Contains(IdentityAgentDelegationCreateFields(), "confirmation") || len(IdentityAgentEndpointDomainRejections()) != 10 ||
		IdentityAgentRevokeAllBatchLimit != 500 || IdentityAgentDelegationMaxDepth != 3 || IdentityAgentEndpointDomainMax != 50 {
		t.Fatal("constants")
	}
}

func TestIdentityAgentMandateRevokeAll(t *testing.T) {
	first := `{"selector":"subject","mandatesRevoked":500,"alreadyRevoked":0,"reservationsReleased":3,"sessionsEnded":2,"processed":500,"hasMore":true,"batchLimit":500}`
	last := `{"selector":"subject","mandatesRevoked":4,"alreadyRevoked":1,"reservationsReleased":0,"sessionsEnded":0,"processed":5,"hasMore":false,"batchLimit":500}`
	answers := []string{first, last}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, 1)]+`}`)
	})
	request := IdentityAgentMandateRevokeAllRequest{SubjectRef: "customer-test-42", Reason: "customer_request"}
	revoked := 0
	for {
		raw, err := client.Identity.AgentMandates.RevokeAll(context.Background(), request)
		var result IdentityAgentMandateRevokeAllResult
		if err != nil || json.Unmarshal(raw, &result) != nil {
			t.Fatalf("revoke all %s %v", raw, err)
		}
		revoked += result.MandatesRevoked
		if !result.HasMore {
			break
		}
	}
	sent := requests()
	if revoked != 504 || len(sent) != 2 || sent[0].Method != "POST" || sent[0].URI != testAgentMandates+"/revoke-all" ||
		!sameJSON(sent[0].Body, `{"subjectRef":"customer-test-42","reason":"customer_request"}`) || !slices.Equal(sent[0].Body, sent[1].Body) {
		t.Fatalf("requests %+v", sent)
	}
	if _, err := client.Identity.AgentMandates.RevokeAll(context.Background(), IdentityAgentMandateRevokeAllRequest{IssuerID: "agent.example"}); err != nil ||
		!sameJSON(requests()[2].Body, `{"issuerId":"agent.example"}`) {
		t.Fatalf("issuer %v", err)
	}
}

func TestIdentityAgentMandateSearch(t *testing.T) {
	answers := []string{
		`{"success":true,"data":[{"id":"` + testAgentMandateID + `","status":"active"}],"pageInfo":{"hasMore":true,"nextCursor":"cur_test_2"}}`,
		`{"success":true,"data":[],"pageInfo":{"hasMore":false}}`,
	}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, answers[min(call, 1)])
	})
	ctx := context.Background()
	page, err := client.Identity.AgentMandates.Search(ctx, IdentityAgentMandateSearchRequest{
		SubjectRef: "customer-test-42", Status: "active", IssuerID: "agent.example", Limit: 20, Cursor: "cur_test_1",
	})
	if err != nil || len(page.Items) != 1 || !page.HasMore || page.NextCursor != "cur_test_2" {
		t.Fatalf("page %+v %v", page, err)
	}
	if _, err := client.Identity.AgentMandates.Search(ctx, IdentityAgentMandateSearchRequest{SubjectRef: "customer-test-42"}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].Method != "POST" || sent[0].URI != testAgentMandates+"/search" || strings.Contains(sent[0].URI, "customer-test-42") ||
		!sameJSON(sent[0].Body, `{"subjectRef":"customer-test-42","status":"active","issuerId":"agent.example","limit":20,"cursor":"cur_test_1"}`) ||
		!sameJSON(sent[1].Body, `{"subjectRef":"customer-test-42"}`) {
		t.Fatalf("requests %+v", sent)
	}
}

func TestIdentityAgentMandateSearchRefusesBeforeSending(t *testing.T) {
	for name, test := range map[string]struct {
		request IdentityAgentMandateSearchRequest
		message string
	}{
		"missing": {IdentityAgentMandateSearchRequest{}, "subjectRef is required"},
		"subject": {IdentityAgentMandateSearchRequest{SubjectRef: " customer-test-42"}, "subjectRef has an invalid format"},
		"long":    {IdentityAgentMandateSearchRequest{SubjectRef: strings.Repeat("c", 257)}, "subjectRef is longer than 256"},
		"status":  {IdentityAgentMandateSearchRequest{SubjectRef: "customer-test-42", Status: "paused"}, "status must be one of"},
		"issuer":  {IdentityAgentMandateSearchRequest{SubjectRef: "customer-test-42", IssuerID: "bad issuer"}, "issuerId has an invalid format"},
		"limit":   {IdentityAgentMandateSearchRequest{SubjectRef: "customer-test-42", Limit: 101}, "limit must be an integer from 1 to 100"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.AgentMandates.Search(context.Background(), test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "customer-test-42") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentMandateRevokeAllRefusesBeforeSending(t *testing.T) {
	for name, test := range map[string]struct {
		request IdentityAgentMandateRevokeAllRequest
		message string
	}{
		"none":       {IdentityAgentMandateRevokeAllRequest{}, "exactly one of subjectRef and issuerId"},
		"both":       {IdentityAgentMandateRevokeAllRequest{SubjectRef: "customer-test-42", IssuerID: "agent.example"}, "exactly one"},
		"subject":    {IdentityAgentMandateRevokeAllRequest{SubjectRef: " customer-test-42"}, "subjectRef has an invalid format"},
		"issuer":     {IdentityAgentMandateRevokeAllRequest{IssuerID: "bad issuer"}, "issuerId has an invalid format"},
		"long issue": {IdentityAgentMandateRevokeAllRequest{IssuerID: "agent.example", Reason: strings.Repeat("r", 257)}, "reason is longer than 256"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.AgentMandates.RevokeAll(context.Background(), test.request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) || strings.Contains(err.Error(), "customer-test-42") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIdentityAgentEmergencyStop(t *testing.T) {
	on := `{"changed":true,"suspended":true,"version":4,"changedBy":"api_key:mk_test","changedAt":"2026-12-08T10:00:00.000Z",` +
		`"reason":"suspected agent abuse","history":[{"suspended":true,"version":4,"changedBy":"api_key:mk_test","changedAt":"2026-12-08T10:00:00.000Z","reason":"suspected agent abuse"}]}`
	never := `{"suspended":false,"version":null,"changedBy":null,"changedAt":null,"reason":null,"history":[]}`
	answers := []string{on, never}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, 1)]+`}`)
	})
	ctx := context.Background()
	raw, err := client.Identity.Agents.SetEmergencyStop(ctx, IdentityAgentEmergencyStopRequest{Suspended: true, Reason: "suspected agent abuse"})
	var view IdentityAgentEmergencyStopView
	if err != nil || json.Unmarshal(raw, &view) != nil || !view.Suspended || view.Changed == nil || !*view.Changed || *view.Version != 4 ||
		len(view.History) != 1 || *view.History[0].Reason != "suspected agent abuse" {
		t.Fatalf("set %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.GetEmergencyStop(ctx)
	view = IdentityAgentEmergencyStopView{}
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Suspended || view.Changed != nil || view.Version != nil || view.Reason != nil {
		t.Fatalf("get %s %v", raw, err)
	}
	// A blank reason is dropped when turning the stop off.
	if _, err = client.Identity.Agents.SetEmergencyStop(ctx, IdentityAgentEmergencyStopRequest{Reason: "   "}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	if sent[0].Method != "PUT" || sent[0].URI != "/api/v1/identity/agents/policy/emergency-stop" ||
		!sameJSON(sent[0].Body, `{"suspended":true,"reason":"suspected agent abuse"}`) || sent[1].Method != "GET" || len(sent[1].Body) != 0 ||
		!sameJSON(sent[2].Body, `{"suspended":false}`) {
		t.Fatalf("requests %+v", sent)
	}
	for name, request := range map[string]IdentityAgentEmergencyStopRequest{
		"no reason":    {Suspended: true},
		"blank reason": {Suspended: true, Reason: "   "},
		"long reason":  {Suspended: true, Reason: strings.Repeat("r", 257)},
	} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.Agents.SetEmergencyStop(ctx, request)
		expectLocalError(t, name, err, recorded())
	}
}

func TestIdentityAgentMandateDelegation(t *testing.T) {
	child := strings.TrimSuffix(testAgentMandate, "}") + `,"parentMandateId":"` + testAgentMandateID + `","rootMandateId":"` + testAgentMandateID +
		`","depth":1,"delegatedByIssuerId":"agent.example","replayed":false}`
	chain := `{"mandateId":"` + testAgentChildMandateID + `","depth":1,"ancestors":[{"id":"` + testAgentMandateID + `","depth":0,"status":"active",` +
		`"agentIssuerId":"agent.example","delegatedByIssuerId":null,"validUntil":"2027-01-08T00:00:00.000Z"}],"children":[],"childrenHasMore":false}`
	answers := []string{testAgentMandate, child, chain}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, 2)]+`}`)
	})
	ctx := context.Background()
	parent := testAgentMandateRequest()
	parent.Delegation = &IdentityAgentMandateDelegation{Allowed: true, MaxDepth: 2}
	if _, err := client.Identity.AgentMandates.Create(ctx, parent); err != nil {
		t.Fatal(err)
	}
	childRequest := IdentityAgentMandateDelegationRequest{
		Mandate: IdentityAgentMandateCreateRequest{
			Subject:    IdentityAgentMandateSubject{ID: "customer-test-42"},
			Agent:      IdentityAgentMandateAgent{IssuerID: "partner-agent.example"},
			Limits:     IdentityAgentMandateLimits{PerTransactionMax: "10000", TotalMax: "50000", Currency: "TRY"},
			ValidUntil: parent.ValidUntil,
		},
		AgentProof:     &IdentityAgentProof{HTTPSignature: testAgentSignature()},
		IdempotencyKey: "deleg-test-0001",
	}
	raw, err := client.Identity.AgentMandates.CreateDelegation(ctx, testAgentMandateID, childRequest)
	var view IdentityAgentMandateDelegationView
	if err != nil || json.Unmarshal(raw, &view) != nil || view.ParentMandateID != testAgentMandateID || view.Depth != 1 ||
		view.DelegatedByIssuerID != "agent.example" || view.Replayed {
		t.Fatalf("delegation %s %v", raw, err)
	}
	raw, err = client.Identity.AgentMandates.GetChain(ctx, testAgentChildMandateID)
	var chainView IdentityAgentMandateChainView
	if err != nil || json.Unmarshal(raw, &chainView) != nil || len(chainView.Ancestors) != 1 || chainView.Ancestors[0].DelegatedByIssuerID != nil {
		t.Fatalf("chain %s %v", raw, err)
	}
	if _, err = client.Identity.AgentMandates.List(ctx, IdentityAgentMandateListFilters{ParentMandateID: testAgentMandateID}); err != nil {
		t.Fatal(err)
	}
	sent := requests()
	var parentBody map[string]json.RawMessage
	if json.Unmarshal(sent[0].Body, &parentBody) != nil || string(parentBody["delegation"]) != `{"allowed":true,"maxDepth":2}` {
		t.Fatalf("parent %s", sent[0].Body)
	}
	var childBody map[string]json.RawMessage
	if sent[1].URI != testAgentMandates+"/"+testAgentMandateID+"/delegations" || json.Unmarshal(sent[1].Body, &childBody) != nil ||
		string(childBody["idempotencyKey"]) != `"deleg-test-0001"` || childBody["agentProof"] == nil || childBody["confirmation"] != nil ||
		string(childBody["agent"]) != `{"issuerId":"partner-agent.example"}` {
		t.Fatalf("child %s", sent[1].Body)
	}
	if sent[2].URI != testAgentMandates+"/"+testAgentChildMandateID+"/chain" || sent[3].URI != testAgentMandates+"?parentMandateId="+testAgentMandateID {
		t.Fatalf("requests %+v", sent)
	}
	reads := childRequest
	reads.Mandate.Limits = IdentityAgentMandateLimits{}
	reads.Mandate.Actions = []IdentityAgentMandateAction{{Code: "account.balance_read"}}
	if _, err = client.Identity.AgentMandates.CreateDelegation(ctx, testAgentMandateID, reads); err != nil {
		t.Fatal(err)
	}
	childBody = nil
	if json.Unmarshal(requests()[4].Body, &childBody) != nil || childBody["limits"] != nil {
		t.Fatalf("no-money delegation %s", requests()[4].Body)
	}
	// The no-money rule applies to a delegation as to a create.
	noLimits := childRequest
	noLimits.Mandate.Limits = IdentityAgentMandateLimits{}
	unsigned := childRequest
	unsigned.AgentProof = &IdentityAgentProof{}
	for name, request := range map[string]IdentityAgentMandateDelegationRequest{"no limits": noLimits, "no signature": unsigned} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.AgentMandates.CreateDelegation(ctx, testAgentMandateID, request)
		expectLocalError(t, name, err, recorded())
	}
}

func TestIdentityAgentMandateDelegationRefusesBeforeSending(t *testing.T) {
	ctx := context.Background()
	valid := IdentityAgentMandateDelegationRequest{
		Mandate:        testAgentMandateRequest(),
		AgentProof:     &IdentityAgentProof{HTTPSignature: testAgentSignature()},
		IdempotencyKey: "deleg-test-0001",
	}
	for name, test := range map[string]struct {
		change  func(*IdentityAgentMandateDelegationRequest)
		message string
	}{
		"no proof":     {func(r *IdentityAgentMandateDelegationRequest) { r.AgentProof = nil }, "agentProof is required"},
		"no key":       {func(r *IdentityAgentMandateDelegationRequest) { r.IdempotencyKey = "" }, "idempotencyKey is required"},
		"confirmation": {func(r *IdentityAgentMandateDelegationRequest) { r.Mandate.Confirmation = testAgentConfirmation() }, "confirmation is not accepted"},
		"depth": {func(r *IdentityAgentMandateDelegationRequest) {
			r.Mandate.Delegation = &IdentityAgentMandateDelegation{Allowed: true, MaxDepth: 4}
		}, "delegation.maxDepth must be an integer from 1 to 3"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request := valid
		test.change(&request)
		_, err := client.Identity.AgentMandates.CreateDelegation(ctx, testAgentMandateID, request)
		expectLocalError(t, name, err, recorded())
		if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, delegation := range map[string]IdentityAgentMandateDelegation{
		"allowed without depth": {Allowed: true},
		"depth without allowed": {MaxDepth: 1},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request := testAgentMandateRequest()
		request.Delegation = &delegation
		_, err := client.Identity.AgentMandates.Create(ctx, request)
		expectLocalError(t, name, err, recorded())
	}
}

func TestIdentityAgentNoMoneyMandate(t *testing.T) {
	view := `{"id":"` + testAgentMandateID + `","status":"active","limits":{"perTransactionMax":null,"totalMax":null,"currency":null,"maxCount":null}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+view+`}`)
	})
	ctx := context.Background()
	request := testAgentMandateRequest()
	request.Limits = IdentityAgentMandateLimits{}
	request.Actions = []IdentityAgentMandateAction{{Code: "account.balance_read"}, {Code: "account.transactions_read"}}
	raw, err := client.Identity.AgentMandates.Create(ctx, request)
	var answer struct {
		Limits IdentityAgentMandateLimitsView `json:"limits"`
	}
	if err != nil || json.Unmarshal(raw, &answer) != nil || answer.Limits.PerTransactionMax != nil || answer.Limits.Currency != nil {
		t.Fatalf("create %s %v", raw, err)
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(requests()[0].Body, &body) != nil || body["limits"] != nil {
		t.Fatalf("body %s", requests()[0].Body)
	}
	request.Limits = IdentityAgentMandateLimits{MaxCount: 5}
	if _, err = client.Identity.AgentMandates.Create(ctx, request); err != nil {
		t.Fatal(err)
	}
	body = nil
	if json.Unmarshal(requests()[1].Body, &body) != nil || string(body["limits"]) != `{"maxCount":5}` {
		t.Fatalf("count only %s", requests()[1].Body)
	}
	reads := []IdentityAgentMandateAction{{Code: "account.balance_read"}}
	for name, change := range map[string]func(*IdentityAgentMandateCreateRequest){
		"no limits, no actions":  func(r *IdentityAgentMandateCreateRequest) { r.Limits = IdentityAgentMandateLimits{} },
		"count only, no actions": func(r *IdentityAgentMandateCreateRequest) { r.Limits = IdentityAgentMandateLimits{MaxCount: 5} },
		"currency only": func(r *IdentityAgentMandateCreateRequest) {
			r.Limits = IdentityAgentMandateLimits{Currency: "TRY"}
			r.Actions = reads
		},
		"custom action": func(r *IdentityAgentMandateCreateRequest) {
			r.Limits = IdentityAgentMandateLimits{}
			r.Actions = []IdentityAgentMandateAction{{Code: "custom:read_points"}}
		},
		"unknown catalog code": func(r *IdentityAgentMandateCreateRequest) {
			r.Limits = IdentityAgentMandateLimits{}
			r.Actions = []IdentityAgentMandateAction{{Code: "account.unknown_read"}}
		},
		"confirmation above": func(r *IdentityAgentMandateCreateRequest) {
			r.Limits = IdentityAgentMandateLimits{}
			r.Actions = reads
			r.ConfirmationAbove = "0"
		},
		"velocity amount": func(r *IdentityAgentMandateCreateRequest) {
			r.Limits = IdentityAgentMandateLimits{}
			r.Actions = reads
			r.Velocity = []IdentityAgentMandateVelocity{{WindowSeconds: 3600, MaxAmount: "1000"}}
		},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request := testAgentMandateRequest()
		change(&request)
		_, err := client.Identity.AgentMandates.Create(ctx, request)
		expectLocalError(t, name, err, recorded())
	}
}

func TestIdentityAgentVerifyInclude(t *testing.T) {
	answer := strings.TrimSuffix(testAgentVerification, "}") + `,"trust":{"publisher":"verified","session":{"status":"not_presented"},"bodyBound":false,` +
		`"userConfirmed":false,"history":{"firstSeenAt":"2026-11-01T00:00:00.000Z","verifications30d":12,"failedProofs30d":1}},` +
		`"agentHistory":{"issuerId":"agent.example","firstSeenAt":"2026-11-01T00:00:00.000Z","lastSeenAt":"2026-12-07T09:00:00.000Z",` +
		`"last24h":{"verifications":2,"failedProofs":0},"last30d":{"verifications":12,"failedProofs":1},"windowCapped":false}}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, _ int) {
		productJSON(w, 200, `{"success":true,"data":`+answer+`}`)
	})
	ctx := context.Background()
	request := IdentityAgentVerifyRequest{
		AgentProof: &IdentityAgentProof{HTTPSignature: testAgentSignature()}, Surface: "mcp", IdempotencyKey: "verify-test-0001",
		Include: []string{"trust", "agentHistory"},
	}
	raw, err := client.Identity.Agents.Verify(ctx, request)
	var view IdentityAgentVerifyResultView
	if err != nil || json.Unmarshal(raw, &view) != nil || view.Trust == nil || view.Trust.Publisher != "verified" ||
		view.Trust.Session.Status != "not_presented" || view.Trust.History.Verifications30d != 12 || view.AgentHistory == nil ||
		view.AgentHistory.Last30d.FailedProofs != 1 {
		t.Fatalf("verify %s %v", raw, err)
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(requests()[0].Body, &body) != nil || string(body["include"]) != `["trust","agentHistory"]` {
		t.Fatalf("body %s", requests()[0].Body)
	}
	for name, include := range map[string][]string{
		"unknown": {"score"},
		"three":   {"trust", "agentHistory", "trust"},
		"twice":   {"trust", "trust"},
	} {
		client, recorded := newProductClient(t, 0, nil)
		request.Include = include
		_, err := client.Identity.Agents.Verify(ctx, request)
		expectLocalError(t, name, err, recorded())
	}
}

func TestIdentityAgentIssuerHistory(t *testing.T) {
	detail := `{"issuerId":"agent.example/v1:bot@x","keyId":null,"firstSeenAt":null,"lastSeenAt":null,"last24h":{"verifications":0,"failedProofs":0},` +
		`"last30d":{"verifications":0,"failedProofs":0},"windowCapped":false,"mandateRefusals":{"last24h":{},"last30d":{"total_limit":2}},` +
		`"invalidConfirmations":{"last24h":0,"last30d":1},"sessionsEnded":{"last24h":{},"last30d":{"logout":3}},"computedAt":"2026-12-08T10:00:00.000Z"}`
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 2 {
			productJSON(w, 404, `{"success":false,"code":"identity.agent_history.issuer_not_found","message":"Agent issuer not found."}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":`+detail+`}`)
	})
	ctx := context.Background()
	raw, err := client.Identity.Agents.GetIssuerHistory(ctx, "agent.example/v1:bot@x")
	var view IdentityAgentHistoryDetail
	if err != nil || json.Unmarshal(raw, &view) != nil || view.MandateRefusals.Last30d["total_limit"] != 2 || view.SessionsEnded.Last30d["logout"] != 3 ||
		view.InvalidConfirmations.Last30d != 1 || view.FirstSeenAt != nil {
		t.Fatalf("history %s %v", raw, err)
	}
	if _, err = client.Identity.Agents.GetIssuerHistory(ctx, "agent.example", IdentityAgentIssuerHistoryOptions{KeyID: "kid-test"}); err != nil {
		t.Fatal(err)
	}
	_, err = client.Identity.Agents.GetIssuerHistory(ctx, "unknown.example")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != IdentityAgentErrorCodeHistoryIssuerNotFound {
		t.Fatalf("not found %v", err)
	}
	sent := requests()
	// The same bytes as Node's encodeURIComponent("agent.example/v1:bot@x").
	if sent[0].URI != "/api/v1/identity/agents/issuers/agent.example%2Fv1%3Abot%40x/history" ||
		sent[1].URI != "/api/v1/identity/agents/issuers/agent.example/history?keyId=kid-test" {
		t.Fatalf("requests %+v", sent)
	}
	for name, call := range map[string]func(*Client) error{
		"issuer": func(c *Client) error { _, err := c.Identity.Agents.GetIssuerHistory(ctx, "bad issuer"); return err },
		// Decoded, these would hold a ".." part: refused by the escaped path check.
		"dot dot":      func(c *Client) error { _, err := c.Identity.Agents.GetIssuerHistory(ctx, ".."); return err },
		"dot dot part": func(c *Client) error { _, err := c.Identity.Agents.GetIssuerHistory(ctx, "a/../b"); return err },
		"key": func(c *Client) error {
			_, err := c.Identity.Agents.GetIssuerHistory(ctx, "agent.example", IdentityAgentIssuerHistoryOptions{KeyID: "bad key"})
			return err
		},
		"two options": func(c *Client) error {
			_, err := c.Identity.Agents.GetIssuerHistory(ctx, "agent.example", IdentityAgentIssuerHistoryOptions{}, IdentityAgentIssuerHistoryOptions{})
			return err
		},
	} {
		client, recorded := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), recorded())
	}
}

func TestIdentityAgentEndpointDomains(t *testing.T) {
	domain := `{"id":"1f2e3d4c-5b6a-4978-8a9b-0c1d2e3f4a5b","domain":"mcp.shop.example","createdBy":"api_key:mk_test","createdAt":"2026-12-08T10:00:00.000Z"}`
	answers := []string{`{"items":[` + domain + `],"maxItems":50}`, `{"added":true,"domain":` + domain + `}`, `{"removed":true,"domain":` + domain + `}`}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, 2)]+`}`)
	})
	ctx := context.Background()
	raw, err := client.Identity.Agents.ListEndpointDomains(ctx)
	var list IdentityAgentEndpointDomainList
	if err != nil || json.Unmarshal(raw, &list) != nil || len(list.Items) != 1 || list.MaxItems != 50 {
		t.Fatalf("list %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.AddEndpointDomain(ctx, IdentityAgentEndpointDomainRequest{Domain: "MCP.Shop.Example"})
	var change IdentityAgentEndpointDomainChange
	if err != nil || json.Unmarshal(raw, &change) != nil || !change.Added || change.Domain.Domain != "mcp.shop.example" {
		t.Fatalf("add %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.RemoveEndpointDomain(ctx, "1f2e3d4c-5b6a-4978-8a9b-0c1d2e3f4a5b")
	change = IdentityAgentEndpointDomainChange{}
	if err != nil || json.Unmarshal(raw, &change) != nil || !change.Removed {
		t.Fatalf("remove %s %v", raw, err)
	}
	sent := requests()
	if sent[0].Method != "GET" || sent[1].Method != "POST" || !sameJSON(sent[1].Body, `{"domain":"MCP.Shop.Example"}`) ||
		sent[2].Method != "DELETE" || sent[2].URI != "/api/v1/identity/agents/endpoint-domains/1f2e3d4c-5b6a-4978-8a9b-0c1d2e3f4a5b" || len(sent[2].Body) != 0 {
		t.Fatalf("requests %+v", sent)
	}
	for _, valid := range []string{"mcp.shop.example", "api.shop.example:8443", "shop.example.", "a-b.example:443", " mcp.shop.example "} {
		if reason := identityAgentEndpointDomainRejection(valid); reason != "" {
			t.Errorf("%q: %s", valid, reason)
		}
	}
	for raw, want := range map[string]string{
		"":                             "required",
		strings.Repeat("a", 261):       "too_long",
		"https://mcp.shop.example":     "scheme_not_allowed",
		"mcp.shop .example":            "whitespace_not_allowed",
		"*.shop.example":               "wildcard_not_allowed",
		"user@shop.example":            "userinfo_not_allowed",
		"shop.example/mcp":             "path_not_allowed",
		"[::1]":                        "ip_literal_not_allowed",
		"shop.example:0":               "invalid_port",
		"shop.example:65536":           "invalid_port",
		"shop.example:08443":           "invalid_port",
		"10.0.0.1":                     "ip_literal_not_allowed",
		"::1":                          "ip_literal_not_allowed",
		"localhost":                    "invalid_hostname",
		"-shop.example":                "invalid_hostname",
		"shop.123":                     "invalid_hostname",
		"sh_op.example":                "invalid_hostname",
		strings.Repeat("a", 64) + ".x": "invalid_hostname",
	} {
		if got := identityAgentEndpointDomainRejection(raw); got != want {
			t.Errorf("%q: %s, want %s", raw, got, want)
		}
	}
	for name, call := range map[string]func(*Client) error{
		"domain": func(c *Client) error {
			_, err := c.Identity.Agents.AddEndpointDomain(ctx, IdentityAgentEndpointDomainRequest{Domain: "*.shop.example"})
			return err
		},
		"domain id": func(c *Client) error { _, err := c.Identity.Agents.RemoveEndpointDomain(ctx, "domain-1"); return err },
	} {
		client, recorded := newProductClient(t, 0, nil)
		expectLocalError(t, name, call(client), recorded())
	}
}

func TestIdentityAgentPublisherDirectory(t *testing.T) {
	entry := `{"directoryId":"example-agent","displayName":"Example Agent","issuerId":"agent.example","signatureAgent":"https://agent.example",` +
		`"keyDirectoryUrl":"https://agent.example/.well-known/http-message-signatures-directory","status":"listed","enabled":true,` +
		`"issuerStatus":"active","updatedAt":"2026-12-08T10:00:00.000Z"}`
	answers := []string{`{"items":[` + entry + `]}`, `{"changed":true,"entry":` + entry + `}`, `{"changed":false,"directoryId":"example-agent"}`}
	client, requests := newProductClient(t, 0, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 3 {
			productJSON(w, 409, `{"success":false,"code":"identity.agent_publisher_directory.entry_suspended","message":"Suspended."}`)
			return
		}
		productJSON(w, 200, `{"success":true,"data":`+answers[min(call, 2)]+`}`)
	})
	ctx := context.Background()
	raw, err := client.Identity.Agents.ListPublisherDirectory(ctx)
	var directory IdentityAgentPublisherDirectory
	if err != nil || json.Unmarshal(raw, &directory) != nil || len(directory.Items) != 1 || !directory.Items[0].Enabled {
		t.Fatalf("list %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.EnablePublisherDirectoryEntry(ctx, "example-agent")
	var change IdentityAgentPublisherDirectoryChange
	if err != nil || json.Unmarshal(raw, &change) != nil || !change.Changed || change.Entry == nil || *change.Entry.IssuerStatus != "active" {
		t.Fatalf("enable %s %v", raw, err)
	}
	raw, err = client.Identity.Agents.DisablePublisherDirectoryEntry(ctx, "example-agent")
	change = IdentityAgentPublisherDirectoryChange{}
	if err != nil || json.Unmarshal(raw, &change) != nil || change.Changed || change.DirectoryID != "example-agent" {
		t.Fatalf("disable %s %v", raw, err)
	}
	_, err = client.Identity.Agents.EnablePublisherDirectoryEntry(ctx, "example-agent")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || apiErr.Code != IdentityAgentErrorCodePublisherDirectoryEntrySuspended {
		t.Fatalf("suspended %v", err)
	}
	sent := requests()
	if sent[1].Method != "POST" || sent[1].URI != "/api/v1/identity/agents/publisher-directory/example-agent/enable" ||
		sent[2].Method != "DELETE" || sent[2].URI != "/api/v1/identity/agents/publisher-directory/example-agent" {
		t.Fatalf("requests %+v", sent)
	}
	for _, id := range []string{"Example", "-agent", strings.Repeat("a", 65), "agent/x"} {
		client, recorded := newProductClient(t, 0, nil)
		_, err := client.Identity.Agents.EnablePublisherDirectoryEntry(ctx, id)
		expectLocalError(t, id, err, recorded())
	}
}

func TestIdentityAgentControlAnswerFields(t *testing.T) {
	var step IdentityAgentReservationStep
	var held IdentityAgentMandateReservation
	var row IdentityAgentReservationView
	var receipt IdentityAgentTransactionReceipt
	var policy IdentityAgentPolicyView
	for name, decode := range map[string]func() bool{
		"step": func() bool {
			return json.Unmarshal([]byte(`{"outcome":"parent_not_active","applied":false,"refusedByMandateId":"`+testAgentMandateID+`"}`), &step) == nil &&
				step.RefusedByMandateID == testAgentMandateID
		},
		"held": func() bool {
			return json.Unmarshal([]byte(`{"requested":true,"performed":true,"outcome":"issuer_inactive","refusedByMandateId":"`+testAgentMandateID+`"}`), &held) == nil &&
				held.RefusedByMandateID == testAgentMandateID
		},
		"row": func() bool {
			return json.Unmarshal([]byte(`{"id":"`+testAgentReservationID+`","status":"released","releaseReason":"mandate_revoked","delegatedFromMandateId":"`+
				testAgentChildMandateID+`"}`), &row) == nil && row.DelegatedFromMandateID == testAgentChildMandateID && *row.ReleaseReason == "mandate_revoked"
		},
		"receipt": func() bool {
			return json.Unmarshal([]byte(`{"chain":[{"mandateId":"`+testAgentMandateID+`","depth":0},{"mandateId":"`+testAgentChildMandateID+`","depth":1}]}`), &receipt) == nil &&
				len(receipt.Chain) == 2 && receipt.Chain[1].Depth == 1
		},
		"policy": func() bool {
			return json.Unmarshal([]byte(`{"policy":{"preset":"strict","version":3,"changedBy":"panel","changedAt":"2026-12-08T10:00:00.000Z",`+
				`"change":"emergency_stop","operationsSuspended":true,"reason":"suspected agent abuse"},"history":[]}`), &policy) == nil &&
				policy.Policy.Change == "emergency_stop" && *policy.Policy.OperationsSuspended
		},
	} {
		if !decode() {
			t.Errorf("%s does not decode", name)
		}
	}
}

func TestValidEscapedPath(t *testing.T) {
	for _, path := range []string{
		"/api/v1/identity/agents/issuers/agent.example%2Fv1%3Abot%40x/history",
		"/api/v1/identity/agents/issuers/agent.example/history",
		"/api/v1/identity/agents/issuers/a%2fb/history",
		// A URL-shaped issuer id is ONE encoded segment (same bytes as the other SDKs send).
		"/api/v1/identity/agents/issuers/https%3A%2F%2Fagent.example/history",
		"/api/v1/identity/agents/issuers/a%2F%2Fb/history",
	} {
		if err := validEscapedPath(path); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	for name, path := range map[string]string{
		"bad escape":         "/api/v1/identity/agents/issuers/a%2Gb/history",
		"lone percent":       "/api/v1/identity/agents/issuers/a%/history",
		"short escape":       "/api/v1/identity/agents/issuers/a%2",
		"dot dot encoded":    "/api/v1/identity/agents/issuers/%2E%2E/history",
		"dot dot in segment": "/api/v1/identity/agents/issuers/a%2F..%2Fb/history",
		"dot dot raw":        "/api/v1/identity/agents/issuers/../history",
		"double slash raw":   "/api/v1/identity/agents//history",
		"question mark":      "/api/v1/identity/agents/issuers/a%3Fb/history",
		"hash":               "/api/v1/identity/agents/issuers/a%23b/history",
		"backslash":          "/api/v1/identity/agents/issuers/a%5Cb/history",
		"control":            "/api/v1/identity/agents/issuers/a%0Ab/history",
		"delete":             "/api/v1/identity/agents/issuers/a%7Fb/history",
		"nul":                "/api/v1/identity/agents/issuers/a%00b/history",
		"not merchant api":   "/api/v1/auth/a%2Fb",
	} {
		if err := validEscapedPath(path); !errors.Is(err, ErrConfiguration) {
			t.Errorf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
}
