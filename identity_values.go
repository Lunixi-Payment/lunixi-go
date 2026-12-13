package lunixi

import (
	"encoding/json"
	"slices"
)

// Identity (device and account-linking signals, agent verification, agent
// mandates, agent sessions and user confirmation keys) — /api/v1/identity/*. The browser fingerprint SDK uses the
// publishable key (/identity/sdk/init), which is not in IdentityRoutes. The
// agent routes accept an API key only (a dashboard session gets 403).

const (
	identityLiveSessions = "/api/v1/identity/live-sessions"
	identityAgents       = "/api/v1/identity/agents"
	identityMandates     = "/api/v1/identity/agent-mandates"
	identityConfirmKeys  = "/api/v1/identity/agent-confirmation-keys"
)

// identityAnalyzeFields are the body fields of analyze and analyzeSync; the
// nested objects are forwarded as given.
var identityAnalyzeFields = []string{"subjectType", "subjectId", "productContext", "integrationMode", "customer", "device", "session", "source", "account", "metadata", "paymentId", "requestNonce", "telemetry"}

// IdentityRequestNonceMaxLength is the longest requestNonce of Analyze and
// AnalyzeSync the gateway accepts.
const IdentityRequestNonceMaxLength = 200

// IdentityAnalyzeFields returns the body fields of Analyze and AnalyzeSync.
func IdentityAnalyzeFields() []string { return slices.Clone(identityAnalyzeFields) }

// identityAgentVerifyFields are the body fields of agents.verify. The
// idempotency key travels in the body (idempotencyKey), not as an
// Idempotency-Key header.
var identityAgentVerifyFields = []string{
	"agentProof", "surface", "idempotencyKey", "mandateId", "amount", "currency", "subjectRef", "context", "consume",
	"reserve", "reserveTtlSeconds", "action", "argumentsDigest", "sessionToken", "include",
}

// identityAgentVerifyContextFields are the fields of agents.verify context.
var identityAgentVerifyContextFields = []string{
	"toolName", "productContext", "recipientRef", "accountRef", "lookbackDays", "instrumentRef", "institutionRef",
}

// identityAgentReservationCommitFields are the body fields of
// agents.commitReservation (the reservation id is in the path).
var identityAgentReservationCommitFields = []string{
	"amount", "argumentsDigest", "idempotencyKey", "confirmation", "currency", "action", "recipientRef", "agentKeyId",
}

// identityAgentReservationChallengeFields are the body fields of
// agents.createReservationConfirmationChallenge (the reservation id is in the
// path; the body is optional).
var identityAgentReservationChallengeFields = []string{"recipientDisplay"}

// identityAgentMandateIntegrityFields are the fields of integrity of
// agentMandates.create.
var identityAgentMandateIntegrityFields = []string{"requireBodyBound"}

// identityAgentMandateActionFields are the fields of one actions[] entry of
// agentMandates.create.
var identityAgentMandateActionFields = []string{"code", "attributes", "limits", "requiresConfirmation", "requireBodyBound"}

var (
	// identityAgentConfirmationContextFields are the members of context of a
	// reservation challenge answer (recipientHash only when the hold has a
	// recipient).
	identityAgentConfirmationContextFields = []string{
		"typ", "v", "mandateId", "reservationId", "action", "amount", "currency", "recipientHash", "argumentsDigest",
		"agentIssuerId", "agentKeyId", "expiresAt",
	}
	// identityAgentConfirmationStatementFields are the members of statement of
	// a reservation challenge answer (recipient only when you sent
	// recipientDisplay).
	identityAgentConfirmationStatementFields = []string{"action", "amount", "currency", "recipient", "agentPublisher"}
)

// identityAgentReservationReleaseFields are the body fields of
// agents.releaseReservation (the reservation id is in the path).
var identityAgentReservationReleaseFields = []string{"idempotencyKey"}

// identityAgentReservationConfirmFields are the body fields of
// agents.confirmReservation (the reservation id is in the path).
var identityAgentReservationConfirmFields = []string{"confirmation", "idempotencyKey"}

var (
	// identityAgentSessionOpenFields are the body fields of agents.openSession.
	identityAgentSessionOpenFields = []string{
		"agentProof", "surface", "mandateId", "subjectRef", "idempotencyKey", "ttlSeconds", "idleTimeoutSeconds", "context",
	}
	// identityAgentSessionOpenContextFields are the fields of the
	// agents.openSession context.
	identityAgentSessionOpenContextFields = []string{"toolName"}
	// identityAgentSessionIntrospectFields are the body fields of
	// agents.introspectSession.
	identityAgentSessionIntrospectFields = []string{"sessionToken", "agentProof"}
	// identityAgentSessionRefreshFields are the body fields of
	// agents.refreshSession (the session id is in the path).
	identityAgentSessionRefreshFields = []string{"idempotencyKey", "ttlSeconds"}
	// identityAgentSessionEndFields are the body fields of agents.endSession
	// (the session id is in the path).
	identityAgentSessionEndFields = []string{"endReason"}
)

var (
	// identityAgentHTTPSignatureFields are the fields of
	// agentProof.httpSignature of agents.verify.
	identityAgentHTTPSignatureFields = []string{
		"signature", "signatureInput", "signatureAgent", "method", "authority", "path", "query", "contentDigest", "bodyDigest",
	}
	// identityAgentConfirmationFields are the fields of confirmation (the
	// passkey assertion) of agentMandates.create and agents.commitReservation.
	identityAgentConfirmationFields = []string{"type", "challengeId", "credentialId", "clientDataJSON", "authenticatorData", "signature"}
	// identityAgentConfirmationKeyRegisterFields are the body fields of
	// agentConfirmationKeys.register.
	identityAgentConfirmationKeyRegisterFields = []string{"subject", "credentialId", "publicKey", "algorithm", "rpId"}
	// identityAgentConfirmationKeyPublicKeyFields are the members of
	// publicKey (a public JWK) of agentConfirmationKeys.register.
	identityAgentConfirmationKeyPublicKeyFields = []string{"kty", "crv", "x", "y", "n", "e", "alg", "use", "kid"}
)

