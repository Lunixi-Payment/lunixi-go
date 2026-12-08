package lunixi

import (
	"encoding/json"
	"slices"
)

// Identity (device and account-linking signals, agent verification and
// agent mandates) — /api/v1/identity/*. The browser fingerprint SDK uses the
// publishable key (/identity/sdk/init), which is not in IdentityRoutes. The
// agent routes accept an API key only (a dashboard session gets 403).

const (
	identityLiveSessions = "/api/v1/identity/live-sessions"
	identityAgents       = "/api/v1/identity/agents"
	identityMandates     = "/api/v1/identity/agent-mandates"
)

// identityAnalyzeFields are the body fields of analyze and analyzeSync; the
// nested objects are forwarded as given.
var identityAnalyzeFields = []string{"subjectType", "subjectId", "productContext", "integrationMode", "customer", "device", "session", "source", "account", "metadata", "paymentId"}

// IdentityAnalyzeFields returns the body fields of Analyze and AnalyzeSync.
func IdentityAnalyzeFields() []string { return slices.Clone(identityAnalyzeFields) }

// identityAgentVerifyFields are the body fields of agents.verify. The
// idempotency key travels in the body (idempotencyKey), not as an
// Idempotency-Key header.
var identityAgentVerifyFields = []string{"agentProof", "surface", "idempotencyKey", "mandateId", "amount", "currency", "subjectRef", "context", "consume"}

// identityAgentMandateCreateFields are the body fields of agentMandates.create.
var identityAgentMandateCreateFields = []string{"subject", "agent", "limits", "scope", "validFrom", "validUntil"}

var (
	identityAgentSurfaces                = []string{"api", "mcp"}
	identityAgentProductContexts         = []string{"live_session", "payment_form", "hosted_payment_form", "kyc", "direct_api", "manual_review", "simulation"}
	identityAgentClassifications         = []string{"none", "suspected_agent", "declared_unverified", "verified_agent", "verification_failed"}
	identityAgentMandateEvidenceStatuses = []string{"none", "valid", "exceeded", "expired", "revoked", "mismatch", "not_yet_valid"}
	identityAgentMandateStatuses         = []string{"active", "revoked", "exhausted", "expired"}
	identityAgentMandateReasonCodes      = []string{
		"subject_mismatch", "revoked", "expired", "not_yet_valid", "exhausted", "agent_mismatch", "context_not_allowed",
		"recipient_not_allowed", "currency_mismatch", "per_transaction_limit", "count_limit", "total_limit", "not_found",
	}
	identityAgentConsumptionSkipReasons = []string{"consume_not_requested", "mandate_not_provided", "agent_not_verified", "subject_ref_missing", "replay_unprotected"}
)

// IdentityAgentVerifyFields returns the body fields of Agents.Verify.
func IdentityAgentVerifyFields() []string { return slices.Clone(identityAgentVerifyFields) }

// IdentityAgentMandateCreateFields returns the body fields of
// AgentMandates.Create.
func IdentityAgentMandateCreateFields() []string {
	return slices.Clone(identityAgentMandateCreateFields)
}

// IdentityAgentSurfaces returns where the agent's request reached you
// (surface): api, mcp.
func IdentityAgentSurfaces() []string { return slices.Clone(identityAgentSurfaces) }

// IdentityAgentProductContexts returns the values of context.productContext
// (Agents.Verify) and scope.productContexts (a mandate).
func IdentityAgentProductContexts() []string { return slices.Clone(identityAgentProductContexts) }

// IdentityAgentClassifications returns the values of agent.classification.
// "none" means no agent proof (not "a human"); "verification_failed" is an
// answer, not an error.
func IdentityAgentClassifications() []string { return slices.Clone(identityAgentClassifications) }

// IdentityAgentMandateEvidenceStatuses returns the values of
// agent.mandate.status in the evidence.
func IdentityAgentMandateEvidenceStatuses() []string {
	return slices.Clone(identityAgentMandateEvidenceStatuses)
}

// IdentityAgentMandateStatuses returns the stored statuses of a mandate (the
// Status filter of AgentMandates.List).
func IdentityAgentMandateStatuses() []string { return slices.Clone(identityAgentMandateStatuses) }

// IdentityAgentMandateReasonCodes returns the values of agent.mandate.reason
// and mandateConsumption.outcome (besides "allowed").
func IdentityAgentMandateReasonCodes() []string { return slices.Clone(identityAgentMandateReasonCodes) }

// IdentityAgentConsumptionSkipReasons returns the values of
// mandateConsumption.skippedReason: why the mandate was not debited.
func IdentityAgentConsumptionSkipReasons() []string {
	return slices.Clone(identityAgentConsumptionSkipReasons)
}

