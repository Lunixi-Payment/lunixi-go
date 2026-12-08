package lunixi

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Agent controls: bulk revoke and emergency stop (P18), delegation chains
// (P20), agent history and trust layers (P19), agent endpoint domains (K11)
// and the shared publisher directory (P21).

// IdentityAgentMandateRevokeAllRequest is the request of
// AgentMandates.RevokeAll: exactly one of SubjectRef and IssuerID.
type IdentityAgentMandateRevokeAllRequest struct {
	// SubjectRef is your customer id (1-256 characters, no surrounding
	// spaces): every mandate of that customer. Never stored raw.
	SubjectRef string
	// IssuerID is an agent publisher (1-128 of A-Z a-z 0-9 . _ : / @ -): every
	// mandate granted to that publisher's agent.
	IssuerID string
	// Reason is optional (at most 256 characters); empty sends nothing.
	Reason string
}

// IdentityAgentMandateSearchRequest is the request of AgentMandates.Search:
// the mandates of one customer.
type IdentityAgentMandateSearchRequest struct {
	// SubjectRef is your customer id (required, 1-256 characters, no
	// surrounding spaces). Sent in the body, never in a URL; not stored by
	// Lunixi.
	SubjectRef string
	// Status is one of IdentityAgentMandateStatuses(); empty sends none.
	Status string
	// IssuerID lists only the mandates granted to that agent publisher.
	IssuerID string
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, with the same request.
	Cursor string
}

// IdentityAgentMandateDelegation is the delegation setting of a mandate:
// with Allowed the mandate's agent may let another publisher's agent act
// under a narrower delegated mandate (AgentMandates.CreateDelegation).
type IdentityAgentMandateDelegation struct {
	Allowed bool `json:"allowed"`
	// MaxDepth is the deepest the chain may grow (the root mandate is depth
	// 0), 1-3; required with Allowed, not sent (0) otherwise.
	MaxDepth int `json:"maxDepth,omitempty"`
}

// IdentityAgentMandateDelegationRequest is the request of
// AgentMandates.CreateDelegation: the create fields without Confirmation,
// plus the delegating agent's proof and an idempotency key. Constraints the
// server inherits from the parent (count, lists, tools, actions, windows,
// confirmation threshold, body rule) may be left out; the money limits follow
// the same rule as AgentMandates.Create.
type IdentityAgentMandateDelegationRequest struct {
	// Mandate holds the delegated mandate's fields (Subject, Agent — the
	// publisher that receives the delegation —, ValidUntil, …). Its
	// Confirmation must be nil: a delegated mandate is not confirmed with a
	// passkey.
	Mandate IdentityAgentMandateCreateRequest
	// AgentProof is required, with HTTPSignature: the HTTP message signature
	// of the delegating agent (the parent mandate's publisher), forwarded as it reached your
	// server. It is verified like Verify and is replay-protected.
	AgentProof *IdentityAgentProof
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body. The same key with the same request returns the first delegated
	// mandate (replayed true); with another request it is 409.
	IdempotencyKey string
}

// IdentityAgentEmergencyStopRequest is the request of
// Agents.SetEmergencyStop.
type IdentityAgentEmergencyStopRequest struct {
	// Suspended true stops every agent debit, hold, confirmation, commit,
	// session opening and refresh; false resumes them.
	Suspended bool
	// Reason is required when Suspended is true (at most 256 characters, not
	// blank); optional otherwise (a blank one is then not sent).
	Reason string
}

// IdentityAgentIssuerHistoryOptions are the options of
// Agents.GetIssuerHistory.
type IdentityAgentIssuerHistoryOptions struct {
	// KeyID limits the facts to one signing key of the publisher (1-128 of
	// A-Z a-z 0-9 . _ : / @ -); empty sends nothing.
	KeyID string
}