// identityAgentMandateCreateFields are the body fields of agentMandates.create
// (agentMandates.createConfirmationChallenge takes the same body without
// confirmation).
var identityAgentMandateCreateFields = []string{
	"subject", "agent", "limits", "scope", "validFrom", "validUntil", "actions", "tools", "audience", "velocity", "confirmationAbove",
	"integrity", "delegation", "confirmation",
}

var (
	// limits is optional: a mandate whose actions all move no money may leave
	// it out (the server decides; see AgentMandates.Create).
	identityAgentMandateCreateRequired = []string{"subject", "agent", "validUntil"}
	identityAgentMandateCreateOptional = []string{
		"limits", "scope", "validFrom", "actions", "tools", "audience", "velocity", "confirmationAbove", "integrity", "delegation",
	}
)

var (
	// identityAgentMandateDelegationFields are the fields of delegation of
	// agentMandates.create.
	identityAgentMandateDelegationFields = []string{"allowed", "maxDepth"}
	// identityAgentDelegationCreateFields are the body fields of
	// agentMandates.createDelegation: the create fields without confirmation,
	// plus the delegating agent's proof and the idempotency key.
	identityAgentDelegationCreateFields = []string{
		"subject", "agent", "limits", "scope", "validFrom", "validUntil", "actions", "tools", "audience", "velocity", "confirmationAbove",
		"integrity", "delegation", "agentProof", "idempotencyKey",
	}
	// identityAgentRevokeAllFields are the body fields of
	// agentMandates.revokeAll (exactly one of subjectRef and issuerId).
	identityAgentRevokeAllFields = []string{"subjectRef", "issuerId", "reason"}
	// identityAgentMandateSearchFields are the body fields of
	// agentMandates.search (subjectRef required).
	identityAgentMandateSearchFields = []string{"subjectRef", "status", "issuerId", "limit", "cursor"}
	// identityAgentEmergencyStopFields are the body fields of
	// agents.setEmergencyStop.
	identityAgentEmergencyStopFields = []string{"suspended", "reason"}
	// identityAgentEndpointDomainFields are the body fields of
	// agents.addEndpointDomain.
	identityAgentEndpointDomainFields = []string{"domain"}
)