// Error codes of the agent routes (APIError.Code).
const (
	IdentityAgentErrorCodeVerifyInvalidInput               = "identity.agent_verify.invalid_input"
	IdentityAgentErrorCodeVerifyProofTypeUnsupported       = "identity.agent_verify.proof_type_unsupported"
	IdentityAgentErrorCodeVerifyIdempotencyConflict        = "identity.agent_verify.idempotency_conflict"
	IdentityAgentErrorCodeVerifyInProgress                 = "identity.agent_verify.in_progress"
	IdentityAgentErrorCodeVerifyVerificationUnavailable    = "identity.agent_verify.verification_unavailable"
	IdentityAgentErrorCodeVerifySigningUnavailable         = "identity.agent_verify.signing_unavailable"
	IdentityAgentErrorCodeVerifyIdempotencyUnavailable     = "identity.agent_verify.idempotency_unavailable"
	IdentityAgentErrorCodeVerifyConsumptionUncertain       = "identity.agent_verify.consumption_uncertain"
	IdentityAgentErrorCodeVerifyMerchantDomainsUnavailable = "identity.agent_verify.merchant_domains_unavailable"
	IdentityAgentErrorCodeMandateInvalidInput              = "identity.agent_mandate.invalid_input"
	IdentityAgentErrorCodeMandateNotFound                  = "identity.agent_mandate.not_found"
)

// IdentityAgentErrorCodes returns every agent error code, in the Node SDK's
// order.
func IdentityAgentErrorCodes() []string {
	return []string{
		IdentityAgentErrorCodeVerifyInvalidInput, IdentityAgentErrorCodeVerifyProofTypeUnsupported,
		IdentityAgentErrorCodeVerifyIdempotencyConflict, IdentityAgentErrorCodeVerifyInProgress,
		IdentityAgentErrorCodeVerifyVerificationUnavailable, IdentityAgentErrorCodeVerifySigningUnavailable,
		IdentityAgentErrorCodeVerifyIdempotencyUnavailable, IdentityAgentErrorCodeVerifyConsumptionUncertain,
		IdentityAgentErrorCodeVerifyMerchantDomainsUnavailable, IdentityAgentErrorCodeMandateInvalidInput,
		IdentityAgentErrorCodeMandateNotFound,
	}
}

// identityRoutes is the single description of every identity route the SDK
// calls (the same table as the other Lunixi SDKs). The surface is
// bearer-only; the agent routes accept an API key only.
var identityRoutes = map[string]Route{
	"analyzeSync":     {Method: "POST", Path: identityLiveSessions + "/analyze-sync", Optional: identityAnalyzeFields},
	"analyze":         {Method: "POST", Path: identityLiveSessions + "/analyze", Optional: identityAnalyzeFields},
	"accountLinks":    {Method: "GET", Path: identityLiveSessions + "/:traceId/account-links"},
	"getSession":      {Method: "GET", Path: identityLiveSessions + "/:traceId"},
	"relatedSessions": {Method: "GET", Path: identityLiveSessions + "/:traceId/related-sessions", Query: []string{"limit"}},
	"timeline":        {Method: "GET", Path: identityLiveSessions + "/:traceId/timeline"},
	"topSources":      {Method: "GET", Path: identityLiveSessions + "/top-sources", Query: []string{"days", "limit"}},
	"listSessions":    {Method: "GET", Path: identityLiveSessions, Query: []string{"fingerprintId", "deviceId", "paymentId", "limit"}},
	"verifyAgent": {Method: "POST", Path: identityAgents + "/verify",
		Required: []string{"agentProof", "surface", "idempotencyKey"},
		Optional: []string{"mandateId", "amount", "currency", "subjectRef", "context", "consume"}},
	"createAgentMandate": {Method: "POST", Path: identityMandates,
		Required: []string{"subject", "agent", "limits", "validUntil"},
		Optional: []string{"scope", "validFrom"}},
	"getAgentMandate":    {Method: "GET", Path: identityMandates + "/:mandateId"},
	"listAgentMandates":  {Method: "GET", Path: identityMandates, Query: []string{"limit", "cursor", "status"}},
	"revokeAgentMandate": {Method: "POST", Path: identityMandates + "/:mandateId/revoke", Optional: []string{"reason"}},
}

// IdentityRoutes returns a copy of the identity route table, keyed by
// operation name.
func IdentityRoutes() map[string]Route { return cloneRoutes(identityRoutes) }

// identityAccountLinks is the part of an AccountLinks answer the helpers
// read.
type identityAccountLinks struct {
	LinkedAccounts []json.RawMessage `json:"linkedAccounts"`
	Sessions       []struct {
		LinkReasons []any `json:"linkReasons"`
	} `json:"sessions"`
}

// IsIdentityDeviceShared reports whether the device of an AccountLinks
// answer is shared by at least threshold accounts, counting the current one
// (linkedAccounts excludes it). A threshold below 2 is 2: a second account
// on the device trips it.
func IsIdentityDeviceShared(accountLinks json.RawMessage, threshold int) bool {
	var links identityAccountLinks
	_ = json.Unmarshal(accountLinks, &links)
	return len(links.LinkedAccounts)+1 >= max(2, threshold)
}

// IdentityLinkReasons returns the distinct linkReasons of an AccountLinks
// answer's sessions (same_device_cluster, same_fingerprint, …), in the
// order they first appear.
func IdentityLinkReasons(accountLinks json.RawMessage) []string {
	var links identityAccountLinks
	_ = json.Unmarshal(accountLinks, &links)
	reasons := []string{}
	for _, session := range links.Sessions {
		for _, reason := range session.LinkReasons {
			text, ok := reason.(string)
			if !ok {
				raw, _ := json.Marshal(reason)
				text = string(raw)
			}
			if !slices.Contains(reasons, text) {
				reasons = append(reasons, text)
			}
		}
	}
	return reasons
}