// IdentityAgentEndpointDomainRequest is the request of
// Agents.AddEndpointDomain.
type IdentityAgentEndpointDomainRequest struct {
	// Domain is the host of your agent endpoint (MCP / API server), with an
	// optional port: "mcp.shop.example" or "api.shop.example:8443". No
	// scheme, path, wildcard or IP address. Sent as given; the server stores
	// it lower-cased (":443" dropped).
	Domain string
}

// IdentityAgentMandateRevokeAllResult is the answer of
// AgentMandates.RevokeAll. When HasMore is true the call reached BatchLimit:
// send the same request again until HasMore is false.
type IdentityAgentMandateRevokeAllResult struct {
	// Selector is "subject" or "issuer" (IdentityAgentRevokeAllSelectors()).
	Selector string `json:"selector"`
	// MandatesRevoked counts the mandates revoked by this call, delegated
	// mandates revoked through their chain included.
	MandatesRevoked int `json:"mandatesRevoked"`
	// AlreadyRevoked counts the mandates found already revoked.
	AlreadyRevoked       int  `json:"alreadyRevoked"`
	ReservationsReleased int  `json:"reservationsReleased"`
	SessionsEnded        int  `json:"sessionsEnded"`
	Processed            int  `json:"processed"`
	HasMore              bool `json:"hasMore"`
	BatchLimit           int  `json:"batchLimit"`
}

// IdentityAgentMandateDelegationView holds the delegation fields of a
// mandate answer (Create, Get, List items, Revoke, CreateDelegation).
// Delegation is present only on a mandate created with it; the chain fields
// only on a delegated mandate (depth above 0).
type IdentityAgentMandateDelegationView struct {
	Delegation          *IdentityAgentMandateDelegation `json:"delegation,omitempty"`
	ParentMandateID     string                          `json:"parentMandateId,omitempty"`
	RootMandateID       string                          `json:"rootMandateId,omitempty"`
	Depth               int                             `json:"depth,omitempty"`
	DelegatedByIssuerID string                          `json:"delegatedByIssuerId,omitempty"`
	// Replayed is present on the answer of CreateDelegation: true for a
	// replay with the same idempotency key.
	Replayed bool `json:"replayed,omitempty"`
}

// IdentityAgentMandateLimitsView is limits of a mandate answer. A mandate
// that moves no money (every action carries no amount) has nil
// PerTransactionMax, TotalMax and Currency.
type IdentityAgentMandateLimitsView struct {
	PerTransactionMax *string `json:"perTransactionMax"`
	TotalMax          *string `json:"totalMax"`
	Currency          *string `json:"currency"`
	MaxCount          *int    `json:"maxCount"`
}

// IdentityAgentMandateChainLink is one mandate of a chain: ids, depth,
// status and publishers only.
type IdentityAgentMandateChainLink struct {
	ID    string `json:"id"`
	Depth int    `json:"depth"`
	// Status is one of IdentityAgentMandateStatuses().
	Status        string `json:"status"`
	AgentIssuerID string `json:"agentIssuerId"`
	// DelegatedByIssuerID is nil for the root mandate.
	DelegatedByIssuerID *string `json:"delegatedByIssuerId"`
	ValidUntil          string  `json:"validUntil"`
}

// IdentityAgentMandateChainView is the answer of AgentMandates.GetChain:
// the ancestors (root first) and the direct delegated mandates.
type IdentityAgentMandateChainView struct {
	MandateID string                          `json:"mandateId"`
	Depth     int                             `json:"depth"`
	Ancestors []IdentityAgentMandateChainLink `json:"ancestors"`
	Children  []IdentityAgentMandateChainLink `json:"children"`
	// ChildrenHasMore is true when there are more direct delegated mandates
	// than the view holds (list them with List and ParentMandateID).
	ChildrenHasMore bool `json:"childrenHasMore"`
}

// IdentityAgentReceiptChainLink is one entry of chain of a transaction
// receipt.
type IdentityAgentReceiptChainLink struct {
	MandateID string `json:"mandateId"`
	Depth     int    `json:"depth"`
}