var (
	identityAgentSurfaces                = []string{"api", "mcp"}
	identityAgentProductContexts         = []string{"live_session", "payment_form", "hosted_payment_form", "kyc", "direct_api", "manual_review", "simulation"}
	identityAgentClassifications         = []string{"none", "suspected_agent", "declared_unverified", "verified_agent", "verification_failed"}
	identityAgentMandateEvidenceStatuses = []string{"none", "valid", "exceeded", "expired", "revoked", "mismatch", "not_yet_valid"}
	identityAgentMandateStatuses         = []string{"active", "revoked", "exhausted", "expired"}
	identityAgentMandateReasonCodes      = []string{
		"subject_mismatch", "revoked", "expired", "not_yet_valid", "exhausted", "agent_mismatch", "context_not_allowed",
		"recipient_not_allowed", "currency_mismatch", "per_transaction_limit", "count_limit", "total_limit", "not_found",
		"action_not_allowed", "tool_not_allowed", "audience_mismatch", "amount_missing", "data_scope_not_allowed",
		"instrument_not_allowed", "institution_not_allowed", "action_per_transaction_limit", "action_count_limit",
		"action_total_limit", "velocity_amount_limit", "velocity_count_limit", "confirmation_required", "body_not_bound",
		"agent_operations_suspended", "issuer_inactive", "parent_not_active", "amount_not_allowed",
	}
	identityAgentConsumptionSkipReasons = []string{
		"consume_not_requested", "mandate_not_provided", "agent_not_verified", "subject_ref_missing", "replay_unprotected",
		"session_not_active", "session_binding_mismatch", "session_limit", "catalog_version_unsupported", "agent_operations_suspended",
	}
	identityAgentReservationOutcomes = []string{
		"committed", "released", "reservation_expired", "reservation_committed", "reservation_released", "amount_mismatch", "arguments_mismatch",
		"confirmation_required", "confirmation_invalid", "confirmed", "currency_mismatch", "action_mismatch", "recipient_mismatch",
		"agent_key_mismatch", "agent_operations_suspended", "issuer_inactive", "parent_not_active",
	}
	identityAgentReservationReleaseReasons = []string{"requested", "expired", "subject_erased", "mandate_revoked"}
	identityAgentReservationStatuses       = []string{"reserved", "committed", "released", "expired", "rejected"}
	identityAgentRecommendationDecisions   = []string{"allow", "deny", "require_confirmation"}
	identityAgentPolicyPresets             = []string{"strict", "balanced", "observe"}
	identityAgentRecommendationReasonCodes = []string{
		"agent_proof_failed", "agent_proof_missing", "mandate_not_provided", "mandate_refused", "confirmation_required",
		"session_not_active", "session_binding_mismatch", "body_not_bound", "agent_operations_suspended",
	}
	identityAgentConfirmationAlgorithms  = []string{"ES256", "RS256", "EdDSA"}
	identityAgentConfirmationKeyStatuses = []string{"active", "revoked"}
	identityAgentContentDigestAlgorithms = []string{"sha-256", "sha-512"}
	identityAgentConfirmationReasonCodes = []string{
		"challenge_not_found", "challenge_used", "challenge_expired", "challenge_purpose_mismatch", "challenge_binding_mismatch",
		"key_not_found", "key_revoked", "client_data_malformed", "client_data_type_mismatch", "client_data_challenge_mismatch",
		"origin_not_allowed", "authenticator_data_malformed", "rp_id_hash_mismatch", "user_not_present", "user_not_verified",
		"signature_invalid", "sign_count_regressed",
	}
	identityAgentContentDigestReasonCodes = []string{
		"signature_content_digest_missing", "signature_content_digest_malformed", "signature_content_digest_algorithm_unsupported",
		"signature_body_digest_missing", "signature_body_digest_malformed", "signature_content_digest_algorithm_mismatch",
		"signature_content_digest_mismatch",
	}
	identityAgentActionNatures    = []string{"money_movement", "commitment", "setting_change", "data_read", "access"}
	identityAgentActionLimitForms = []string{"amount", "count", "data_scope", "allow_list"}
	identityAgentActionRisks      = []string{"low", "medium", "high"}
	identityAgentActionFamilies   = []string{
		"account", "transfer", "payee", "card", "payment", "wallet", "loan", "investment", "insurance", "open_banking", "commercial", "profile", "support",
		"auth",
	}
	identityAgentActions = []string{
		"account.balance_read", "account.transactions_read", "account.statement_read", "account.details_read", "account.open", "account.close",
		"transfer.internal", "transfer.havale", "transfer.eft", "transfer.fast", "transfer.swift", "transfer.easy_address", "transfer.bulk",
		"payee.add", "payee.remove", "payee.standing_order_create", "payee.auto_payment_create", "payee.scheduled_transfer_create",
		"card.virtual_create", "card.status_change", "card.limit_change", "card.usage_settings_change", "card.installment",
		"card.cash_advance", "card.debt_payment",
		"payment.card", "payment.wallet", "payment.qr", "payment.bill", "payment.tax", "payment.institution", "payment.lottery", "payment.donation",
		"wallet.transfer", "wallet.withdraw_iban", "wallet.top_up", "wallet.points_spend",
		"loan.application", "loan.offer_read", "loan.drawdown", "loan.early_repayment", "loan.restructure", "loan.overdraft_limit_change",
		"investment.time_deposit_open", "investment.time_deposit_break", "investment.fund_trade", "investment.equity_trade",
		"investment.bond_trade", "investment.fx_trade", "investment.gold_trade", "investment.order_cancel",
		"insurance.quote_read", "insurance.policy_purchase", "insurance.policy_cancel", "insurance.pension_contribution_change",
		"open_banking.account_consent_grant", "open_banking.payment_consent_grant", "open_banking.consent_revoke",
		"commercial.cheque_book_request", "commercial.letter_of_guarantee", "commercial.collection", "commercial.supplier_payment",
		"commercial.payroll_payment",
		"profile.contact_change", "profile.credential_change", "profile.limit_setting_change", "profile.notification_change",
		"support.ticket_create", "support.dispute_create", "support.document_request",
		"auth.login", "auth.token_refresh", "auth.logout", "auth.signup", "auth.password_reset", "auth.session_list",
	}

	identityAgentSessionStatuses            = []string{"active", "ended", "expired"}
	identityAgentSessionLookupStatuses      = []string{"active", "ended", "expired", "not_found"}
	identityAgentSessionEndReasons          = []string{"logout", "mandate_revoked", "subject_erased", "expired", "idle_timeout", "ended_by_merchant"}
	identityAgentSessionRequestedEndReasons = []string{"logout", "ended_by_merchant"}
	identityAgentSessionBindings            = []string{"matched", "issuer_mismatch", "key_mismatch", "proof_failed", "proof_missing"}

	identityAgentVerifyIncludeValues      = []string{"trust", "agentHistory"}
	identityAgentTrustPublisherStates     = []string{"verified", "unverified", "failed"}
	identityAgentRevokeAllSelectors       = []string{"subject", "issuer"}
	identityAgentDelegationRefusalReasons = []string{
		"not_subset", "exceeds_parent", "looser_than_parent", "currency_mismatch", "before_parent", "after_parent",
		"differs_from_parent", "not_allowed", "exceeds_max_depth", "same_issuer", "subject_mismatch", "parent_not_active",
		"agent_operations_suspended", "issuer_inactive", "issuer_not_registered", "issuer_mismatch", "not_supported",
	}
	identityAgentEndpointDomainRejections = []string{
		"required", "too_long", "scheme_not_allowed", "path_not_allowed", "wildcard_not_allowed", "userinfo_not_allowed",
		"whitespace_not_allowed", "ip_literal_not_allowed", "invalid_port", "invalid_hostname",
	}
	identityAgentPublisherDirectoryStatuses = []string{"listed", "suspended"}

	identityAgentTrustFields          = []string{"publisher", "session", "bodyBound", "userConfirmed", "history"}
	identityAgentTrustSessionStatuses = []string{"active", "ended", "expired", "not_found", "not_presented", "not_opened"}
	identityAgentHistoryFields        = []string{"issuerId", "firstSeenAt", "lastSeenAt", "last24h", "last30d", "windowCapped"}
	identityAgentIssuerHistoryFields  = []string{
		"issuerId", "firstSeenAt", "lastSeenAt", "last24h", "last30d", "windowCapped", "keyId", "mandateRefusals",
		"invalidConfirmations", "sessionsEnded", "computedAt",
	}
	identityAgentMandateLimitsFields    = []string{"perTransactionMax", "totalMax", "currency", "maxCount"}
	identityAgentMandateChainLinkFields = []string{"id", "depth", "status", "agentIssuerId", "delegatedByIssuerId", "validUntil"}
	identityAgentRevokeAllResultFields  = []string{
		"selector", "mandatesRevoked", "alreadyRevoked", "reservationsReleased", "sessionsEnded", "processed", "hasMore", "batchLimit",
	}
	identityAgentPublisherDirectoryEntryFields = []string{
		"directoryId", "displayName", "issuerId", "signatureAgent", "keyDirectoryUrl", "status", "enabled", "issuerStatus", "updatedAt",
	}
)

// IdentityAgentTrustFields returns the members of trust in the answer of
// Agents.Verify with Include "trust".
func IdentityAgentTrustFields() []string { return slices.Clone(identityAgentTrustFields) }

// IdentityAgentTrustSessionStatuses returns the values of trust.session.status
// (not_presented: no session token was sent).
func IdentityAgentTrustSessionStatuses() []string {
	return slices.Clone(identityAgentTrustSessionStatuses)
}

// IdentityAgentHistoryFields returns the members of agentHistory in the answer
// of Agents.Verify with Include "agentHistory".
func IdentityAgentHistoryFields() []string { return slices.Clone(identityAgentHistoryFields) }

// IdentityAgentIssuerHistoryFields returns the members of the answer of
// Agents.GetIssuerHistory.
func IdentityAgentIssuerHistoryFields() []string {
	return slices.Clone(identityAgentIssuerHistoryFields)
}

// IdentityAgentMandateLimitsFields returns the members of limits of a mandate.
func IdentityAgentMandateLimitsFields() []string {
	return slices.Clone(identityAgentMandateLimitsFields)
}

// IdentityAgentMandateChainLinkFields returns the members of one link of
// AgentMandates.GetChain (ancestors and children).
func IdentityAgentMandateChainLinkFields() []string {
	return slices.Clone(identityAgentMandateChainLinkFields)
}