// IdentityAgentEmergencyStopChange is one emergency stop change, newest
// first.
type IdentityAgentEmergencyStopChange struct {
	Suspended bool    `json:"suspended"`
	Version   int     `json:"version"`
	ChangedBy string  `json:"changedBy"`
	ChangedAt string  `json:"changedAt"`
	Reason    *string `json:"reason"`
}

// IdentityAgentEmergencyStopView is the answer of Agents.GetEmergencyStop
// and Agents.SetEmergencyStop. Version, ChangedBy, ChangedAt and Reason
// belong to the last change (nil when the stop was never changed).
type IdentityAgentEmergencyStopView struct {
	// Changed is present on the answer of SetEmergencyStop: false when the
	// stop was already in the requested state.
	Changed   *bool                              `json:"changed,omitempty"`
	Suspended bool                               `json:"suspended"`
	Version   *int                               `json:"version"`
	ChangedBy *string                            `json:"changedBy"`
	ChangedAt *string                            `json:"changedAt"`
	Reason    *string                            `json:"reason"`
	History   []IdentityAgentEmergencyStopChange `json:"history"`
}

// IdentityAgentHistoryWindowCounts are the counts of one window.
type IdentityAgentHistoryWindowCounts struct {
	Verifications int `json:"verifications"`
	FailedProofs  int `json:"failedProofs"`
}

// IdentityAgentHistorySummary is agentHistory in the answer of
// Agents.Verify with Include "agentHistory": facts about the publisher at
// your account, this call excluded. Numbers and times only, not a score.
type IdentityAgentHistorySummary struct {
	IssuerID    string                           `json:"issuerId"`
	FirstSeenAt *string                          `json:"firstSeenAt"`
	LastSeenAt  *string                          `json:"lastSeenAt"`
	Last24h     IdentityAgentHistoryWindowCounts `json:"last24h"`
	Last30d     IdentityAgentHistoryWindowCounts `json:"last30d"`
	// WindowCapped is true when the 30-day window held more than the newest
	// 10,000 verifications counted: the 30-day counts are then a lower bound.
	WindowCapped bool `json:"windowCapped"`
}

// IdentityAgentHistoryDetail is the answer of Agents.GetIssuerHistory.
type IdentityAgentHistoryDetail struct {
	IdentityAgentHistorySummary
	KeyID *string `json:"keyId"`
	// MandateRefusals counts mandate refusals by reason.
	MandateRefusals struct {
		Last24h map[string]int `json:"last24h"`
		Last30d map[string]int `json:"last30d"`
	} `json:"mandateRefusals"`
	InvalidConfirmations struct {
		Last24h int `json:"last24h"`
		Last30d int `json:"last30d"`
	} `json:"invalidConfirmations"`
	// SessionsEnded counts ended agent sessions by end reason.
	SessionsEnded struct {
		Last24h map[string]int `json:"last24h"`
		Last30d map[string]int `json:"last30d"`
	} `json:"sessionsEnded"`
	ComputedAt string `json:"computedAt"`
}

// IdentityAgentTrustLayers is trust in the answer of Agents.Verify with
// Include "trust": each layer named on its own. None of them alone means the
// agent is trustworthy; there is no combined score.
type IdentityAgentTrustLayers struct {
	// Publisher is one of IdentityAgentTrustPublisherStates(): "verified"
	// means the publisher's signature checked out, not that it is trusted.
	Publisher string `json:"publisher"`
	// Session is {status: "not_presented"} without a session token.
	Session struct {
		Status  string `json:"status"`
		Binding string `json:"binding,omitempty"`
	} `json:"session"`
	BodyBound bool `json:"bodyBound"`
	// UserConfirmed is the mandate's user confirmation (created with a
	// passkey), not a confirmation of this use.
	UserConfirmed bool `json:"userConfirmed"`
	// History is nil when the publisher is unknown or could not be read.
	History *struct {
		FirstSeenAt      *string `json:"firstSeenAt"`
		Verifications30d int     `json:"verifications30d"`
		FailedProofs30d  int     `json:"failedProofs30d"`
	} `json:"history"`
}

// IdentityAgentEndpointDomain is one agent endpoint domain.
type IdentityAgentEndpointDomain struct {
	ID        string `json:"id"`
	Domain    string `json:"domain"`
	CreatedBy string `json:"createdBy"`
	CreatedAt string `json:"createdAt"`
}

// IdentityAgentEndpointDomainList is the answer of
// Agents.ListEndpointDomains.
type IdentityAgentEndpointDomainList struct {
	Items    []IdentityAgentEndpointDomain `json:"items"`
	MaxItems int                           `json:"maxItems"`
}

// IdentityAgentEndpointDomainChange is the answer of Agents.AddEndpointDomain
// (Added false: already registered) and Agents.RemoveEndpointDomain
// (Removed true).
type IdentityAgentEndpointDomainChange struct {
	Added   bool                        `json:"added,omitempty"`
	Removed bool                        `json:"removed,omitempty"`
	Domain  IdentityAgentEndpointDomain `json:"domain"`
}

// IdentityAgentPublisherDirectoryEntry is one entry of the shared publisher
// directory.
type IdentityAgentPublisherDirectoryEntry struct {
	DirectoryID     string `json:"directoryId"`
	DisplayName     string `json:"displayName"`
	IssuerID        string `json:"issuerId"`
	SignatureAgent  string `json:"signatureAgent"`
	KeyDirectoryURL string `json:"keyDirectoryUrl"`
	// Status is one of IdentityAgentPublisherDirectoryStatuses().
	Status string `json:"status"`
	// Enabled: the publisher is active for your account and the entry is
	// listed.
	Enabled bool `json:"enabled"`
	// IssuerStatus is your account's own publisher record status; nil when
	// the entry was never enabled.
	IssuerStatus *string `json:"issuerStatus"`
	UpdatedAt    string  `json:"updatedAt"`
}

// IdentityAgentPublisherDirectory is the answer of
// Agents.ListPublisherDirectory.
type IdentityAgentPublisherDirectory struct {
	Items []IdentityAgentPublisherDirectoryEntry `json:"items"`
}

// IdentityAgentPublisherDirectoryChange is the answer of
// Agents.EnablePublisherDirectoryEntry (Entry) and
// Agents.DisablePublisherDirectoryEntry (DirectoryID). Changed false: already
// in that state.
type IdentityAgentPublisherDirectoryChange struct {
	Changed     bool                                  `json:"changed"`
	Entry       *IdentityAgentPublisherDirectoryEntry `json:"entry,omitempty"`
	DirectoryID string                                `json:"directoryId,omitempty"`
}

// RevokeAll revokes every mandate of one customer (SubjectRef) or of one
// agent publisher (IssuerID)
// (POST /api/v1/identity/agent-mandates/revoke-all). Each mandate is revoked
// like Revoke: its open holds are released, its agent sessions end and its
// delegated mandates are revoked too. At most
// IdentityAgentRevokeAllBatchLimit mandates per call: decode into
// IdentityAgentMandateRevokeAllResult and call again with the same request
// while HasMore is true. Idempotent.
func (m *IdentityAgentMandatesClient) RevokeAll(ctx context.Context, request IdentityAgentMandateRevokeAllRequest) (json.RawMessage, error) {
	if (request.SubjectRef != "") == (request.IssuerID != "") {
		return nil, invalid("exactly one of subjectRef and issuerId is required")
	}
	body := map[string]any{}
	if err := identityAgentPutText(body, "subjectRef", request.SubjectRef, "subjectRef", identityAgentReference, identityAgentMaxReference); err != nil {
		return nil, err
	}
	if err := identityAgentPutText(body, "issuerId", request.IssuerID, "issuerId", identityAgentID, 0); err != nil {
		return nil, err
	}
	if err := identityAgentPutText(body, "reason", request.Reason, "reason", nil, identityAgentMaxReason); err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "revokeAllAgentMandates", tableCall{body: body}))
}