// IdentityAgentRevokeAllResultFields returns the members of the answer of
// AgentMandates.RevokeAll.
func IdentityAgentRevokeAllResultFields() []string {
	return slices.Clone(identityAgentRevokeAllResultFields)
}

// IdentityAgentPublisherDirectoryEntryFields returns the members of one entry
// of Agents.ListPublisherDirectory.
func IdentityAgentPublisherDirectoryEntryFields() []string {
	return slices.Clone(identityAgentPublisherDirectoryEntryFields)
}

const (
	// IdentityAgentRevokeAllBatchLimit is the most mandates one
	// AgentMandates.RevokeAll call handles; call again while hasMore is true.
	IdentityAgentRevokeAllBatchLimit = 500
	// IdentityAgentDelegationMinDepth and IdentityAgentDelegationMaxDepth
	// bound delegation.maxDepth (the root mandate is depth 0).
	IdentityAgentDelegationMinDepth = 1
	IdentityAgentDelegationMaxDepth = 3
	// IdentityAgentEndpointDomainMax is the most agent endpoint domains
	// per account.
	IdentityAgentEndpointDomainMax = 50
)

// IdentityAgentVerifyIncludeValues returns the values of Include of
// Agents.Verify: trust (the trust layers named separately) and agentHistory
// (facts about the publisher at your account).
func IdentityAgentVerifyIncludeValues() []string {
	return slices.Clone(identityAgentVerifyIncludeValues)
}

// IdentityAgentTrustPublisherStates returns the values of trust.publisher:
// "verified" means the publisher's signature checked out, not that the agent
// is trustworthy.
func IdentityAgentTrustPublisherStates() []string {
	return slices.Clone(identityAgentTrustPublisherStates)
}

// IdentityAgentRevokeAllSelectors returns the values of selector in the
// answer of AgentMandates.RevokeAll.
func IdentityAgentRevokeAllSelectors() []string {
	return slices.Clone(identityAgentRevokeAllSelectors)
}

// IdentityAgentDelegationRefusalReasons returns the known values of
// details.reason of the 400 identity.agent_mandate.delegation_refused
// (AgentMandates.CreateDelegation; details.field names the body field). A
// failed agentProof carries the verification reason instead, so the list is
// not closed.
func IdentityAgentDelegationRefusalReasons() []string {
	return slices.Clone(identityAgentDelegationRefusalReasons)
}

// IdentityAgentEndpointDomainRejections returns the values of details.reason
// of the 400 identity.agent_endpoint_domain.invalid_input (the SDK refuses
// the same domains before sending).
func IdentityAgentEndpointDomainRejections() []string {
	return slices.Clone(identityAgentEndpointDomainRejections)
}

// IdentityAgentPublisherDirectoryStatuses returns the statuses of a shared
// publisher directory entry.
func IdentityAgentPublisherDirectoryStatuses() []string {
	return slices.Clone(identityAgentPublisherDirectoryStatuses)
}

// IdentityAgentReservationReleaseReasons returns the values of
// releaseReason of a released hold (mandate_revoked: the mandate or one of its
// ancestors was revoked).
func IdentityAgentReservationReleaseReasons() []string {
	return slices.Clone(identityAgentReservationReleaseReasons)
}

// IdentityAgentMandateDelegationFields returns the fields of delegation of
// AgentMandates.Create.
func IdentityAgentMandateDelegationFields() []string {
	return slices.Clone(identityAgentMandateDelegationFields)
}

// IdentityAgentDelegationCreateFields returns the body fields of
// AgentMandates.CreateDelegation.
func IdentityAgentDelegationCreateFields() []string {
	return slices.Clone(identityAgentDelegationCreateFields)
}

// IdentityAgentRevokeAllFields returns the body fields of
// AgentMandates.RevokeAll.
func IdentityAgentRevokeAllFields() []string {
	return slices.Clone(identityAgentRevokeAllFields)
}

// IdentityAgentMandateSearchFields returns the body fields of
// AgentMandates.Search.
func IdentityAgentMandateSearchFields() []string {
	return slices.Clone(identityAgentMandateSearchFields)
}

// IdentityAgentEmergencyStopFields returns the body fields of
// Agents.SetEmergencyStop.
func IdentityAgentEmergencyStopFields() []string {
	return slices.Clone(identityAgentEmergencyStopFields)
}

// IdentityAgentEndpointDomainFields returns the body fields of
// Agents.AddEndpointDomain.
func IdentityAgentEndpointDomainFields() []string {
	return slices.Clone(identityAgentEndpointDomainFields)
}

// IdentityAgentActionCatalogVersion is the version of the agent action
// catalog these SDK constants describe. A mandate stores the catalog version
// it was created with (actionCatalogVersion). Version 2 added the auth family
// (login, token refresh, logout, signup, password reset, session list) and
// the access nature; a mandate created before version 2 cannot open agent
// sessions (skip reason catalog_version_unsupported).
const IdentityAgentActionCatalogVersion = 2

// IdentityAgentActionFamilies returns the action families of catalog
// version 2 (accounts, transfers, payees, cards, payments, wallet, loans,
// investments, insurance, open banking, commercial, profile and security,
// support, auth).
func IdentityAgentActionFamilies() []string { return slices.Clone(identityAgentActionFamilies) }

// IdentityAgentActions returns the action codes of catalog version 2, each
// "<family>.<type>" (transfer.fast). The list is not closed: an unknown
// "<family>.<type>" code and a "custom:<name>" code are accepted too (the
// server treats them with the most cautious attributes unless the mandate
// gives its own).
func IdentityAgentActions() []string { return slices.Clone(identityAgentActions) }

// IdentityAgentActionNatures returns the values of an action's
// attributes.nature (access: the auth family, limited by count only).
func IdentityAgentActionNatures() []string { return slices.Clone(identityAgentActionNatures) }

// IdentityAgentActionLimitForms returns the values of an action's
// attributes.limitForms.
func IdentityAgentActionLimitForms() []string { return slices.Clone(identityAgentActionLimitForms) }

// IdentityAgentActionRisks returns the values of an action's
// attributes.risk.
func IdentityAgentActionRisks() []string { return slices.Clone(identityAgentActionRisks) }

// IdentityAgentReservationOutcomes returns the values of outcome in the
// answer of Agents.CommitReservation, Agents.ConfirmReservation and
// Agents.ReleaseReservation.
func IdentityAgentReservationOutcomes() []string {
	return slices.Clone(identityAgentReservationOutcomes)
}

// IdentityAgentReservationStatuses returns the values of reservationStatus
// (an open reservation past its expiry is "expired").
func IdentityAgentReservationStatuses() []string {
	return slices.Clone(identityAgentReservationStatuses)
}

// IdentityAgentRecommendationDecisions returns the values of
// recommendation.decision in the answer of Agents.Verify (present only when
// you chose an agent policy in the panel) and of the Recommendation filter of
// Agents.ListVerifications. A recommendation is advice about the agent's
// call, not a payment or fraud decision: your own rule decides.
func IdentityAgentRecommendationDecisions() []string {
	return slices.Clone(identityAgentRecommendationDecisions)
}

// IdentityAgentPolicyPresets returns the agent policies you can choose in
// the panel (recommendation.policy, Agents.GetPolicy).
func IdentityAgentPolicyPresets() []string { return slices.Clone(identityAgentPolicyPresets) }

// IdentityAgentRecommendationReasonCodes returns the values of
// recommendation.reasonCodes (and wouldDecideReasonCodes). mandate_refused
// comes with the mandate's own reason (IdentityAgentMandateReasonCodes()).
func IdentityAgentRecommendationReasonCodes() []string {
	return slices.Clone(identityAgentRecommendationReasonCodes)
}

// IdentityAgentConfirmationReasonCodes returns why a passkey confirmation was
// not accepted: details.reason of the 400
// identity.agent_mandate.confirmation_invalid (AgentMandates.Create) and
// confirmationReason of a commit with outcome confirmation_invalid.
func IdentityAgentConfirmationReasonCodes() []string {
	return slices.Clone(identityAgentConfirmationReasonCodes)
}

// IdentityAgentConfirmationAlgorithms returns the values of Algorithm in
// AgentConfirmationKeys.Register (WebAuthn COSE -7, -257, -8).
func IdentityAgentConfirmationAlgorithms() []string {
	return slices.Clone(identityAgentConfirmationAlgorithms)
}

// IdentityAgentConfirmationKeyStatuses returns the statuses of a
// confirmation key (the Status filter of AgentConfirmationKeys.List).
func IdentityAgentConfirmationKeyStatuses() []string {
	return slices.Clone(identityAgentConfirmationKeyStatuses)
}

// IdentityAgentContentDigestAlgorithms returns the Content-Digest algorithms
// accepted for agentProof.httpSignature.bodyDigest (bodyDigestAlgorithm of
// the answer).
func IdentityAgentContentDigestAlgorithms() []string {
	return slices.Clone(identityAgentContentDigestAlgorithms)
}

// IdentityAgentContentDigestReasonCodes returns the agent.reasonCodes given
// when the agent's signature covers content-digest and the body could not be
// bound to it (bodyBound false).
func IdentityAgentContentDigestReasonCodes() []string {
	return slices.Clone(identityAgentContentDigestReasonCodes)
}

// IdentityAgentVerifyFields returns the body fields of Agents.Verify.
func IdentityAgentVerifyFields() []string { return slices.Clone(identityAgentVerifyFields) }

// IdentityAgentSessionOpenFields returns the body fields of
// Agents.OpenSession.
func IdentityAgentSessionOpenFields() []string { return slices.Clone(identityAgentSessionOpenFields) }

// IdentityAgentSessionOpenContextFields returns the fields of the
// Agents.OpenSession context.
func IdentityAgentSessionOpenContextFields() []string {
	return slices.Clone(identityAgentSessionOpenContextFields)
}

// IdentityAgentSessionIntrospectFields returns the body fields of
// Agents.IntrospectSession.
func IdentityAgentSessionIntrospectFields() []string {
	return slices.Clone(identityAgentSessionIntrospectFields)
}

// IdentityAgentSessionRefreshFields returns the body fields of
// Agents.RefreshSession.
func IdentityAgentSessionRefreshFields() []string {
	return slices.Clone(identityAgentSessionRefreshFields)
}

// IdentityAgentSessionEndFields returns the body fields of Agents.EndSession.
func IdentityAgentSessionEndFields() []string { return slices.Clone(identityAgentSessionEndFields) }

// IdentityAgentSessionStatuses returns the stored statuses of an agent
// session (the Status filter of AgentMandates.ListSessions). An active
// session past its expiry or idle timeout reads expired.
func IdentityAgentSessionStatuses() []string { return slices.Clone(identityAgentSessionStatuses) }

// IdentityAgentSessionLookupStatuses returns the values of session.status in
// the answer of Agents.IntrospectSession and of Agents.Verify with
// SessionToken: a stored status or not_found (an unknown token and another
// merchant's token get the same answer).
func IdentityAgentSessionLookupStatuses() []string {
	return slices.Clone(identityAgentSessionLookupStatuses)
}

// IdentityAgentSessionEndReasons returns the values of a session's
// endReason.
func IdentityAgentSessionEndReasons() []string { return slices.Clone(identityAgentSessionEndReasons) }

// IdentityAgentSessionRequestedEndReasons returns the values you can send as
// EndReason to Agents.EndSession (the others are written by Lunixi).
func IdentityAgentSessionRequestedEndReasons() []string {
	return slices.Clone(identityAgentSessionRequestedEndReasons)
}

// IdentityAgentSessionBindings returns the values of session.binding: whether
// the agent that signed the call is the agent that opened the session.
// Present only when the call carried an agent proof and the session was
// found.
func IdentityAgentSessionBindings() []string { return slices.Clone(identityAgentSessionBindings) }

// IdentityAgentVerifyContextFields returns the fields of the Agents.Verify
// context.
func IdentityAgentVerifyContextFields() []string {
	return slices.Clone(identityAgentVerifyContextFields)
}

// IdentityAgentReservationCommitFields returns the body fields of
// Agents.CommitReservation.
func IdentityAgentReservationCommitFields() []string {
	return slices.Clone(identityAgentReservationCommitFields)
}