// Search lists every mandate one customer granted (delegated mandates of the
// same customer included), newest first, in the same page shape as List
// (POST /api/v1/identity/agent-mandates/search). The customer id travels in
// the body, never in a URL; an error never contains it. Mandates of an
// erased customer are not matched.
func (m *IdentityAgentMandatesClient) Search(ctx context.Context, request IdentityAgentMandateSearchRequest) (*CursorPage, error) {
	subjectRef, err := identityAgentText(request.SubjectRef, "subjectRef", identityAgentReference, identityAgentMaxReference, true)
	if err != nil {
		return nil, err
	}
	body, err := identityAgentPageQuery(request.Limit, request.Cursor)
	if err != nil {
		return nil, err
	}
	body["subjectRef"] = subjectRef
	if request.Status != "" {
		if body["status"], err = identityAgentOneOf(request.Status, "status", identityAgentMandateStatuses); err != nil {
			return nil, err
		}
	}
	if err := identityAgentPutText(body, "issuerId", request.IssuerID, "issuerId", identityAgentID, 0); err != nil {
		return nil, err
	}
	return identityAgentPage(sendTableRoute(ctx, m.client, identityRoutes, "searchAgentMandates", tableCall{body: body}))
}

// CreateDelegation creates a delegated mandate under mandateID
// (POST /api/v1/identity/agent-mandates/{mandateId}/delegations): the agent
// holding the parent mandate lets another publisher's agent
// (request.Mandate.Agent.IssuerID) act under a narrower mandate. The parent
// must allow delegation (IdentityAgentMandateDelegation). The child must fit
// inside the parent (same customer and currency, scope a subset, limits and
// validity within the parent's, depth at most delegation.maxDepth); every use
// of the child also counts against every ancestor. The answer is the mandate
// plus replayed (decode into IdentityAgentMandateDelegationView). A refusal
// returns *APIError with StatusCode 400 and Code
// IdentityAgentErrorCodeMandateDelegationRefused (details.field,
// details.reason; IdentityAgentDelegationRefusalReasons()).
func (m *IdentityAgentMandatesClient) CreateDelegation(ctx context.Context, mandateID string, request IdentityAgentMandateDelegationRequest) (json.RawMessage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	if request.Mandate.Confirmation != nil {
		return nil, invalid("confirmation is not accepted for a delegated mandate")
	}
	if request.AgentProof == nil {
		return nil, invalid("agentProof is required")
	}
	if request.AgentProof.HTTPSignature == nil {
		return nil, invalid("agentProof.httpSignature is required: the delegating agent signs the request")
	}
	body, err := identityAgentMandateFields(request.Mandate)
	if err != nil {
		return nil, err
	}
	if body["agentProof"], err = identityAgentProofBody(request.AgentProof); err != nil {
		return nil, err
	}
	if body["idempotencyKey"], err = identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true); err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "createAgentMandateDelegation",
		tableCall{params: map[string]string{"mandateId": id}, body: body}))
}

// GetChain reads the delegation chain of a mandate
// (GET /api/v1/identity/agent-mandates/{mandateId}/chain): the ancestors
// (root first) and the direct delegated mandates, ids, depth, status and
// publishers only (decode into IdentityAgentMandateChainView). A mandate that
// does not exist returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeMandateNotFound.
func (m *IdentityAgentMandatesClient) GetChain(ctx context.Context, mandateID string) (json.RawMessage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "getAgentMandateChain",
		tableCall{params: map[string]string{"mandateId": id}}))
}

// GetEmergencyStop reads the agent emergency stop
// (GET /api/v1/identity/agents/policy/emergency-stop): whether agent
// operations are suspended, who changed it, when and why, and the recent
// changes (decode into IdentityAgentEmergencyStopView).
func (a *IdentityAgentsClient) GetEmergencyStop(ctx context.Context) (json.RawMessage, error) {
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "getAgentEmergencyStop", tableCall{}))
}

// SetEmergencyStop turns the agent emergency stop on or off
// (PUT /api/v1/identity/agents/policy/emergency-stop). While it is on, no
// agent debit, hold, confirmation, commit, session opening or session refresh
// happens (reason agent_operations_suspended); Verify still returns evidence
// and, with an agent policy, recommends deny. Ending sessions, revoking
// mandates and releasing holds keep working. Reason is required when turning
// it on. Setting the current state again changes nothing (changed false).
func (a *IdentityAgentsClient) SetEmergencyStop(ctx context.Context, request IdentityAgentEmergencyStopRequest) (json.RawMessage, error) {
	body := map[string]any{"suspended": request.Suspended}
	reason, err := identityAgentText(request.Reason, "reason", nil, identityAgentMaxReason, request.Suspended)
	if err != nil {
		return nil, err
	}
	// A blank reason is dropped when turning the stop off (the server
	// normalises it) and refused when turning it on.
	if strings.TrimFunc(reason, identityAgentJSWhitespace) != "" {
		body["reason"] = reason
	} else if request.Suspended {
		return nil, invalid("reason is required")
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "setAgentEmergencyStop", tableCall{body: body}))
}

// GetIssuerHistory reads the facts about one agent publisher registered for
// your account (GET /api/v1/identity/agents/issuers/{issuerId}/history):
// first and last seen, verifications and failed proofs, mandate refusals by
// reason, invalid confirmations and ended sessions by reason, for the last 24
// hours and 30 days. Facts, not a score (decode into
// IdentityAgentHistoryDetail). Pass at most one options value. A publisher
// that is not registered returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeHistoryIssuerNotFound.
func (a *IdentityAgentsClient) GetIssuerHistory(ctx context.Context, issuerID string, options ...IdentityAgentIssuerHistoryOptions) (json.RawMessage, error) {
	if len(options) > 1 {
		return nil, invalid("GetIssuerHistory takes at most one options value")
	}
	issuer, err := identityAgentText(strings.TrimSpace(issuerID), "issuerId", identityAgentID, 0, true)
	if err != nil {
		return nil, err
	}
	query := map[string]any{}
	if len(options) == 1 {
		if err = identityAgentPutText(query, "keyId", options[0].KeyID, "keyId", identityAgentID, 0); err != nil {
			return nil, err
		}
	}
	path := identityAgents + "/issuers/" + identityAgentEscapeSegment(issuer) + "/history"
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "getAgentIssuerHistory",
		tableCall{escapedPath: path, query: query}))
}

// ListEndpointDomains lists your agent endpoint domains
// (GET /api/v1/identity/agents/endpoint-domains): the hosts of your MCP / API
// servers. A Verify signature whose @authority is one of them, or one of the
// origins of your identity publishable keys, is accepted. Decode into
// IdentityAgentEndpointDomainList.
func (a *IdentityAgentsClient) ListEndpointDomains(ctx context.Context) (json.RawMessage, error) {
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "listAgentEndpointDomains", tableCall{}))
}

// AddEndpointDomain adds an agent endpoint domain
// (POST /api/v1/identity/agents/endpoint-domains). A domain the server would
// refuse fails with ErrConfiguration before sending. Adding a registered
// domain again changes nothing (added false). At most
// IdentityAgentEndpointDomainMax per account: one more returns *APIError
// with StatusCode 409 and Code IdentityAgentErrorCodeEndpointDomainLimitReached.
// Passkey origins are not affected.
func (a *IdentityAgentsClient) AddEndpointDomain(ctx context.Context, request IdentityAgentEndpointDomainRequest) (json.RawMessage, error) {
	if reason := identityAgentEndpointDomainRejection(request.Domain); reason != "" {
		return nil, invalid("domain is not a valid agent endpoint domain (" + reason + ")")
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "addAgentEndpointDomain",
		tableCall{body: map[string]any{"domain": request.Domain}}))
}