// IdentityAgentReservationConfirmFields returns the body fields of
// Agents.ConfirmReservation.
func IdentityAgentReservationConfirmFields() []string {
	return slices.Clone(identityAgentReservationConfirmFields)
}

// IdentityAgentReservationReleaseFields returns the body fields of
// Agents.ReleaseReservation.
func IdentityAgentReservationReleaseFields() []string {
	return slices.Clone(identityAgentReservationReleaseFields)
}

// IdentityAgentReservationChallengeFields returns the body fields of
// Agents.CreateReservationConfirmationChallenge.
func IdentityAgentReservationChallengeFields() []string {
	return slices.Clone(identityAgentReservationChallengeFields)
}

// IdentityAgentMandateIntegrityFields returns the fields of integrity of
// AgentMandates.Create.
func IdentityAgentMandateIntegrityFields() []string {
	return slices.Clone(identityAgentMandateIntegrityFields)
}

// IdentityAgentMandateActionFields returns the fields of one actions[] entry
// of AgentMandates.Create.
func IdentityAgentMandateActionFields() []string {
	return slices.Clone(identityAgentMandateActionFields)
}

// IdentityAgentConfirmationContextFields returns the members of context of a
// reservation challenge answer (see IdentityAgentConfirmationContext).
func IdentityAgentConfirmationContextFields() []string {
	return slices.Clone(identityAgentConfirmationContextFields)
}

// IdentityAgentConfirmationStatementFields returns the members of statement
// of a reservation challenge answer (see IdentityAgentConfirmationStatement).
func IdentityAgentConfirmationStatementFields() []string {
	return slices.Clone(identityAgentConfirmationStatementFields)
}

// IdentityAgentHTTPSignatureFields returns the fields of
// agentProof.httpSignature of Agents.Verify: the agent's signature headers
// and the request components they cover, forwarded exactly as they reached
// your server; contentDigest is the request's Content-Digest header and
// bodyDigest the digest you computed over the body (ContentDigest).
func IdentityAgentHTTPSignatureFields() []string {
	return slices.Clone(identityAgentHTTPSignatureFields)
}

// IdentityAgentConfirmationFields returns the fields of confirmation (the
// passkey assertion) of AgentMandates.Create and Agents.CommitReservation.
// Every member except type and challengeId is base64url.
func IdentityAgentConfirmationFields() []string { return slices.Clone(identityAgentConfirmationFields) }

// IdentityAgentConfirmationKeyRegisterFields returns the body fields of
// AgentConfirmationKeys.Register.
func IdentityAgentConfirmationKeyRegisterFields() []string {
	return slices.Clone(identityAgentConfirmationKeyRegisterFields)
}

// IdentityAgentConfirmationKeyPublicKeyFields returns the members of the
// public JWK of AgentConfirmationKeys.Register (public members only).
func IdentityAgentConfirmationKeyPublicKeyFields() []string {
	return slices.Clone(identityAgentConfirmationKeyPublicKeyFields)
}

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

// IdentityAgentMandateReasonCodes returns the values of agent.mandate.reason,
// mandateConsumption.outcome and mandateReservation.outcome (besides
// "allowed").
func IdentityAgentMandateReasonCodes() []string { return slices.Clone(identityAgentMandateReasonCodes) }

// IdentityAgentConsumptionSkipReasons returns the values of
// mandateConsumption.skippedReason: why the mandate was not debited.
func IdentityAgentConsumptionSkipReasons() []string {
	return slices.Clone(identityAgentConsumptionSkipReasons)
}