// RemoveEndpointDomain removes an agent endpoint domain by its id
// (DELETE /api/v1/identity/agents/endpoint-domains/{domainId}); it takes
// effect for the next verification. Not found returns *APIError with
// StatusCode 404 and Code IdentityAgentErrorCodeEndpointDomainNotFound.
func (a *IdentityAgentsClient) RemoveEndpointDomain(ctx context.Context, domainID string) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(domainID, "domainId")
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "removeAgentEndpointDomain",
		tableCall{params: map[string]string{"domainId": id}}))
}

// ListPublisherDirectory lists the shared agent publisher directory curated
// by Lunixi (GET /api/v1/identity/agents/publisher-directory), with whether
// each entry is enabled for your account (decode into
// IdentityAgentPublisherDirectory). A suspended entry makes the publisher
// inactive for every account that enabled it.
func (a *IdentityAgentsClient) ListPublisherDirectory(ctx context.Context) (json.RawMessage, error) {
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "listAgentPublisherDirectory", tableCall{}))
}

// EnablePublisherDirectoryEntry registers a directory publisher for your
// account without manual setup
// (POST /api/v1/identity/agents/publisher-directory/{directoryId}/enable).
// Idempotent (changed false when already enabled). Unknown returns *APIError
// with StatusCode 404 (IdentityAgentErrorCodePublisherDirectoryNotFound); a
// suspended entry or a publisher you registered by hand, 409
// (IdentityAgentErrorCodePublisherDirectoryEntrySuspended,
// IdentityAgentErrorCodePublisherDirectoryIssuerConflict).
func (a *IdentityAgentsClient) EnablePublisherDirectoryEntry(ctx context.Context, directoryID string) (json.RawMessage, error) {
	id, err := identityAgentDirectoryID(directoryID)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "enableAgentPublisherDirectoryEntry",
		tableCall{params: map[string]string{"directoryId": id}}))
}

// DisablePublisherDirectoryEntry makes a directory publisher inactive for
// your account (DELETE /api/v1/identity/agents/publisher-directory/{directoryId}).
// An entry that is not enabled for your account returns *APIError with
// StatusCode 404 and Code IdentityAgentErrorCodePublisherDirectoryNotEnabled.
func (a *IdentityAgentsClient) DisablePublisherDirectoryEntry(ctx context.Context, directoryID string) (json.RawMessage, error) {
	id, err := identityAgentDirectoryID(directoryID)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "disableAgentPublisherDirectoryEntry",
		tableCall{params: map[string]string{"directoryId": id}}))
}

// identityAgentDirectoryID is a publisher directory entry id: lowercase
// letters, digits, ".", "_" and "-", at most 64, starting with a letter or
// digit.
func identityAgentDirectoryID(value string) (string, error) {
	id := strings.TrimSpace(value)
	if !identityAgentDirectoryIDPattern.MatchString(id) {
		return "", invalid("directoryId has an invalid format")
	}
	return id, nil
}

// identityAgentEscapeSegment percent-encodes a path segment like
// JavaScript's encodeURIComponent (an issuer id may hold "/", ":" and "@").
func identityAgentEscapeSegment(value string) string {
	var out strings.Builder
	for _, b := range []byte(value) {
		if b < utf8.RuneSelf && (unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b)) || strings.IndexByte("-_.!~*'()", b) >= 0) {
			out.WriteByte(b)
			continue
		}
		fmt.Fprintf(&out, "%%%02X", b)
	}
	return out.String()
}

// identityAgentDelegationBody is delegation of a mandate: MaxDepth 1-3 with
// Allowed, none without.
func identityAgentDelegationBody(delegation IdentityAgentMandateDelegation) (map[string]any, error) {
	if !delegation.Allowed {
		if delegation.MaxDepth != 0 {
			return nil, invalid("delegation.maxDepth is accepted only when delegation.allowed is true")
		}
		return map[string]any{"allowed": false}, nil
	}
	depth, err := identityAgentInteger(delegation.MaxDepth, "delegation.maxDepth", IdentityAgentDelegationMinDepth, IdentityAgentDelegationMaxDepth)
	if err != nil {
		return nil, err
	}
	return map[string]any{"allowed": true, "maxDepth": depth}, nil
}

// identityAgentVerifyInclude checks Include of Agents.Verify: distinct
// values of IdentityAgentVerifyIncludeValues(). Nil or empty sends nothing.
func identityAgentVerifyInclude(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > len(identityAgentVerifyIncludeValues) {
		return nil, invalid(fmt.Sprintf("include must be a list of at most %d entries", len(identityAgentVerifyIncludeValues)))
	}
	out := make([]string, 0, len(values))
	for index, value := range values {
		field := fmt.Sprintf("include[%d]", index)
		entry, err := identityAgentOneOf(value, field, identityAgentVerifyIncludeValues)
		if err != nil {
			return nil, err
		}
		if slices.Contains(out, entry) {
			return nil, invalid(field + " is listed twice")
		}
		out = append(out, entry)
	}
	return out, nil
}

// identityAgentEndpointDomainRejection mirrors the server's
// parseAgentEndpointDomain and returns the rejection reason, or "" for a
// valid domain: host name with an optional port, lower-cased, no scheme,
// path, wildcard, user info, whitespace or IP address; at least two labels
// of 1-63 [a-z0-9-] (no leading or trailing hyphen), at most 253 characters,
// the last label not all digits.
func identityAgentEndpointDomainRejection(raw string) string {
	if strings.TrimFunc(raw, identityAgentJSWhitespace) == "" {
		return "required"
	}
	if len(utf16.Encode([]rune(raw))) > identityAgentMaxAudience {
		return "too_long"
	}
	value := strings.ToLower(strings.TrimFunc(raw, identityAgentJSWhitespace))
	switch {
	case strings.Contains(value, "://"):
		return "scheme_not_allowed"
	case strings.IndexFunc(value, func(r rune) bool { return identityAgentJSWhitespace(r) || unicode.IsSpace(r) }) >= 0:
		return "whitespace_not_allowed"
	case strings.Contains(value, "*"):
		return "wildcard_not_allowed"
	case strings.Contains(value, "@"):
		return "userinfo_not_allowed"
	case strings.ContainsAny(value, "/?#"):
		return "path_not_allowed"
	case strings.HasPrefix(value, "["):
		return "ip_literal_not_allowed"
	}
	if colon := strings.LastIndexByte(value, ':'); colon != -1 {
		port := value[colon+1:]
		value = value[:colon]
		number, err := strconv.Atoi(port)
		if !identityAgentPortPattern.MatchString(port) || err != nil || number < 1 || number > 65535 || strings.HasPrefix(port, "0") {
			return "invalid_port"
		}
		if strings.Contains(value, ":") {
			return "ip_literal_not_allowed"
		}
	}
	value = strings.TrimSuffix(value, ".")
	if identityAgentIPv4Pattern.MatchString(value) {
		return "ip_literal_not_allowed"
	}
	labels := strings.Split(value, ".")
	if value == "" || len(value) > 253 || len(labels) < 2 || identityAgentDigitsPattern.MatchString(labels[len(labels)-1]) {
		return "invalid_hostname"
	}
	for _, label := range labels {
		if !identityAgentDomainLabelPattern.MatchString(label) {
			return "invalid_hostname"
		}
	}
	return ""
}