// Error codes of the agent routes (APIError.Code). A mandate, reservation,
// confirmation key, verification or agent session that is not found arrives
// as HTTP 404 with the matching *NotFound code.
const (
	IdentityAgentErrorCodeVerifyInvalidInput                 = "identity.agent_verify.invalid_input"
	IdentityAgentErrorCodeVerifyProofTypeUnsupported         = "identity.agent_verify.proof_type_unsupported"
	IdentityAgentErrorCodeVerifyIdempotencyConflict          = "identity.agent_verify.idempotency_conflict"
	IdentityAgentErrorCodeVerifyInProgress                   = "identity.agent_verify.in_progress"
	IdentityAgentErrorCodeVerifyVerificationUnavailable      = "identity.agent_verify.verification_unavailable"
	IdentityAgentErrorCodeVerifySigningUnavailable           = "identity.agent_verify.signing_unavailable"
	IdentityAgentErrorCodeVerifyIdempotencyUnavailable       = "identity.agent_verify.idempotency_unavailable"
	IdentityAgentErrorCodeVerifyConsumptionUncertain         = "identity.agent_verify.consumption_uncertain"
	IdentityAgentErrorCodeVerifyMerchantDomainsUnavailable   = "identity.agent_verify.merchant_domains_unavailable"
	IdentityAgentErrorCodeVerifyReservationUncertain         = "identity.agent_verify.reservation_uncertain"
	IdentityAgentErrorCodeVerifyPolicyUnavailable            = "identity.agent_verify.policy_unavailable"
	IdentityAgentErrorCodeMandateInvalidInput                = "identity.agent_mandate.invalid_input"
	IdentityAgentErrorCodeMandateNotFound                    = "identity.agent_mandate.not_found"
	IdentityAgentErrorCodeMandateIdempotencyConflict         = "identity.agent_mandate.idempotency_conflict"
	IdentityAgentErrorCodeMandateConfirmationInvalid         = "identity.agent_mandate.confirmation_invalid"
	IdentityAgentErrorCodeMandateInvalidCursor               = "identity.agent_mandate.invalid_cursor"
	IdentityAgentErrorCodeMandateInvalidStatusFilter         = "identity.agent_mandate.invalid_status_filter"
	IdentityAgentErrorCodeReservationNotFound                = "identity.agent_mandate.reservation_not_found"
	IdentityAgentErrorCodeReservationNotOpen                 = "identity.agent_mandate.reservation_not_open"
	IdentityAgentErrorCodeReceiptNotFound                    = "identity.agent_mandate.receipt_not_found"
	IdentityAgentErrorCodeConfirmationKeyInvalidInput        = "identity.agent_confirmation_key.invalid_input"
	IdentityAgentErrorCodeConfirmationKeyAlreadyRegistered   = "identity.agent_confirmation_key.already_registered"
	IdentityAgentErrorCodeConfirmationKeyRPIDNotRegistered   = "identity.agent_confirmation_key.rp_id_not_registered"
	IdentityAgentErrorCodeConfirmationKeyNotFound            = "identity.agent_confirmation_key.not_found"
	IdentityAgentErrorCodeConfirmationKeyInvalidCursor       = "identity.agent_confirmation_key.invalid_cursor"
	IdentityAgentErrorCodeConfirmationKeyInvalidStatusFilter = "identity.agent_confirmation_key.invalid_status_filter"
	IdentityAgentErrorCodeVerificationInvalidFilter          = "identity.agent_verification.invalid_filter"
	IdentityAgentErrorCodeVerificationInvalidCursor          = "identity.agent_verification.invalid_cursor"
	IdentityAgentErrorCodeVerificationNotFound               = "identity.agent_verification.not_found"
	IdentityAgentErrorCodeSessionInvalidInput                = "identity.agent_session.invalid_input"
	IdentityAgentErrorCodeSessionInvalidPayload              = "identity.agent_session.invalid_payload"
	IdentityAgentErrorCodeSessionInvalidToken                = "identity.agent_session.invalid_token"
	IdentityAgentErrorCodeSessionNotFound                    = "identity.agent_session.not_found"
	IdentityAgentErrorCodeSessionUnavailable                 = "identity.agent_session.unavailable"
	IdentityAgentErrorCodeSessionInvalidCursor               = "identity.agent_session.invalid_cursor"
	IdentityAgentErrorCodeSessionInvalidStatusFilter         = "identity.agent_session.invalid_status_filter"
	IdentityAgentErrorCodeMandateDelegationRefused           = "identity.agent_mandate.delegation_refused"
	IdentityAgentErrorCodePolicyInvalidInput                 = "identity.agent_policy.invalid_input"
	IdentityAgentErrorCodeHistoryInvalidInput                = "identity.agent_history.invalid_input"
	IdentityAgentErrorCodeHistoryIssuerNotFound              = "identity.agent_history.issuer_not_found"
	IdentityAgentErrorCodeRegistryInvalidInput               = "identity.agent_registry.invalid_input"
	IdentityAgentErrorCodeEndpointDomainInvalidInput         = "identity.agent_endpoint_domain.invalid_input"
	IdentityAgentErrorCodeEndpointDomainLimitReached         = "identity.agent_endpoint_domain.limit_reached"
	IdentityAgentErrorCodeEndpointDomainNotFound             = "identity.agent_endpoint_domain.not_found"
	IdentityAgentErrorCodePublisherDirectoryInvalidInput     = "identity.agent_publisher_directory.invalid_input"
	IdentityAgentErrorCodePublisherDirectoryNotFound         = "identity.agent_publisher_directory.not_found"
	IdentityAgentErrorCodePublisherDirectoryNotEnabled       = "identity.agent_publisher_directory.not_enabled"
	IdentityAgentErrorCodePublisherDirectoryEntrySuspended   = "identity.agent_publisher_directory.entry_suspended"
	IdentityAgentErrorCodePublisherDirectoryIssuerConflict   = "identity.agent_publisher_directory.issuer_conflict"
)

// IdentityAgentErrorCodes returns every agent error code, in the Node SDK's
// order.
func IdentityAgentErrorCodes() []string {
	return []string{
		IdentityAgentErrorCodeVerifyInvalidInput, IdentityAgentErrorCodeVerifyProofTypeUnsupported,
		IdentityAgentErrorCodeVerifyIdempotencyConflict, IdentityAgentErrorCodeVerifyInProgress,
		IdentityAgentErrorCodeVerifyVerificationUnavailable, IdentityAgentErrorCodeVerifySigningUnavailable,
		IdentityAgentErrorCodeVerifyIdempotencyUnavailable, IdentityAgentErrorCodeVerifyConsumptionUncertain,
		IdentityAgentErrorCodeVerifyMerchantDomainsUnavailable, IdentityAgentErrorCodeVerifyReservationUncertain,
		IdentityAgentErrorCodeVerifyPolicyUnavailable, IdentityAgentErrorCodeMandateInvalidInput,
		IdentityAgentErrorCodeMandateNotFound, IdentityAgentErrorCodeMandateIdempotencyConflict,
		IdentityAgentErrorCodeMandateConfirmationInvalid, IdentityAgentErrorCodeMandateInvalidCursor,
		IdentityAgentErrorCodeMandateInvalidStatusFilter, IdentityAgentErrorCodeReservationNotFound,
		IdentityAgentErrorCodeReservationNotOpen, IdentityAgentErrorCodeReceiptNotFound,
		IdentityAgentErrorCodeConfirmationKeyInvalidInput,
		IdentityAgentErrorCodeConfirmationKeyAlreadyRegistered, IdentityAgentErrorCodeConfirmationKeyRPIDNotRegistered,
		IdentityAgentErrorCodeConfirmationKeyNotFound, IdentityAgentErrorCodeConfirmationKeyInvalidCursor,
		IdentityAgentErrorCodeConfirmationKeyInvalidStatusFilter, IdentityAgentErrorCodeVerificationInvalidFilter,
		IdentityAgentErrorCodeVerificationInvalidCursor, IdentityAgentErrorCodeVerificationNotFound,
		IdentityAgentErrorCodeSessionInvalidInput, IdentityAgentErrorCodeSessionInvalidPayload,
		IdentityAgentErrorCodeSessionInvalidToken, IdentityAgentErrorCodeSessionNotFound,
		IdentityAgentErrorCodeSessionUnavailable, IdentityAgentErrorCodeSessionInvalidCursor,
		IdentityAgentErrorCodeSessionInvalidStatusFilter, IdentityAgentErrorCodeMandateDelegationRefused,
		IdentityAgentErrorCodePolicyInvalidInput, IdentityAgentErrorCodeHistoryInvalidInput,
		IdentityAgentErrorCodeHistoryIssuerNotFound, IdentityAgentErrorCodeRegistryInvalidInput,
		IdentityAgentErrorCodeEndpointDomainInvalidInput,
		IdentityAgentErrorCodeEndpointDomainLimitReached, IdentityAgentErrorCodeEndpointDomainNotFound,
		IdentityAgentErrorCodePublisherDirectoryInvalidInput, IdentityAgentErrorCodePublisherDirectoryNotFound,
		IdentityAgentErrorCodePublisherDirectoryNotEnabled, IdentityAgentErrorCodePublisherDirectoryEntrySuspended,
		IdentityAgentErrorCodePublisherDirectoryIssuerConflict,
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
		Optional: []string{"mandateId", "amount", "currency", "subjectRef", "context", "consume", "reserve", "reserveTtlSeconds", "action", "argumentsDigest", "sessionToken", "include"}},
	"commitAgentReservation": {Method: "POST", Path: identityAgents + "/reservations/:reservationId/commit",
		Required: []string{"idempotencyKey"},
		Optional: []string{"amount", "argumentsDigest", "confirmation", "currency", "action", "recipientRef", "agentKeyId"}},
	"createAgentReservationConfirmationChallenge": {Method: "POST", Path: identityAgents + "/reservations/:reservationId/confirmation-challenge",
		Optional: identityAgentReservationChallengeFields, OptionalBody: true},
	"getAgentReservationReceipt": {Method: "GET", Path: identityAgents + "/reservations/:reservationId/receipt"},
	"listAgentVerifications": {Method: "GET", Path: identityAgents + "/verifications",
		Query: []string{"limit", "cursor", "classification", "mandateId", "action", "recommendation", "sessionId", "createdFrom", "createdTo"}},
	"getAgentVerification":  {Method: "GET", Path: identityAgents + "/verifications/:verificationId"},
	"getAgentPolicy":        {Method: "GET", Path: identityAgents + "/policy"},
	"getAgentEmergencyStop": {Method: "GET", Path: identityAgents + "/policy/emergency-stop"},
	"setAgentEmergencyStop": {Method: "PUT", Path: identityAgents + "/policy/emergency-stop",
		Required: []string{"suspended"}, Optional: []string{"reason"}},
	"getAgentIssuerHistory":               {Method: "GET", Path: identityAgents + "/issuers/:issuerId/history", Query: []string{"keyId"}},
	"listAgentEndpointDomains":            {Method: "GET", Path: identityAgents + "/endpoint-domains"},
	"addAgentEndpointDomain":              {Method: "POST", Path: identityAgents + "/endpoint-domains", Required: identityAgentEndpointDomainFields},
	"removeAgentEndpointDomain":           {Method: "DELETE", Path: identityAgents + "/endpoint-domains/:domainId"},
	"listAgentPublisherDirectory":         {Method: "GET", Path: identityAgents + "/publisher-directory"},
	"enableAgentPublisherDirectoryEntry":  {Method: "POST", Path: identityAgents + "/publisher-directory/:directoryId/enable"},
	"disableAgentPublisherDirectoryEntry": {Method: "DELETE", Path: identityAgents + "/publisher-directory/:directoryId"},
	"openAgentSession": {Method: "POST", Path: identityAgents + "/sessions",
		Required: []string{"agentProof", "surface", "mandateId", "subjectRef", "idempotencyKey"},
		Optional: []string{"ttlSeconds", "idleTimeoutSeconds", "context"}},
	"introspectAgentSession": {Method: "POST", Path: identityAgents + "/sessions/introspect",
		Required: []string{"sessionToken"}, Optional: []string{"agentProof"}},
	"refreshAgentSession": {Method: "POST", Path: identityAgents + "/sessions/:sessionId/refresh",
		Required: []string{"idempotencyKey"}, Optional: []string{"ttlSeconds"}},
	"endAgentSession": {Method: "POST", Path: identityAgents + "/sessions/:sessionId/end", Optional: identityAgentSessionEndFields},
	"confirmAgentReservation": {Method: "POST", Path: identityAgents + "/reservations/:reservationId/confirm",
		Required: identityAgentReservationConfirmFields},
	"releaseAgentReservation": {Method: "POST", Path: identityAgents + "/reservations/:reservationId/release",
		Required: []string{"idempotencyKey"}},
	"createAgentMandate": {Method: "POST", Path: identityMandates,
		Required: identityAgentMandateCreateRequired, Optional: append(slices.Clone(identityAgentMandateCreateOptional), "confirmation")},
	"createAgentMandateConfirmationChallenge": {Method: "POST", Path: identityMandates + "/confirmation-challenges",
		Required: identityAgentMandateCreateRequired, Optional: identityAgentMandateCreateOptional},
	"getAgentMandate":   {Method: "GET", Path: identityMandates + "/:mandateId"},
	"listAgentMandates": {Method: "GET", Path: identityMandates, Query: []string{"limit", "cursor", "status", "parentMandateId"}},
	"revokeAllAgentMandates": {Method: "POST", Path: identityMandates + "/revoke-all",
		Optional: identityAgentRevokeAllFields},
	"searchAgentMandates": {Method: "POST", Path: identityMandates + "/search",
		Required: []string{"subjectRef"}, Optional: []string{"status", "issuerId", "limit", "cursor"}},
	"createAgentMandateDelegation": {Method: "POST", Path: identityMandates + "/:mandateId/delegations",
		Required: []string{"subject", "agent", "validUntil", "agentProof", "idempotencyKey"},
		Optional: []string{"limits", "scope", "validFrom", "actions", "tools", "audience", "velocity", "confirmationAbove", "integrity", "delegation"}},
	"getAgentMandateChain":         {Method: "GET", Path: identityMandates + "/:mandateId/chain"},
	"listAgentMandateReservations": {Method: "GET", Path: identityMandates + "/:mandateId/reservations", Query: []string{"limit", "cursor", "status"}},
	"listAgentMandateSessions":     {Method: "GET", Path: identityMandates + "/:mandateId/sessions", Query: []string{"limit", "cursor", "status"}},
	"revokeAgentMandate":           {Method: "POST", Path: identityMandates + "/:mandateId/revoke", Optional: []string{"reason"}},
	"registerAgentConfirmationKey": {Method: "POST", Path: identityConfirmKeys, Required: identityAgentConfirmationKeyRegisterFields},
	"listAgentConfirmationKeys": {Method: "POST", Path: identityConfirmKeys + "/query",
		Required: []string{"subject"}, Optional: []string{"status", "limit", "cursor"}},
	"revokeAgentConfirmationKey": {Method: "POST", Path: identityConfirmKeys + "/:keyId/revoke"},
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
