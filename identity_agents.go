package lunixi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// IdentityAgentsClient — agent verification without a browser
// (POST /api/v1/identity/agents/verify), reached as Client.Identity.Agents.
// Call it from your server with your API key.
//
// The answer is evidence (verificationId, snapshotId, surface, agent,
// mandateConsumption, proof, computedAt, expiresAt, replayed), not an allow /
// deny decision, and it does not start a payment: your own rule decides. An
// agent that could not be verified is an answer (agent.classification
// "verification_failed" or "none"), not an error. The signed evidence
// (proof.token) is returned only for an asymmetric signature
// (proof.verifiable true).
//
// With Reserve the amount (or count) is held instead of debited: the answer
// carries mandateReservation.reservationId; confirm the hold with
// CommitReservation once your tool succeeded, or give it back with
// ReleaseReservation when it failed or your own rule refused. A hold that is
// neither committed nor released is given back when it expires.
//
// When you chose an agent policy in the panel, the answer also carries
// recommendation (allow, deny or require_confirmation with reason codes). It
// is advice about the agent's call, not a payment or fraud decision: Lunixi
// never acts on it and your own rule still decides.
//
// OpenSession lets the agent log in with the user's mandate instead of the
// user's password; IntrospectSession (or Verify with SessionToken) checks the
// session on each later call; RefreshSession and EndSession extend and end
// it. The session token is a secret returned once: keep it on your server.
type IdentityAgentsClient struct{ client *Client }

// IdentityAgentMandatesClient — agent mandates
// (/api/v1/identity/agent-mandates), reached as Client.Identity.AgentMandates.
//
// A mandate records what a user allowed an agent to do: for which customer
// (subject.id, stored only as a keyed hash), which agent, the amount limits
// (minor-unit strings) and the validity window. It is evidence; it does not
// start or stop a payment. Debiting happens through Agents.Verify with
// Consume or Reserve. A mandate that does not exist or belongs to another
// merchant returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeMandateNotFound. The signed document (documentJws,
// signingKid) is returned only for an asymmetric signature
// (documentVerifiable true). A mandate view carries userConfirmation; after
// the customer's data was erased subject.hash is null and subjectErasedAt is
// set (see IdentityAgentMandateConfirmationView).
type IdentityAgentMandatesClient struct{ client *Client }

// IdentityAgentConfirmationKeysClient — user confirmation keys
// (/api/v1/identity/agent-confirmation-keys), reached as
// Client.Identity.AgentConfirmationKeys.
//
// The user creates a passkey on your domain (your own registration
// ceremony); you register its public key here so that the user's
// confirmation of an agent mandate or of a held amount can be verified.
// Lunixi does not check attestation. The customer id is stored only as a
// keyed hash; a key view never carries the public key or the raw credential
// id. Another merchant's key answers as not found (*APIError, StatusCode 404,
// Code IdentityAgentErrorCodeConfirmationKeyNotFound).
type IdentityAgentConfirmationKeysClient struct{ client *Client }

// IdentityAgentHTTPSignature is the agent's HTTP message signature, forwarded
// exactly as it reached your server. Method, Authority and Path are required;
// the three headers may be left empty (the answer then says the proof is
// missing or incomplete).
type IdentityAgentHTTPSignature struct {
	// Signature is the Signature header, as received (at most 8192 characters).
	Signature string
	// SignatureInput is the Signature-Input header, as received.
	SignatureInput string
	// SignatureAgent is the Signature-Agent header, as received.
	SignatureAgent string
	// Method is the request method (POST); sent upper-cased.
	Method string
	// Authority is the host the agent addressed (shop.example.com); checked
	// against your registered origins.
	Authority string
	// Path is the request path, starting with "/".
	Path string
	// Query is the raw query string; a leading "?" is dropped.
	Query string
	// ContentDigest is the agent request's Content-Digest header, as
	// received (at most 8192 characters). Needed when the signature covers
	// content-digest.
	ContentDigest string
	// BodyDigest is the digest you computed over the body you received, one
	// sha-256 or sha-512 member in Content-Digest syntax (ContentDigest(body));
	// at most 160 characters. The raw body is never sent.
	BodyDigest string
}

// IdentityAgentProof is the agent proof of Agents.Verify: only an HTTP
// message signature. No proof (nil) is sent as an empty object and answered
// with classification "none". A bot-trust proof is not offered: the gateway
// refuses it (400 identity.agent_verify.proof_type_unsupported).
type IdentityAgentProof struct {
	HTTPSignature *IdentityAgentHTTPSignature
}

// IdentityAgentVerifyContext is the optional context of Agents.Verify,
// checked against the mandate's scope.
type IdentityAgentVerifyContext struct {
	// ToolName is your MCP tool or API operation name (1-128 of
	// A-Z a-z 0-9 . _ : / -).
	ToolName string
	// ProductContext is one of IdentityAgentProductContexts().
	ProductContext string
	// RecipientRef is your recipient reference (1-256 characters, no
	// surrounding spaces); stored only as a keyed hash.
	RecipientRef string
	// AccountRef is your reference of the account the action reads (same
	// rule as RecipientRef), for actions limited by data scope.
	AccountRef string
	// LookbackDays is how many days back the action reads, 0-3660 (nil
	// sends nothing), for actions limited by data scope.
	LookbackDays *int
	// InstrumentRef is your reference of the instrument (card, wallet, …)
	// the action uses (same rule as RecipientRef), for allow-listed actions.
	InstrumentRef string
	// InstitutionRef is your reference of the institution the action
	// addresses (same rule as RecipientRef), for allow-listed actions.
	InstitutionRef string
}

// IdentityAgentVerifyRequest is the request of Agents.Verify.
type IdentityAgentVerifyRequest struct {
	// AgentProof is the proof; nil is sent as an empty object (no proof).
	AgentProof *IdentityAgentProof
	// Surface is required: "api" or "mcp" (IdentityAgentSurfaces()).
	Surface string
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body (not as an Idempotency-Key header). The same key with the same
	// request returns the first answer (replayed true); with another request
	// it is 409 identity.agent_verify.idempotency_conflict.
	IdempotencyKey string
	// MandateID is the UUID of a mandate to check; needs Amount and
	// Currency unless Action is given (actions that move no money).
	MandateID string
	// Amount is a positive canonical minor-unit string ("12500"); goes with
	// Currency.
	Amount string
	// Currency is an ISO 4217 code (TRY); goes with Amount.
	Currency string
	// SubjectRef is your customer id (1-256 characters, no surrounding
	// spaces), stored only as a keyed hash; needed for a debit.
	SubjectRef string
	// Context is the optional context.
	Context *IdentityAgentVerifyContext
	// Consume asks for the mandate to be debited (nil sends nothing). The
	// server does it only for a verified agent with SubjectRef and a
	// replay-protected signature, and says why not in
	// mandateConsumption.skippedReason.
	Consume *bool
	// Reserve asks for the amount or count to be held instead of debited
	// (nil sends nothing); it cannot be true together with Consume. The
	// answer's mandateReservation carries the reservationId and its expiry
	// (see IdentityAgentMandateReservation).
	Reserve *bool
	// ReserveTTLSeconds is the life of the hold, 10-900 seconds (0 sends
	// nothing: the server default is 300); only with Reserve.
	ReserveTTLSeconds int
	// Action is what the agent is about to do: a code of
	// IdentityAgentActions() ("transfer.fast"), another "<family>.<type>"
	// code or "custom:<name>".
	Action string
	// ArgumentsDigest binds the hold to the exact tool arguments:
	// "sha256:" + 64 lowercase hex, as ArgumentsDigest returns it.
	ArgumentsDigest string
	// Include asks for optional answer blocks, values of
	// IdentityAgentVerifyIncludeValues(), each at most once: "trust" (the trust
	// layers named separately, IdentityAgentTrustLayers) and "agentHistory"
	// (facts about the publisher at your account, IdentityAgentHistorySummary).
	// Nil or empty sends nothing and the answer is unchanged.
	Include []string
	// SessionToken is the agent session token the agent presented ("ags_" +
	// 43 base64url characters, from Agents.OpenSession). With it the answer
	// carries session (IdentityAgentSessionEvidence), and the mandate is not
	// debited or held when the session is not active (session_not_active) or
	// the agent that signed this call did not open it
	// (session_binding_mismatch). Empty sends nothing. It is a secret: String
	// and GoString redact it.
	SessionToken string
}

// String redacts SessionToken (the other fields are printed as they are).
func (r IdentityAgentVerifyRequest) String() string {
	type plain IdentityAgentVerifyRequest
	copied := plain(r)
	if copied.SessionToken != "" {
		copied.SessionToken = "[REDACTED]"
	}
	return fmt.Sprintf("IdentityAgentVerifyRequest%+v", copied)
}

// GoString redacts SessionToken in %#v.
func (r IdentityAgentVerifyRequest) GoString() string { return r.String() }

// IdentityAgentCommitReservationRequest is the request of
// Agents.CommitReservation.
type IdentityAgentCommitReservationRequest struct {
	// Amount must equal the reserved amount (positive canonical minor-unit
	// string); empty for an action that moves no money.
	Amount string
	// ArgumentsDigest must equal the digest given to Verify; empty when
	// none was given.
	ArgumentsDigest string
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body.
	IdempotencyKey string
	// Confirmation is the user's passkey assertion for a challenge from
	// Agents.CreateReservationConfirmationChallenge; needed when the hold asks
	// for the user's confirmation and was not confirmed with
	// Agents.ConfirmReservation. Nil sends nothing.
	Confirmation *IdentityAgentConfirmation
	// Currency, when given, must equal the hold's currency (ISO 4217, TRY);
	// otherwise the answer is currency_mismatch and the hold stays open.
	// Empty sends nothing.
	Currency string
	// Action, when given, must equal the hold's action ("transfer.fast" or
	// "custom:<name>"); otherwise action_mismatch. Empty sends nothing.
	Action string
	// RecipientRef, when given, is your recipient reference (1-256
	// characters, no surrounding spaces): hashed by the server and compared
	// with the hold's recipient; otherwise recipient_mismatch. Never stored.
	// Empty sends nothing.
	RecipientRef string
	// AgentKeyID, when given, is the keyid of the agent call that runs the
	// tool (1-128 printable ASCII characters, no spaces): it must be the key
	// that signed the hold; otherwise agent_key_mismatch. Empty sends nothing.
	AgentKeyID string
}

// IdentityAgentReservationChallengeRequest is the optional request of
// Agents.CreateReservationConfirmationChallenge.
type IdentityAgentReservationChallengeRequest struct {
	// RecipientDisplay is the recipient as you will show it to the user,
	// masked by you ("TR** **** **** **** **** **26"): at most 128
	// characters, not blank, no control characters, at most 6 digits. It is
	// sent as given; the server trims it and returns it in
	// statement.recipient. It is not stored. Empty sends nothing.
	RecipientDisplay string
}

// IdentityAgentConfirmReservationRequest is the request of
// Agents.ConfirmReservation.
type IdentityAgentConfirmReservationRequest struct {
	// Confirmation is required: the user's passkey assertion for a challenge
	// from Agents.CreateReservationConfirmationChallenge.
	Confirmation *IdentityAgentConfirmation
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body.
	IdempotencyKey string
}

// IdentityAgentConfirmation is the user's passkey assertion
// (navigator.credentials.get), base64url as the browser returned it. The SDK
// checks its shape and sizes only; Lunixi verifies it against the key you
// registered.
type IdentityAgentConfirmation struct {
	// Type is "webauthn" (empty means "webauthn").
	Type string
	// ChallengeID is the challengeId of the challenge (a UUID).
	ChallengeID string
	// CredentialID is the credential's rawId, base64url (at most 1364
	// characters).
	CredentialID string
	// ClientDataJSON is response.clientDataJSON, base64url (at most 4096).
	ClientDataJSON string
	// AuthenticatorData is response.authenticatorData, base64url (at most
	// 2048).
	AuthenticatorData string
	// Signature is response.signature, base64url (at most 1024).
	Signature string
}

// IdentityAgentReleaseReservationRequest is the request of
// Agents.ReleaseReservation.
type IdentityAgentReleaseReservationRequest struct {
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body.
	IdempotencyKey string
}

// IdentityAgentMandateSubject is the subject of a mandate: only your own
// customer id. Type is "account" (empty means "account").
type IdentityAgentMandateSubject struct {
	Type string
	// ID is your customer id (1-256 characters, no surrounding spaces);
	// stored only as a keyed hash.
	ID string
}

// IdentityAgentMandateAgent is the agent a mandate is for: a mandate is
// granted to the publisher's agent (IssuerID).
type IdentityAgentMandateAgent struct {
	// IssuerID is required: the agent issuer id (1-128 of
	// A-Z a-z 0-9 . _ : / @ -).
	IssuerID string
	// Deprecated: ActorID is not supported. A mandate is granted to the
	// publisher's agent (IssuerID) and the server refuses agent.actorId;
	// a non-empty value fails with ErrConfiguration before sending. Leave it
	// empty. (Kept so that existing code still compiles.)
	ActorID string
}

// IdentityAgentMandateAgentView is the agent of a mandate answer.
type IdentityAgentMandateAgentView struct {
	IssuerID string `json:"issuerId"`
	// ActorID may be present on mandates created before agent.actorId was
	// removed from creation; null otherwise.
	ActorID *string `json:"actorId"`
}

// IdentityAgentMandateLimits are the amount limits of a mandate: positive
// canonical minor-unit strings, PerTransactionMax ≤ TotalMax. The three money
// fields go together. They may all be left empty only when Actions lists
// catalog codes alone (a no-money mandate; then ConfirmationAbove and
// Velocity[].MaxAmount are refused). The server refuses it unless every one
// of those actions carries no amount, and such a mandate refuses any use with
// an amount (amount_not_allowed). The zero value sends no limits at all.
type IdentityAgentMandateLimits struct {
	PerTransactionMax string
	TotalMax          string
	Currency          string
	// MaxCount is the most uses, 1-1,000,000; 0 sends no count limit.
	MaxCount int
}

// IdentityAgentMandateScope is the optional scope of a mandate.
type IdentityAgentMandateScope struct {
	// ProductContexts are values of IdentityAgentProductContexts().
	ProductContexts []string
	// RecipientRefs are allowed recipient references (at most 50); stored
	// only as keyed hashes.
	RecipientRefs []string
}

// IdentityAgentActionAttributes are the attributes of an action that is
// not in the catalog ("custom:<name>" or an unknown "<family>.<type>").
// Without them the server applies the most cautious defaults.
type IdentityAgentActionAttributes struct {
	// Nature is one of IdentityAgentActionNatures().
	Nature string `json:"nature,omitempty"`
	// LimitForms are 1-4 values of IdentityAgentActionLimitForms().
	LimitForms []string `json:"limitForms,omitempty"`
	// Risk is one of IdentityAgentActionRisks().
	Risk string `json:"risk,omitempty"`
	// Reversible tells whether the user can undo the action (nil sends
	// nothing).
	Reversible *bool `json:"reversible,omitempty"`
}

// IdentityAgentActionDataScope limits what an action may read.
type IdentityAgentActionDataScope struct {
	// AccountRefs are allowed account references (1-50); stored only as
	// keyed hashes.
	AccountRefs []string
	// LookbackDays is the most days back, 1-3660 (0 sends nothing).
	LookbackDays int
}

// IdentityAgentActionAllowList lists the references an action may address
// (each list 1-50 entries; stored only as keyed hashes).
type IdentityAgentActionAllowList struct {
	RecipientRefs   []string
	InstrumentRefs  []string
	InstitutionRefs []string
}

// IdentityAgentMandateActionLimits are the limits of one action type, in
// the mandate's currency.
type IdentityAgentMandateActionLimits struct {
	// PerTransactionMax and TotalMax are positive canonical minor-unit
	// strings (PerTransactionMax ≤ TotalMax); empty sends nothing.
	PerTransactionMax string
	TotalMax          string
	// MaxCount is the most uses, 1-1,000,000; 0 sends nothing.
	MaxCount int
	// DataScope limits what the action may read.
	DataScope *IdentityAgentActionDataScope
	// AllowList lists what the action may address.
	AllowList *IdentityAgentActionAllowList
}

// IdentityAgentMandateAction is one allowed action type of a mandate.
type IdentityAgentMandateAction struct {
	// Code is required: a code of IdentityAgentActions(), another
	// "<family>.<type>" code or "custom:<name>".
	Code string
	// Attributes only for a code outside the catalog.
	Attributes *IdentityAgentActionAttributes
	// Limits of this action type.
	Limits *IdentityAgentMandateActionLimits
	// RequiresConfirmation marks the action as needing the user's
	// confirmation (nil leaves the catalog default).
	RequiresConfirmation *bool
	// RequireBodyBound requires, for this action type, that the agent's
	// signature covers the request body; it overrides
	// Integrity.RequireBodyBound of the mandate (nil leaves the mandate's
	// value).
	RequireBodyBound *bool
}

// IdentityAgentMandateIntegrity is the integrity requirement of a mandate.
type IdentityAgentMandateIntegrity struct {
	// RequireBodyBound: when true, a call whose agent signature does not
	// cover the request body is neither debited nor held (reason
	// body_not_bound).
	RequireBodyBound bool `json:"requireBodyBound"`
}

// IdentityAgentMandateVelocity is a limit per time window, in the mandate's
// currency. At least one of MaxAmount and MaxCount is needed.
type IdentityAgentMandateVelocity struct {
	// WindowSeconds is the sliding window, 60-2,678,400 seconds.
	WindowSeconds int `json:"windowSeconds"`
	// MaxAmount is the total per window (positive canonical minor-unit
	// string); empty sends nothing.
	MaxAmount string `json:"maxAmount,omitempty"`
	// MaxCount is the uses per window, 1-1,000,000; 0 sends nothing.
	MaxCount int `json:"maxCount,omitempty"`
}

// IdentityAgentMandateCreateRequest is the request of AgentMandates.Create.
type IdentityAgentMandateCreateRequest struct {
	Subject IdentityAgentMandateSubject
	Agent   IdentityAgentMandateAgent
	Limits  IdentityAgentMandateLimits
	// Scope is optional; an empty scope is sent as {}.
	Scope *IdentityAgentMandateScope
	// ValidFrom is the start of validity; zero lets the server use now.
	ValidFrom time.Time
	// ValidUntil is required: the end of validity, at most 366 days after
	// the start.
	ValidUntil time.Time
	// Actions are the allowed action types (1-50, codes unique); when given,
	// only these are covered. Nil sends nothing.
	Actions []IdentityAgentMandateAction
	// Tools are the allowed tool names (1-50, each 1-128 of
	// A-Z a-z 0-9 . _ : / -). Nil sends nothing.
	Tools []string
	// Audience is the host the mandate is valid for (the server the agent's
	// request reached), 1-260 characters. Empty sends nothing.
	Audience string
	// Velocity are limits per time window (1-5, windows unique). Nil sends
	// nothing.
	Velocity []IdentityAgentMandateVelocity
	// ConfirmationAbove is a non-negative canonical minor-unit string: above
	// it the evidence says the user's confirmation is required ("0" is
	// valid). Empty sends nothing.
	ConfirmationAbove string
	// Integrity is the mandate's integrity requirement; nil sends nothing (no
	// requirement, unless an action sets RequireBodyBound).
	Integrity *IdentityAgentMandateIntegrity
	// Delegation lets the mandate's agent create delegated mandates
	// (AgentMandates.CreateDelegation); nil sends nothing (no delegation).
	Delegation *IdentityAgentMandateDelegation
	// Confirmation is the user's passkey assertion for a challenge from
	// AgentMandates.CreateConfirmationChallenge made with the same request
	// (that call does not send it). Nil sends nothing.
	Confirmation *IdentityAgentConfirmation
}

// IdentityAgentReservationListFilters are the filters of
// AgentMandates.ListReservations.
type IdentityAgentReservationListFilters struct {
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
	// Status is reserved, committed, released or expired (an open hold past
	// its expiry reads expired).
	Status string
}

// IdentityAgentVerificationListFilters are the filters of
// Agents.ListVerifications.
type IdentityAgentVerificationListFilters struct {
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
	// Classification is one of IdentityAgentClassifications().
	Classification string
	// MandateID is a mandate UUID.
	MandateID string
	// Action is an action code ("transfer.fast" or "custom:<name>").
	Action string
	// Recommendation is one of IdentityAgentRecommendationDecisions().
	Recommendation string
	// SessionID is an agent session UUID: the verification that opened the
	// session and those made with its token.
	SessionID string
	// CreatedFrom and CreatedTo bound the creation time, both inclusive;
	// zero sends nothing.
	CreatedFrom time.Time
	CreatedTo   time.Time
}

// IdentityAgentSessionContext is the optional context of Agents.OpenSession.
type IdentityAgentSessionContext struct {
	// ToolName is your MCP tool or API operation name (1-128 of
	// A-Z a-z 0-9 . _ : / -), for example "login".
	ToolName string
}

// IdentityAgentSessionOpenRequest is the request of Agents.OpenSession: the
// agent logs in with the user's mandate instead of the user's password.
type IdentityAgentSessionOpenRequest struct {
	// AgentProof is the signature of the agent's login request; nil is sent
	// as an empty object (no proof: the session is not opened). A
	// replay-protected signature is needed.
	AgentProof *IdentityAgentProof
	// Surface is required: "api" or "mcp" (IdentityAgentSurfaces()).
	Surface string
	// MandateID is required: the UUID of a mandate created with action
	// catalog version 2 or later that allows auth.login.
	MandateID string
	// SubjectRef is required: your customer id (1-256 characters, no
	// surrounding spaces); it must match the mandate's subject. Stored only
	// as a keyed hash.
	SubjectRef string
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body. The same key returns the same session without the token
	// (tokenReturned false, replayed true).
	IdempotencyKey string
	// TTLSeconds is the life of the session, 60-86400 seconds (0 sends
	// nothing: the server default is 900); never past the mandate's
	// validUntil.
	TTLSeconds int
	// IdleTimeoutSeconds is the idle limit, 60-3600 seconds (0 sends
	// nothing: no idle limit); renewed on every valid use.
	IdleTimeoutSeconds int
	// Context is the optional context.
	Context *IdentityAgentSessionContext
}

// IdentityAgentSessionIntrospectRequest is the request of
// Agents.IntrospectSession. String and GoString redact SessionToken.
type IdentityAgentSessionIntrospectRequest struct {
	// SessionToken is required: the token the agent presented ("ags_" + 43
	// base64url characters).
	SessionToken string
	// AgentProof is the signature of the agent's current call; with it the
	// answer carries session.binding. Nil sends nothing.
	AgentProof *IdentityAgentProof
}

// String redacts SessionToken.
func (r IdentityAgentSessionIntrospectRequest) String() string {
	return fmt.Sprintf("IdentityAgentSessionIntrospectRequest{SessionToken:[REDACTED] AgentProof:%v}", r.AgentProof)
}

// GoString redacts SessionToken in %#v.
func (r IdentityAgentSessionIntrospectRequest) GoString() string { return r.String() }

// IdentityAgentSessionRefreshRequest is the request of Agents.RefreshSession.
type IdentityAgentSessionRefreshRequest struct {
	// IdempotencyKey is required: 8-128 of A-Z a-z 0-9 . _ : -, sent in the
	// body.
	IdempotencyKey string
	// TTLSeconds is the new life, 60-86400 seconds (0 sends nothing: the life
	// given at opening); never past the mandate's validUntil.
	TTLSeconds int
}

// IdentityAgentSessionEndRequest is the request of Agents.EndSession; the
// zero value sends {} (the server records logout).
type IdentityAgentSessionEndRequest struct {
	// EndReason is one of IdentityAgentSessionRequestedEndReasons(); empty
	// sends nothing (logout).
	EndReason string
}

// IdentityAgentSessionListFilters are the filters of
// AgentMandates.ListSessions.
type IdentityAgentSessionListFilters struct {
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
	// Status is one of IdentityAgentSessionStatuses() (an active session past
	// its expiry reads expired).
	Status string
}

// IdentityAgentConfirmationPublicKey is the public JWK of a passkey: kty EC
// with crv P-256 (ES256), RSA with n and e (RS256), or OKP with crv Ed25519
// (EdDSA). Each member is base64url, at most 700 characters. There is no
// field for private members: they are never sent.
type IdentityAgentConfirmationPublicKey struct {
	Kty string `json:"kty"`
	Crv string `json:"crv,omitempty"`
	X   string `json:"x,omitempty"`
	Y   string `json:"y,omitempty"`
	N   string `json:"n,omitempty"`
	E   string `json:"e,omitempty"`
	// Alg, Use and Kid are accepted and ignored by the server.
	Alg string `json:"alg,omitempty"`
	Use string `json:"use,omitempty"`
	Kid string `json:"kid,omitempty"`
}

// IdentityAgentConfirmationKeyRegisterRequest is the request of
// AgentConfirmationKeys.Register.
type IdentityAgentConfirmationKeyRegisterRequest struct {
	// Subject is your customer (the same reference as the mandate's subject).
	Subject IdentityAgentMandateSubject
	// CredentialID is the passkey's rawId, base64url (at most 1364
	// characters); stored only as a keyed hash.
	CredentialID string
	// PublicKey is the passkey's public key.
	PublicKey IdentityAgentConfirmationPublicKey
	// Algorithm is one of IdentityAgentConfirmationAlgorithms().
	Algorithm string
	// RPID is the domain the passkey is bound to (at most 253 characters);
	// it must be one of your registered domains.
	RPID string
}

// IdentityAgentConfirmationKeyListRequest is the request of
// AgentConfirmationKeys.List. The customer id travels in the body (POST),
// never in the URL.
type IdentityAgentConfirmationKeyListRequest struct {
	Subject IdentityAgentMandateSubject
	// Status is "active" or "revoked"; empty sends nothing.
	Status string
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
}

// The types below describe parts of the answers. Verify, Create, Get,
// Revoke and the reservation calls return the envelope's data as
// json.RawMessage; decode the parts you need with json.Unmarshal. Every field
// added for action scope and reservations is optional: answers without them
// still decode.

// IdentityAgentMandateReservation is mandateReservation in the answer of
// Agents.Verify; present only when the request had Reserve.
type IdentityAgentMandateReservation struct {
	Requested bool `json:"requested"`
	Performed bool `json:"performed"`
	// SkippedReason is one of IdentityAgentConsumptionSkipReasons().
	SkippedReason string `json:"skippedReason,omitempty"`
	// Outcome is "allowed", a value of IdentityAgentMandateReasonCodes().
	Outcome string `json:"outcome,omitempty"`
	// ReservationID and ExpiresAt are present only when the hold was made.
	ReservationID string `json:"reservationId,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
	// ReservationStatus is one of IdentityAgentReservationStatuses().
	ReservationStatus string `json:"reservationStatus,omitempty"`
	Replayed          bool   `json:"replayed,omitempty"`
	// Status is the mandate status (IdentityAgentMandateStatuses()).
	Status string `json:"status,omitempty"`
	// AvailableTotal is total minus committed minus open holds, a
	// minor-unit string.
	AvailableTotal string `json:"availableTotal,omitempty"`
	// RefusedByMandateID is the mandate of a delegation chain that refused
	// (the mandate itself or an ancestor); present only on a refusal.
	RefusedByMandateID string `json:"refusedByMandateId,omitempty"`
}

// IdentityAgentReservationStep is the answer of Agents.CommitReservation,
// Agents.ConfirmReservation and Agents.ReleaseReservation. Applied false is an
// answer, not an error: Outcome says why (IdentityAgentReservationOutcomes()).
// A hold that is already confirmed answers "confirmed" with Applied false.
type IdentityAgentReservationStep struct {
	MandateID     string `json:"mandateId"`
	ReservationID string `json:"reservationId"`
	Outcome       string `json:"outcome"`
	Applied       bool   `json:"applied"`
	Replayed      bool   `json:"replayed"`
	// ReservationStatus is one of IdentityAgentReservationStatuses().
	ReservationStatus string `json:"reservationStatus"`
	// ReleaseReason is one of IdentityAgentReservationReleaseReasons() for a
	// released hold.
	ReleaseReason  string `json:"releaseReason,omitempty"`
	Status         string `json:"status"`
	ConsumedTotal  string `json:"consumedTotal"`
	ConsumedCount  int    `json:"consumedCount"`
	AvailableTotal string `json:"availableTotal"`
	// ConfirmationRequired is true when the hold asks for the user's
	// confirmation; with outcome confirmation_required or
	// confirmation_invalid the hold stays open.
	ConfirmationRequired bool `json:"confirmationRequired,omitempty"`
	// UserConfirmed (always present) is true when a verified user
	// confirmation is recorded on the hold (Agents.ConfirmReservation or a
	// commit with Confirmation); a confirmed hold that is not committed yet
	// reads ReservationStatus "reserved" and UserConfirmed true.
	UserConfirmed bool `json:"userConfirmed"`
	// ConfirmationReason is one of IdentityAgentConfirmationReasonCodes(),
	// with outcome confirmation_invalid.
	ConfirmationReason string `json:"confirmationReason,omitempty"`
	// RefusedByMandateID is the mandate of a delegation chain that refused
	// (the mandate itself or an ancestor); present only on a refusal.
	RefusedByMandateID string `json:"refusedByMandateId,omitempty"`
}

// IdentityAgentRecommendation is recommendation in the answer of
// Agents.Verify: present only when you chose an agent policy in the panel.
// It is advice about the agent's call: Lunixi never acts on it (a hold made by
// the same call stays held even when Decision is "deny") and it is not a
// payment or fraud decision.
type IdentityAgentRecommendation struct {
	// Decision is one of IdentityAgentRecommendationDecisions().
	Decision string `json:"decision"`
	// ReasonCodes are IdentityAgentRecommendationReasonCodes() values, with
	// the mandate's own reason next to mandate_refused; empty for allow.
	ReasonCodes []string `json:"reasonCodes"`
	// Policy is one of IdentityAgentPolicyPresets().
	Policy        string `json:"policy"`
	PolicyVersion int    `json:"policyVersion"`
	// WouldDecide and WouldDecideReasonCodes are present only with the
	// observe policy: what strict would have recommended.
	WouldDecide            string   `json:"wouldDecide,omitempty"`
	WouldDecideReasonCodes []string `json:"wouldDecideReasonCodes,omitempty"`
}

// IdentityAgentVerifyResultView holds the body-binding, recommendation and
// reservation fields of an Agents.Verify answer; decode the answer into it to
// read them.
type IdentityAgentVerifyResultView struct {
	// BodyBound is true when the verified signature covers content-digest
	// and that digest equals your BodyDigest. When it is false,
	// agent.reasonCodes may carry IdentityAgentContentDigestReasonCodes().
	BodyBound bool `json:"bodyBound"`
	// BodyDigestAlgorithm is one of IdentityAgentContentDigestAlgorithms(),
	// present only when BodyBound.
	BodyDigestAlgorithm string `json:"bodyDigestAlgorithm,omitempty"`
	// Recommendation is present only when you chose an agent policy. A
	// replay returns the recommendation of the first answer.
	Recommendation     *IdentityAgentRecommendation     `json:"recommendation,omitempty"`
	MandateReservation *IdentityAgentMandateReservation `json:"mandateReservation,omitempty"`
	Agent              struct {
		Mandate struct {
			// UserConfirmed is true when the mandate itself was confirmed with
			// the user's passkey when it was created (the debit or hold
			// reports mandateUserConfirmed); it is not a confirmation of this
			// use.
			UserConfirmed bool `json:"userConfirmed"`
			// ConfirmationRequired is true when the mandate asks for the
			// user's confirmation of this use.
			ConfirmationRequired bool `json:"confirmationRequired,omitempty"`
		} `json:"mandate"`
	} `json:"agent"`
	// Session is present only when the request had SessionToken.
	Session *IdentityAgentSessionEvidence `json:"session,omitempty"`
	// Trust is present only when the request had Include "trust".
	Trust *IdentityAgentTrustLayers `json:"trust,omitempty"`
	// AgentHistory is present (possibly null) only when the request had
	// Include "agentHistory"; nil when the publisher is unknown.
	AgentHistory *IdentityAgentHistorySummary `json:"agentHistory,omitempty"`
}

// IdentityAgentSessionEvidence is session in the answer of Agents.Verify
// with SessionToken.
type IdentityAgentSessionEvidence struct {
	// Status is one of IdentityAgentSessionLookupStatuses().
	Status string `json:"status"`
	// Binding is one of IdentityAgentSessionBindings(); absent with
	// not_found.
	Binding string `json:"binding,omitempty"`
}

// IdentityAgentSessionOpenSummary is session in the answer of
// Agents.OpenSession. Gate on Opened, not on the HTTP status: a session that
// was not opened is an answer (Opened false, Reason). Token is returned only
// once, on the first answer (TokenReturned true); a replay with the same
// idempotency key carries the same ID without Token. Token is a secret: keep
// it on your server, never log it. String and GoString redact it.
type IdentityAgentSessionOpenSummary struct {
	Opened        bool   `json:"opened"`
	ID            string `json:"id,omitempty"`
	MandateID     string `json:"mandateId,omitempty"`
	Token         string `json:"token,omitempty"`
	TokenReturned bool   `json:"tokenReturned,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
	// IdleExpiresAt is nil when the session has no idle limit.
	IdleExpiresAt *string `json:"idleExpiresAt,omitempty"`
	// Reason says why the session was not opened: a value of
	// IdentityAgentConsumptionSkipReasons() (session_limit,
	// catalog_version_unsupported, agent_not_verified, …) or of
	// IdentityAgentMandateReasonCodes().
	Reason string `json:"reason,omitempty"`
}

// String redacts Token.
func (s IdentityAgentSessionOpenSummary) String() string {
	token := ""
	if s.Token != "" {
		token = "[REDACTED]"
	}
	return fmt.Sprintf("IdentityAgentSessionOpenSummary{Opened:%t ID:%s MandateID:%s Token:%s TokenReturned:%t ExpiresAt:%s Reason:%s}",
		s.Opened, s.ID, s.MandateID, token, s.TokenReturned, s.ExpiresAt, s.Reason)
}

// GoString redacts Token in %#v.
func (s IdentityAgentSessionOpenSummary) GoString() string { return s.String() }

// IdentityAgentSessionOpenView holds the session fields of an
// Agents.OpenSession answer; the rest of the answer is the evidence of
// Agents.Verify (verificationId, agent, mandateConsumption, …).
type IdentityAgentSessionOpenView struct {
	VerificationID string                          `json:"verificationId"`
	Session        IdentityAgentSessionOpenSummary `json:"session"`
	// Recommendation is present only when you chose an agent policy.
	Recommendation *IdentityAgentRecommendation `json:"recommendation,omitempty"`
	// Replayed is true for a replay with the same idempotency key (no
	// Token then).
	Replayed bool `json:"replayed"`
}

// IdentityAgentSessionIntrospection is session in the answer of
// Agents.IntrospectSession. With not_found only Status is present.
type IdentityAgentSessionIntrospection struct {
	// Status is one of IdentityAgentSessionLookupStatuses().
	Status        string  `json:"status"`
	ID            string  `json:"id,omitempty"`
	MandateID     string  `json:"mandateId,omitempty"`
	ExpiresAt     string  `json:"expiresAt,omitempty"`
	IdleExpiresAt *string `json:"idleExpiresAt,omitempty"`
	// EndReason is one of IdentityAgentSessionEndReasons() for an ended or
	// expired session.
	EndReason string `json:"endReason,omitempty"`
	// Binding is one of IdentityAgentSessionBindings(), present only when the
	// request had AgentProof and the session was found.
	Binding string `json:"binding,omitempty"`
}

// IdentityAgentSessionIntrospectView is the answer of
// Agents.IntrospectSession.
type IdentityAgentSessionIntrospectView struct {
	Session IdentityAgentSessionIntrospection `json:"session"`
	// Recommendation is present only when you chose an agent policy.
	Recommendation *IdentityAgentRecommendation `json:"recommendation,omitempty"`
	CheckedAt      string                       `json:"checkedAt"`
}

// IdentityAgentSessionView is an agent session as AgentMandates.ListSessions,
// Agents.RefreshSession and Agents.EndSession return it: never the token,
// its digest or the customer reference.
type IdentityAgentSessionView struct {
	ID        string `json:"id"`
	MandateID string `json:"mandateId"`
	// Status is one of IdentityAgentSessionStatuses().
	Status string `json:"status"`
	// EndReason is one of IdentityAgentSessionEndReasons(); null while
	// active.
	EndReason *string `json:"endReason"`
	Agent     struct {
		IssuerID string  `json:"issuerId"`
		KeyID    *string `json:"keyId"`
	} `json:"agent"`
	CreatedAt     string  `json:"createdAt"`
	ExpiresAt     string  `json:"expiresAt"`
	IdleExpiresAt *string `json:"idleExpiresAt"`
	LastSeenAt    *string `json:"lastSeenAt"`
	EndedAt       *string `json:"endedAt"`
	EndedBy       *string `json:"endedBy"`
	// VerificationID is the verification that opened the session
	// (Agents.GetVerification).
	VerificationID string `json:"verificationId"`
	SubjectErased  bool   `json:"subjectErased"`
}

// IdentityAgentSessionRefreshResult is the answer of Agents.RefreshSession.
// Refreshed false is an answer, not an error: Reason is session_not_active
// or a value of IdentityAgentMandateReasonCodes().
type IdentityAgentSessionRefreshResult struct {
	Refreshed bool                     `json:"refreshed"`
	Replayed  bool                     `json:"replayed"`
	Reason    string                   `json:"reason,omitempty"`
	Session   IdentityAgentSessionView `json:"session"`
}

// IdentityAgentSessionEndResult is the answer of Agents.EndSession. Ended
// false means the session was already ended or expired.
type IdentityAgentSessionEndResult struct {
	Ended   bool                     `json:"ended"`
	Session IdentityAgentSessionView `json:"session"`
}

// IdentityAgentConfirmationChallenge is the answer of
// AgentMandates.CreateConfirmationChallenge and
// Agents.CreateReservationConfirmationChallenge. Pass Challenge (base64url)
// to the browser's passkey prompt as is; it is single use and expires after 5
// minutes.
//
// A reservation challenge (purpose "reservation_commit") is derived from the
// transaction: Challenge = base64url(SHA-256(ServerNonce bytes ‖
// ContextDigest bytes)) and ContextDigest = SHA-256 of the canonical JSON of
// Context. Check it with VerifyConfirmationChallenge, then show Statement to
// the user exactly as returned before the passkey prompt. A mandate challenge
// carries none of these four fields.
type IdentityAgentConfirmationChallenge struct {
	ChallengeID string `json:"challengeId"`
	Challenge   string `json:"challenge"`
	// Purpose is "mandate_create" or "reservation_commit".
	Purpose   string `json:"purpose"`
	ExpiresAt string `json:"expiresAt"`
	// ServerNonce is 32 random bytes, base64url (reservation only).
	ServerNonce string `json:"serverNonce,omitempty"`
	// ContextDigest is the lowercase hex SHA-256 of the canonical JSON of
	// Context (reservation only).
	ContextDigest string `json:"contextDigest,omitempty"`
	// Context is the transaction the challenge is bound to (reservation
	// only).
	Context *IdentityAgentConfirmationContext `json:"context,omitempty"`
	// Statement is what to show the user before the passkey prompt
	// (reservation only).
	Statement *IdentityAgentConfirmationStatement `json:"statement,omitempty"`
}

// IdentityAgentConfirmationContext is the transaction a reservation
// challenge is bound to. Nil pointers are JSON null; RecipientHash is present
// only when the hold carries a recipient.
type IdentityAgentConfirmationContext struct {
	// Typ is "agent_confirmation_context".
	Typ string `json:"typ"`
	// V is 1.
	V             int     `json:"v"`
	MandateID     string  `json:"mandateId"`
	ReservationID string  `json:"reservationId"`
	Action        *string `json:"action"`
	// Amount is a minor-unit string; null for an action that moves no money.
	Amount   *string `json:"amount"`
	Currency *string `json:"currency"`
	// RecipientHash is the keyed hash of the hold's recipient, never the
	// recipient itself.
	RecipientHash   string  `json:"recipientHash,omitempty"`
	ArgumentsDigest *string `json:"argumentsDigest"`
	// AgentIssuerID is the verified agent publisher.
	AgentIssuerID string `json:"agentIssuerId"`
	// AgentKeyID is the key that signed the hold; null when unknown.
	AgentKeyID *string `json:"agentKeyId"`
	// ExpiresAt is the hold's expiry (ISO 8601 with milliseconds, UTC).
	ExpiresAt string `json:"expiresAt"`
}

// IdentityAgentConfirmationStatement is what you show the user, exactly as
// returned, before the passkey prompt. Recipient is present only when you
// sent RecipientDisplay.
type IdentityAgentConfirmationStatement struct {
	Action         *string `json:"action"`
	Amount         *string `json:"amount"`
	Currency       *string `json:"currency"`
	Recipient      string  `json:"recipient,omitempty"`
	AgentPublisher string  `json:"agentPublisher"`
}

// IdentityAgentTransactionReceiptView is the answer of
// Agents.GetReservationReceipt: the receipt stored when the hold was
// committed. ReceiptDigest is the lowercase hex SHA-256 of the canonical JSON
// of Receipt. ReceiptJWS and SigningKID are present only when Verifiable is
// true (asymmetric signature; check the JWS against the JWKS).
type IdentityAgentTransactionReceiptView struct {
	ReservationID string `json:"reservationId"`
	MandateID     string `json:"mandateId"`
	// Receipt is nil after the customer's data was erased (the digest and
	// the time remain).
	Receipt       *IdentityAgentTransactionReceipt `json:"receipt"`
	ReceiptDigest string                           `json:"receiptDigest"`
	// SigningAlg is nil when the receipt could not be signed.
	SigningAlg *string `json:"signingAlg"`
	Verifiable bool    `json:"verifiable"`
	ReceiptJWS string  `json:"receiptJws,omitempty"`
	SigningKID string  `json:"signingKid,omitempty"`
	CreatedAt  string  `json:"createdAt"`
	// SubjectErasedAt is present only after the customer's data was erased.
	SubjectErasedAt string `json:"subjectErasedAt,omitempty"`
}

// IdentityAgentTransactionReceipt is the signed content of a transaction
// receipt: digests only, never a raw signature, recipient, credential or
// customer id.
type IdentityAgentTransactionReceipt struct {
	// Typ is "agent_transaction_receipt".
	Typ               string `json:"typ"`
	V                 int    `json:"v"`
	MerchantID        string `json:"merchantId"`
	MandateID         string `json:"mandateId"`
	ReservationID     string `json:"reservationId"`
	AgentVerification struct {
		VerificationID  *string `json:"verificationId"`
		IssuerID        *string `json:"issuerId"`
		KeyID           *string `json:"keyId"`
		BodyBound       *bool   `json:"bodyBound"`
		SignatureDigest *string `json:"signatureDigest"`
	} `json:"agentVerification"`
	Reservation struct {
		Action          *string `json:"action"`
		ToolName        *string `json:"toolName"`
		Amount          *string `json:"amount"`
		Currency        *string `json:"currency"`
		RecipientHash   *string `json:"recipientHash"`
		ArgumentsDigest *string `json:"argumentsDigest"`
		ReservedAt      string  `json:"reservedAt"`
		ExpiresAt       string  `json:"expiresAt"`
	} `json:"reservation"`
	// Confirmation is nil when the user did not confirm with a passkey.
	Confirmation *struct {
		Method           string  `json:"method"`
		CredentialIDHash *string `json:"credentialIdHash"`
		ChallengeID      *string `json:"challengeId"`
		Challenge        *string `json:"challenge"`
		ContextDigest    *string `json:"contextDigest"`
		StatementDigest  *string `json:"statementDigest"`
		ConfirmedAt      *string `json:"confirmedAt"`
	} `json:"confirmation"`
	CommittedAt string `json:"committedAt"`
	// Chain is present only on the receipt of a delegated mandate: the
	// mandates from the root to this one (ids and depth only).
	Chain []IdentityAgentReceiptChainLink `json:"chain,omitempty"`
}

// IdentityAgentMandateConfirmationView holds the agent, confirmation and
// erasure fields of a mandate answer.
type IdentityAgentMandateConfirmationView struct {
	Agent   IdentityAgentMandateAgentView `json:"agent"`
	Subject struct {
		Type string `json:"type"`
		// Hash is null after the customer's data was erased.
		Hash *string `json:"hash"`
	} `json:"subject"`
	// SubjectErasedAt is present only after the customer's data was erased.
	SubjectErasedAt  string `json:"subjectErasedAt,omitempty"`
	UserConfirmation struct {
		// Method is "none" or "passkey".
		Method    string `json:"method"`
		Confirmed bool   `json:"confirmed"`
		// ConfirmedAt and CredentialIDHash are present only when confirmed.
		ConfirmedAt      string `json:"confirmedAt,omitempty"`
		CredentialIDHash string `json:"credentialIdHash,omitempty"`
	} `json:"userConfirmation"`
}

// IdentityAgentReservationView is one item of AgentMandates.ListReservations.
type IdentityAgentReservationView struct {
	ID string `json:"id"`
	// Status is reserved, committed, released or expired.
	Status string `json:"status"`
	// ReleaseReason is one of IdentityAgentReservationReleaseReasons(); null
	// otherwise.
	ReleaseReason *string `json:"releaseReason"`
	Action        *string `json:"action"`
	ToolName      *string `json:"toolName"`
	// Amount is a minor-unit string; null for an action that moves no money.
	Amount               *string `json:"amount"`
	Currency             *string `json:"currency"`
	ConfirmationRequired bool    `json:"confirmationRequired"`
	UserConfirmed        bool    `json:"userConfirmed"`
	CreatedAt            string  `json:"createdAt"`
	ExpiresAt            string  `json:"expiresAt"`
	CommittedAt          *string `json:"committedAt"`
	ReleasedAt           *string `json:"releasedAt"`
	// DelegatedFromMandateID is present only on an ancestor's mirror of a
	// hold made under a delegated mandate: the delegated mandate it came from
	// (the mirror changes with that hold and cannot be committed or released
	// on its own).
	DelegatedFromMandateID string `json:"delegatedFromMandateId,omitempty"`
}

// IdentityAgentConfirmationKey is a confirmation key as Register, List and
// Revoke return it: never the public key or the raw credential id.
type IdentityAgentConfirmationKey struct {
	ID string `json:"id"`
	// Status is "active" or "revoked".
	Status  string `json:"status"`
	Subject struct {
		Type string `json:"type"`
		// Hash is null after the customer's data was erased (the key is then
		// revoked).
		Hash *string `json:"hash"`
	} `json:"subject"`
	CredentialIDHash *string `json:"credentialIdHash"`
	Algorithm        string  `json:"algorithm"`
	RPID             string  `json:"rpId"`
	CreatedBy        string  `json:"createdBy"`
	CreatedAt        string  `json:"createdAt"`
	LastUsedAt       *string `json:"lastUsedAt"`
	RevokedAt        *string `json:"revokedAt"`
}

// IdentityAgentPolicyEntry is one agent policy choice.
type IdentityAgentPolicyEntry struct {
	// Preset is one of IdentityAgentPolicyPresets().
	Preset    string `json:"preset"`
	Version   int    `json:"version"`
	ChangedBy string `json:"changedBy"`
	ChangedAt string `json:"changedAt"`
	// Change is "emergency_stop" on an entry written by an emergency stop
	// change, with OperationsSuspended and Reason; absent otherwise.
	Change              string  `json:"change,omitempty"`
	OperationsSuspended *bool   `json:"operationsSuspended,omitempty"`
	Reason              *string `json:"reason,omitempty"`
}

// IdentityAgentPolicyView is the answer of Agents.GetPolicy. Policy is nil
// when none was chosen (Verify then answers no recommendation); History is
// newest first.
type IdentityAgentPolicyView struct {
	Policy  *IdentityAgentPolicyEntry  `json:"policy"`
	History []IdentityAgentPolicyEntry `json:"history"`
}

// IdentityAgentVerificationRecord is one item of Agents.ListVerifications
// and the answer of Agents.GetVerification: the durable record of a
// verification. It carries no raw signature, customer reference or body
// digest.
type IdentityAgentVerificationRecord struct {
	VerificationID      string  `json:"verificationId"`
	SnapshotID          string  `json:"snapshotId"`
	Surface             string  `json:"surface"`
	CreatedAt           string  `json:"createdAt"`
	ComputedAt          string  `json:"computedAt"`
	Classification      string  `json:"classification"`
	DeclaredBy          string  `json:"declaredBy"`
	VerificationOutcome string  `json:"verificationOutcome"`
	VerificationPath    *string `json:"verificationPath"`
	Agent               struct {
		IssuerID *string `json:"issuerId"`
		ActorID  *string `json:"actorId"`
		KeyID    *string `json:"keyId"`
		Family   *string `json:"family"`
	} `json:"agent"`
	ReasonCodes         []string `json:"reasonCodes"`
	ProofPresent        bool     `json:"proofPresent"`
	SignatureVerified   bool     `json:"signatureVerified"`
	ReplayProtected     bool     `json:"replayProtected"`
	BodyBound           bool     `json:"bodyBound"`
	BodyDigestAlgorithm *string  `json:"bodyDigestAlgorithm"`
	ToolName            *string  `json:"toolName"`
	ProductContext      string   `json:"productContext"`
	Action              *string  `json:"action"`
	ArgumentsDigest     *string  `json:"argumentsDigest"`
	Amount              *string  `json:"amount"`
	Currency            *string  `json:"currency"`
	Mandate             struct {
		MandateID            *string `json:"mandateId"`
		Status               string  `json:"status"`
		Reason               *string `json:"reason"`
		ConfirmationRequired bool    `json:"confirmationRequired"`
	} `json:"mandate"`
	Consumption struct {
		Requested     bool    `json:"requested"`
		Performed     bool    `json:"performed"`
		Outcome       *string `json:"outcome"`
		SkippedReason *string `json:"skippedReason"`
	} `json:"consumption"`
	Reservation struct {
		Requested     bool    `json:"requested"`
		Performed     bool    `json:"performed"`
		Outcome       *string `json:"outcome"`
		SkippedReason *string `json:"skippedReason"`
		ReservationID *string `json:"reservationId"`
	} `json:"reservation"`
	// Recommendation is nil when you had no agent policy at the time.
	Recommendation *struct {
		Decision               string   `json:"decision"`
		ReasonCodes            []string `json:"reasonCodes"`
		Policy                 string   `json:"policy"`
		PolicyVersion          int      `json:"policyVersion"`
		WouldDecide            *string  `json:"wouldDecide"`
		WouldDecideReasonCodes []string `json:"wouldDecideReasonCodes"`
	} `json:"recommendation"`
	SubjectErased bool `json:"subjectErased"`
	// SessionID is the agent session the verification opened or was made
	// with (SessionToken); nil otherwise.
	SessionID *string `json:"sessionId"`
}

// IdentityAgentMandateActionView is one action type as a mandate stores it:
// references come back only as keyed hashes.
type IdentityAgentMandateActionView struct {
	Code                 string                                `json:"code"`
	Attributes           *IdentityAgentActionAttributes        `json:"attributes,omitempty"`
	Limits               *IdentityAgentMandateActionLimitsView `json:"limits,omitempty"`
	RequiresConfirmation *bool                                 `json:"requiresConfirmation,omitempty"`
	// RequireBodyBound is present only when the action was created with it.
	RequireBodyBound *bool `json:"requireBodyBound,omitempty"`
}

// IdentityAgentMandateActionLimitsView are the stored limits of one action
// type.
type IdentityAgentMandateActionLimitsView struct {
	PerTransactionMax string `json:"perTransactionMax,omitempty"`
	TotalMax          string `json:"totalMax,omitempty"`
	MaxCount          int    `json:"maxCount,omitempty"`
	DataScope         *struct {
		AccountHashes []string `json:"accountHashes,omitempty"`
		LookbackDays  int      `json:"lookbackDays,omitempty"`
	} `json:"dataScope,omitempty"`
	AllowList *struct {
		RecipientHashes   []string `json:"recipientHashes,omitempty"`
		InstrumentHashes  []string `json:"instrumentHashes,omitempty"`
		InstitutionHashes []string `json:"institutionHashes,omitempty"`
	} `json:"allowList,omitempty"`
}

// IdentityAgentActionUsage is the committed use of one action type.
type IdentityAgentActionUsage struct {
	ConsumedTotal string `json:"consumedTotal"`
	ConsumedCount int    `json:"consumedCount"`
}

// IdentityAgentMandateScopeView holds the action-scope fields of a mandate
// answer (Create, Get, List items, Revoke). They are present only on a
// mandate created with them; decode a mandate into it to read them.
type IdentityAgentMandateScopeView struct {
	Actions           []IdentityAgentMandateActionView `json:"actions,omitempty"`
	Tools             []string                         `json:"tools,omitempty"`
	Audience          string                           `json:"audience,omitempty"`
	Velocity          []IdentityAgentMandateVelocity   `json:"velocity,omitempty"`
	ConfirmationAbove string                           `json:"confirmationAbove,omitempty"`
	// ActionCatalogVersion is the catalog version the mandate was created
	// with (see IdentityAgentActionCatalogVersion).
	ActionCatalogVersion int                                 `json:"actionCatalogVersion,omitempty"`
	ActionUsage          map[string]IdentityAgentActionUsage `json:"actionUsage,omitempty"`
	// Integrity is present only on a mandate created with it.
	Integrity *IdentityAgentMandateIntegrity `json:"integrity,omitempty"`
}

// IdentityAgentMandateListFilters are the filters of AgentMandates.List.
type IdentityAgentMandateListFilters struct {
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
	// Status is one of IdentityAgentMandateStatuses().
	Status string
	// ParentMandateID lists only the direct delegated mandates of that
	// mandate (a UUID).
	ParentMandateID string
}

// Verify verifies the agent proof that reached your server and checks
// (optionally debits) an agent mandate. Every rule of the gateway is checked
// before sending and fails with ErrConfiguration naming the field, never its
// value. Gateway refusals (400, 409, 503) return *APIError; codes are the
// IdentityAgentErrorCode* constants. Decode the answer into
// IdentityAgentVerifyResultView to read bodyBound, bodyDigestAlgorithm,
// recommendation and mandateReservation.
func (a *IdentityAgentsClient) Verify(ctx context.Context, request IdentityAgentVerifyRequest) (json.RawMessage, error) {
	body, err := identityAgentVerifyBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "verifyAgent", tableCall{body: body}))
}

// CommitReservation confirms a hold that Verify made with Reserve
// (POST /api/v1/identity/agents/reservations/{reservationId}/commit). Amount
// and ArgumentsDigest must equal those of the hold. A hold that was not
// committed (expired, released, amount or arguments mismatch,
// confirmation_required, confirmation_invalid) is an answer with applied
// false and the outcome (see IdentityAgentReservationStep). With
// confirmation_required or confirmation_invalid the hold stays open: ask for
// a new challenge and commit again with Confirmation. Currency, Action,
// RecipientRef and AgentKeyID are checked only when given (currency_mismatch,
// action_mismatch, recipient_mismatch, agent_key_mismatch; the hold stays
// open). A committed hold gets a transaction receipt (GetReservationReceipt).
// A reservation that does not exist returns *APIError with StatusCode 404
// and Code IdentityAgentErrorCodeReservationNotFound.
func (a *IdentityAgentsClient) CommitReservation(ctx context.Context, reservationID string, request IdentityAgentCommitReservationRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	body, err := identityAgentCommitBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "commitAgentReservation",
		tableCall{params: map[string]string{"reservationId": id}, body: body}))
}

// ConfirmReservation verifies the user's passkey confirmation of a held
// amount before your tool runs
// (POST /api/v1/identity/agents/reservations/{reservationId}/confirm) and
// records it on the hold, which stays reserved: commit it later without
// Confirmation once your tool succeeded, or release it. Outcomes (see
// IdentityAgentReservationStep): confirmed, or confirmation_invalid (with
// confirmationReason), reservation_expired, reservation_committed,
// reservation_released with applied false; a hold that is already confirmed
// answers confirmed with applied false. A reservation that does not exist
// returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeReservationNotFound.
func (a *IdentityAgentsClient) ConfirmReservation(ctx context.Context, reservationID string, request IdentityAgentConfirmReservationRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	if request.Confirmation == nil {
		return nil, invalid("confirmation is required")
	}
	confirmation, err := identityAgentConfirmationBody(*request.Confirmation)
	if err != nil {
		return nil, err
	}
	key, err := identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "confirmAgentReservation",
		tableCall{params: map[string]string{"reservationId": id}, body: map[string]any{"confirmation": confirmation, "idempotencyKey": key}}))
}

// ReleaseReservation gives a hold back
// (POST /api/v1/identity/agents/reservations/{reservationId}/release): call
// it when your tool failed or your own rule refused. A committed hold is
// never reversed and an expired one is already released; both are answers
// with applied false. A reservation that does not exist returns *APIError
// with StatusCode 404 and Code IdentityAgentErrorCodeReservationNotFound.
func (a *IdentityAgentsClient) ReleaseReservation(ctx context.Context, reservationID string, request IdentityAgentReleaseReservationRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	key, err := identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "releaseAgentReservation",
		tableCall{params: map[string]string{"reservationId": id}, body: map[string]any{"idempotencyKey": key}}))
}

// CreateReservationConfirmationChallenge returns a single-use challenge for
// the user's passkey prompt before CommitReservation
// (POST /api/v1/identity/agents/reservations/{reservationId}/confirmation-challenge),
// bound to this open hold and valid for 5 minutes (never past the hold). The
// challenge is derived from the transaction: check the answer with
// VerifyConfirmationChallenge, show its statement to the user exactly as
// returned, then run the passkey prompt with challenge. Pass at most one
// request; its RecipientDisplay (masked by you) comes back in
// statement.recipient. The answer decodes into
// IdentityAgentConfirmationChallenge. A hold that is no longer open returns
// *APIError with StatusCode 409 and Code
// IdentityAgentErrorCodeReservationNotOpen; one that does not exist,
// StatusCode 404 and IdentityAgentErrorCodeReservationNotFound; a
// recipientDisplay the server refuses, StatusCode 400 and
// IdentityAgentErrorCodeMandateInvalidInput.
func (a *IdentityAgentsClient) CreateReservationConfirmationChallenge(ctx context.Context, reservationID string, request ...IdentityAgentReservationChallengeRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	if len(request) > 1 {
		return nil, invalid("CreateReservationConfirmationChallenge takes at most one request")
	}
	call := tableCall{params: map[string]string{"reservationId": id}}
	if len(request) == 1 && request[0].RecipientDisplay != "" {
		display, err := identityAgentRecipientDisplay(request[0].RecipientDisplay)
		if err != nil {
			return nil, err
		}
		call.body = map[string]any{"recipientDisplay": display}
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "createAgentReservationConfirmationChallenge", call))
}

// GetReservationReceipt reads the transaction receipt of a committed hold
// (GET /api/v1/identity/agents/reservations/{reservationId}/receipt): the
// agent verification (verificationId, bodyBound, signature digest), the
// hold, the user's confirmation (credential hash, challenge, context and
// statement digests) and the commit time. The answer decodes into
// IdentityAgentTransactionReceiptView. A reservation that does not exist (or
// is another merchant's) returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeReservationNotFound; one without a receipt (not
// committed, or committed before receipts existed), StatusCode 404 and
// IdentityAgentErrorCodeReceiptNotFound.
func (a *IdentityAgentsClient) GetReservationReceipt(ctx context.Context, reservationID string) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "getAgentReservationReceipt",
		tableCall{params: map[string]string{"reservationId": id}}))
}

// ListVerifications returns one page of your agent verification records,
// newest first (keyset); each item decodes into
// IdentityAgentVerificationRecord. Send NextCursor back unchanged as Cursor.
func (a *IdentityAgentsClient) ListVerifications(ctx context.Context, filters IdentityAgentVerificationListFilters) (*CursorPage, error) {
	query, err := identityAgentVerificationQuery(filters)
	if err != nil {
		return nil, err
	}
	return identityAgentPage(sendTableRoute(ctx, a.client, identityRoutes, "listAgentVerifications", tableCall{query: query}))
}

// GetVerification reads one verification record by the verificationId of
// the Verify answer (agv_ + 32 lowercase hex). Not found (or another
// merchant's) returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeVerificationNotFound.
func (a *IdentityAgentsClient) GetVerification(ctx context.Context, verificationID string) (json.RawMessage, error) {
	id := strings.TrimSpace(verificationID)
	if !identityAgentVerificationID.MatchString(id) {
		return nil, invalid("verificationId has an invalid format")
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "getAgentVerification",
		tableCall{params: map[string]string{"verificationId": id}}))
}

// GetPolicy reads the agent policy you chose in the panel (decode into
// IdentityAgentPolicyView). Read only: the policy is changed in the panel.
func (a *IdentityAgentsClient) GetPolicy(ctx context.Context) (json.RawMessage, error) {
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "getAgentPolicy", tableCall{}))
}

// OpenSession opens an agent session (POST /api/v1/identity/agents/sessions):
// the agent logs in with the user's mandate instead of the user's password.
// The proof is verified as in Verify, the mandate must allow auth.login (a
// mandate created before action catalog version 2 cannot open sessions) and
// one login is debited. The answer is the evidence of Verify plus session
// (decode into IdentityAgentSessionOpenView): gate on session.opened, not on
// the HTTP status. The token is returned once: store it on your server
// (never in a URL or a log) and give it to the agent; a replay with the same
// IdempotencyKey returns the same session id without the token. At most 10
// open sessions per mandate (reason session_limit). Evidence only: whether
// to let the agent in is your decision.
func (a *IdentityAgentsClient) OpenSession(ctx context.Context, request IdentityAgentSessionOpenRequest) (json.RawMessage, error) {
	body, err := identityAgentSessionOpenBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "openAgentSession", tableCall{body: body}))
}

// IntrospectSession tells whether a session token is still valid and,
// with AgentProof, whether the agent that signed the current call opened it
// (POST /api/v1/identity/agents/sessions/introspect). Decode into
// IdentityAgentSessionIntrospectView: allow the call only for status active
// (and binding matched when you sent a proof). An unknown token and another
// merchant's token both answer not_found. An active session's idle timeout
// is renewed; an ended or expired one is never revived. The token travels in
// the body and never appears in an error.
func (a *IdentityAgentsClient) IntrospectSession(ctx context.Context, request IdentityAgentSessionIntrospectRequest) (json.RawMessage, error) {
	token, err := identityAgentSessionToken(request.SessionToken, true)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"sessionToken": token}
	if request.AgentProof != nil {
		if body["agentProof"], err = identityAgentProofBody(request.AgentProof); err != nil {
			return nil, err
		}
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "introspectAgentSession", tableCall{body: body}))
}

// RefreshSession extends an active session within the mandate's validity
// (POST /api/v1/identity/agents/sessions/{sessionId}/refresh); the token does
// not change. The mandate must allow auth.token_refresh (one use is
// debited). Decode into IdentityAgentSessionRefreshResult: refreshed false
// is an answer with a reason. A session that does not exist returns
// *APIError with StatusCode 404.
func (a *IdentityAgentsClient) RefreshSession(ctx context.Context, sessionID string, request IdentityAgentSessionRefreshRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(sessionID, "sessionId")
	if err != nil {
		return nil, err
	}
	key, err := identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"idempotencyKey": key}
	if request.TTLSeconds != 0 {
		if body["ttlSeconds"], err = identityAgentInteger(request.TTLSeconds, "ttlSeconds", identityAgentMinSessionTTL, identityAgentMaxSessionTTL); err != nil {
			return nil, err
		}
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "refreshAgentSession",
		tableCall{params: map[string]string{"sessionId": id}, body: body}))
}

// EndSession ends a session at once (logout)
// (POST /api/v1/identity/agents/sessions/{sessionId}/end). It is idempotent:
// an already ended or expired session answers ended false. Decode into
// IdentityAgentSessionEndResult. A session that does not exist returns
// *APIError with StatusCode 404.
func (a *IdentityAgentsClient) EndSession(ctx context.Context, sessionID string, request IdentityAgentSessionEndRequest) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(sessionID, "sessionId")
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if request.EndReason != "" {
		if body["endReason"], err = identityAgentOneOf(request.EndReason, "endReason", identityAgentSessionRequestedEndReasons); err != nil {
			return nil, err
		}
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "endAgentSession",
		tableCall{params: map[string]string{"sessionId": id}, body: body}))
}

// ContentDigest returns the digest of a request body you received, in
// Content-Digest syntax: "sha-256=:" + base64 of SHA-256 over the body bytes +
// ":". A string is hashed as its UTF-8 bytes, a []byte as it is. Send it as
// IdentityAgentHTTPSignature.BodyDigest next to the agent's own
// Content-Digest header; call it with the raw body exactly as it arrived,
// before any JSON decoding.
func ContentDigest[Body string | []byte](body Body) string {
	sum := sha256.Sum256([]byte(body))
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// Create creates a mandate and returns it (id, status, limits, usage,
// validUntil, …). With Confirmation (a passkey assertion for a challenge
// from CreateConfirmationChallenge made with the same request), an assertion
// that is not accepted creates no mandate: *APIError with StatusCode 400 and
// Code IdentityAgentErrorCodeMandateConfirmationInvalid (details.reason is
// one of IdentityAgentConfirmationReasonCodes()).
func (m *IdentityAgentMandatesClient) Create(ctx context.Context, request IdentityAgentMandateCreateRequest) (json.RawMessage, error) {
	body, err := identityAgentMandateBody(request)
	if err != nil {
		return nil, err
	}
	if request.Confirmation != nil {
		if body["confirmation"], err = identityAgentConfirmationBody(*request.Confirmation); err != nil {
			return nil, err
		}
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "createAgentMandate", tableCall{body: body}))
}

// CreateConfirmationChallenge returns a single-use challenge (5 minutes) for
// the user's passkey prompt before Create
// (POST /api/v1/identity/agent-mandates/confirmation-challenges). request is
// the create request you are about to send: the challenge is bound to that
// body (Confirmation is not sent), so send exactly the same request to Create
// afterwards, with Confirmation set. The answer decodes into
// IdentityAgentConfirmationChallenge.
func (m *IdentityAgentMandatesClient) CreateConfirmationChallenge(ctx context.Context, request IdentityAgentMandateCreateRequest) (json.RawMessage, error) {
	body, err := identityAgentMandateBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "createAgentMandateConfirmationChallenge", tableCall{body: body}))
}

// ListReservations returns one page of the holds of a mandate, newest first
// (keyset); each item decodes into IdentityAgentReservationView. A mandate
// that does not exist returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeMandateNotFound.
func (m *IdentityAgentMandatesClient) ListReservations(ctx context.Context, mandateID string, filters IdentityAgentReservationListFilters) (*CursorPage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	query, err := identityAgentPageQuery(filters.Limit, filters.Cursor)
	if err != nil {
		return nil, err
	}
	if filters.Status != "" {
		if query["status"], err = identityAgentOneOf(filters.Status, "status", identityAgentReservationListStatuses); err != nil {
			return nil, err
		}
	}
	return identityAgentPage(sendTableRoute(ctx, m.client, identityRoutes, "listAgentMandateReservations",
		tableCall{params: map[string]string{"mandateId": id}, query: query}))
}

// ListSessions returns one page of the agent sessions of a mandate, newest
// first (keyset); each item decodes into IdentityAgentSessionView (never the
// token). A mandate that does not exist returns *APIError with StatusCode 404
// and Code IdentityAgentErrorCodeMandateNotFound.
func (m *IdentityAgentMandatesClient) ListSessions(ctx context.Context, mandateID string, filters IdentityAgentSessionListFilters) (*CursorPage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	query, err := identityAgentPageQuery(filters.Limit, filters.Cursor)
	if err != nil {
		return nil, err
	}
	if filters.Status != "" {
		if query["status"], err = identityAgentOneOf(filters.Status, "status", identityAgentSessionStatuses); err != nil {
			return nil, err
		}
	}
	return identityAgentPage(sendTableRoute(ctx, m.client, identityRoutes, "listAgentMandateSessions",
		tableCall{params: map[string]string{"mandateId": id}, query: query}))
}

// Register registers the public key of a user's passkey and returns the key
// (decode into IdentityAgentConfirmationKey). A credential that is already
// an active key returns *APIError with StatusCode 409 and Code
// IdentityAgentErrorCodeConfirmationKeyAlreadyRegistered; an RPID that is
// not one of your registered domains, 400 and
// IdentityAgentErrorCodeConfirmationKeyRPIDNotRegistered.
func (k *IdentityAgentConfirmationKeysClient) Register(ctx context.Context, request IdentityAgentConfirmationKeyRegisterRequest) (json.RawMessage, error) {
	body, err := identityAgentRegisterKeyBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, k.client, identityRoutes, "registerAgentConfirmationKey", tableCall{body: body}))
}

// List returns one page of the keys of one customer, newest first (keyset);
// each item decodes into IdentityAgentConfirmationKey.
func (k *IdentityAgentConfirmationKeysClient) List(ctx context.Context, request IdentityAgentConfirmationKeyListRequest) (*CursorPage, error) {
	subject, err := identityAgentSubject(request.Subject)
	if err != nil {
		return nil, err
	}
	body, err := identityAgentPageQuery(request.Limit, request.Cursor)
	if err != nil {
		return nil, err
	}
	body["subject"] = subject
	if request.Status != "" {
		if body["status"], err = identityAgentOneOf(request.Status, "status", identityAgentConfirmationKeyStatuses); err != nil {
			return nil, err
		}
	}
	return identityAgentPage(sendTableRoute(ctx, k.client, identityRoutes, "listAgentConfirmationKeys", tableCall{body: body}))
}

// Revoke revokes a key; revoking a revoked key returns it unchanged. A
// revoked key verifies nothing. Not found returns *APIError with StatusCode
// 404 and Code IdentityAgentErrorCodeConfirmationKeyNotFound.
func (k *IdentityAgentConfirmationKeysClient) Revoke(ctx context.Context, keyID string) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(keyID, "keyId")
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, k.client, identityRoutes, "revokeAgentConfirmationKey",
		tableCall{params: map[string]string{"keyId": id}}))
}

// Get reads one mandate.
func (m *IdentityAgentMandatesClient) Get(ctx context.Context, mandateID string) (json.RawMessage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "getAgentMandate", tableCall{params: map[string]string{"mandateId": id}}))
}

// List returns one page of mandates, newest first (keyset). Send NextCursor
// back unchanged as Cursor.
func (m *IdentityAgentMandatesClient) List(ctx context.Context, filters IdentityAgentMandateListFilters) (*CursorPage, error) {
	query, err := identityAgentListQuery(filters)
	if err != nil {
		return nil, err
	}
	return identityAgentPage(sendTableRoute(ctx, m.client, identityRoutes, "listAgentMandates", tableCall{query: query}))
}

// Revoke revokes a mandate; revoking a revoked mandate returns it unchanged.
// Its open holds are released, its agent sessions end and its delegated
// mandates are revoked too. reason is optional (at most 256 characters; empty
// sends {}).
func (m *IdentityAgentMandatesClient) Revoke(ctx context.Context, mandateID, reason string) (json.RawMessage, error) {
	id, err := identityAgentMandateID(mandateID)
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if reason != "" {
		if utf8.RuneCountInString(reason) > identityAgentMaxReason {
			return nil, invalid(fmt.Sprintf("reason is longer than %d characters", identityAgentMaxReason))
		}
		body["reason"] = reason
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "revokeAgentMandate", tableCall{params: map[string]string{"mandateId": id}, body: body}))
}

// The request checks below mirror the gateway and identity validation (the
// Node SDK's agent-request.js), so that a request the gateway would refuse
// fails before it leaves the process. Messages name the field, never its
// value: signature headers, customer and recipient references stay out.

const (
	identityAgentMaxSignatureHeader = 8192
	identityAgentMaxAuthority       = 255
	identityAgentMaxPath            = 2048
	identityAgentMaxReference       = 256
	identityAgentMaxCursor          = 512
	identityAgentMaxReason          = 256
	identityAgentMaxRecipients      = 50
	identityAgentMaxCount           = 1000000
	identityAgentMaxPage            = 100
	identityAgentMinReserveTTL      = 10
	identityAgentMaxReserveTTL      = 900
	identityAgentMaxLookbackDays    = 3660
	identityAgentMaxActions         = 50
	identityAgentMaxTools           = 50
	identityAgentMaxListRefs        = 50
	identityAgentMaxVelocityRules   = 5
	identityAgentMinVelocityWindow  = 60
	identityAgentMaxVelocityWindow  = 2678400
	identityAgentMaxAudience        = 260
	identityAgentMaxBodyDigest      = 160
	identityAgentMaxCredentialID    = 1364
	identityAgentMaxJWKMember       = 700
	identityAgentMaxRPID            = 253
	identityAgentMinSessionTTL      = 60
	identityAgentMaxSessionTTL      = 86400
	identityAgentMinSessionIdle     = 60
	identityAgentMaxSessionIdle     = 3600
	// identityAgentMaxRecipientDisplay and identityAgentMaxRecipientDigits
	// bound the masked recipientDisplay of a reservation challenge.
	identityAgentMaxRecipientDisplay = 128
	identityAgentMaxRecipientDigits  = 6
)

var (
	identityAgentIdempotencyKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)
	identityAgentToolName       = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,128}$`)
	identityAgentID             = regexp.MustCompile(`^[A-Za-z0-9._:/@-]{1,128}$`)
	identityAgentMethod         = regexp.MustCompile(`^[A-Za-z]{1,16}$`)
	identityAgentCurrency       = regexp.MustCompile(`^[A-Z]{3}$`)
	// No leading or trailing whitespace (identity REF pattern); the length
	// is checked separately.
	identityAgentReference = regexp.MustCompile(`^[^\s\x0B\p{Z}\x{FEFF}](?:.*[^\s\x0B\p{Z}\x{FEFF}])?$`)
	identityAgentUUID      = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	// An action code: "<family>.<type>" or "custom:<name>".
	identityAgentActionCode = regexp.MustCompile(`^(?:[a-z][a-z0-9_]{0,31}\.[a-z][a-z0-9_]{0,63}|custom:[a-z0-9][a-z0-9._-]{0,63})$`)
	identityAgentDigest     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// One Content-Digest member computed over the body you received.
	identityAgentBodyDigest     = regexp.MustCompile(`^(?:sha-256|sha-512)=:[A-Za-z0-9+/]+={0,2}:$`)
	identityAgentBase64URL      = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	identityAgentVerificationID = regexp.MustCompile(`^agv_[0-9a-f]{32}$`)
	// An agent session token: "ags_" + base64url of 32 bytes.
	identityAgentSessionTokenPattern = regexp.MustCompile(`^ags_[A-Za-z0-9_-]{43}$`)
	// An agent signing key id (keyid): 1-128 printable ASCII characters
	// without spaces.
	identityAgentKeyID = regexp.MustCompile(`^[\x21-\x7e]{1,128}$`)
	// A shared publisher directory entry id.
	identityAgentDirectoryIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	// Agent endpoint domain parts (the server's parseAgentEndpointDomain).
	identityAgentPortPattern        = regexp.MustCompile(`^[0-9]{1,5}$`)
	identityAgentDigitsPattern      = regexp.MustCompile(`^[0-9]+$`)
	identityAgentDomainLabelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	identityAgentIPv4Pattern        = regexp.MustCompile(`^(?:(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9][0-9]|[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9][0-9]|[0-9])$`)

	identityAgentReservationListStatuses = []string{"reserved", "committed", "released", "expired"}
)

// identityAgentText checks a given (non-empty) text: length, then format.
func identityAgentText(value, field string, pattern *regexp.Regexp, max int, required bool) (string, error) {
	if value == "" {
		if required {
			return "", invalid(field + " is required")
		}
		return "", nil
	}
	if max > 0 && utf8.RuneCountInString(value) > max {
		return "", invalid(fmt.Sprintf("%s is longer than %d characters", field, max))
	}
	if pattern != nil && !pattern.MatchString(value) {
		return "", invalid(field + " has an invalid format")
	}
	return value, nil
}

func identityAgentOneOf(value, field string, allowed []string) (string, error) {
	if !slices.Contains(allowed, value) {
		return "", invalid(field + " must be one of " + strings.Join(allowed, ", "))
	}
	return value, nil
}

// identityAgentMinor is a positive canonical minor-unit string within the
// signed 64-bit range.
func identityAgentMinor(value, field string) (string, error) {
	if !validMinor(value, true, false) {
		return "", invalid(field + " must be a canonical string in minor units")
	}
	return value, nil
}

// identityAgentMandateID is the UUID the create call returned (trimmed).
func identityAgentMandateID(value string) (string, error) {
	return identityAgentUUIDText(value, "mandateId")
}

// identityAgentUUIDText is a UUID the server returned (trimmed).
func identityAgentUUIDText(value, field string) (string, error) {
	id := strings.TrimSpace(value)
	if !identityAgentUUID.MatchString(id) {
		return "", invalid(field + " must be a UUID")
	}
	return id, nil
}

// identityAgentInteger checks an integer within [min, max].
func identityAgentInteger(value int, field string, min, max int) (int, error) {
	if value < min || value > max {
		return 0, invalid(fmt.Sprintf("%s must be an integer from %d to %d", field, min, max))
	}
	return value, nil
}

// identityAgentRefs checks an optional list of 1-max references (nil sends
// nothing).
func identityAgentRefs(values []string, field string, max int) ([]string, error) {
	if values == nil {
		return nil, nil
	}
	if len(values) == 0 || len(values) > max {
		return nil, invalid(fmt.Sprintf("%s must be a list of 1 to %d entries", field, max))
	}
	out := make([]string, 0, len(values))
	for index, entry := range values {
		value, err := identityAgentText(entry, fmt.Sprintf("%s[%d]", field, index), identityAgentReference, identityAgentMaxReference, true)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

// identityAgentPutText sets a checked optional text when given.
func identityAgentPutText(out map[string]any, key, value, field string, pattern *regexp.Regexp, max int) error {
	text, err := identityAgentText(value, field, pattern, max, false)
	if err != nil {
		return err
	}
	if text != "" {
		out[key] = text
	}
	return nil
}

func identityAgentSignature(proof IdentityAgentHTTPSignature) (map[string]any, error) {
	out := map[string]any{}
	for _, header := range []struct{ name, value string }{
		{"signature", proof.Signature}, {"signatureInput", proof.SignatureInput}, {"signatureAgent", proof.SignatureAgent},
	} {
		text, err := identityAgentText(header.value, "agentProof.httpSignature."+header.name, nil, identityAgentMaxSignatureHeader, false)
		if err != nil {
			return nil, err
		}
		if text != "" {
			out[header.name] = text
		}
	}
	method, err := identityAgentText(proof.Method, "agentProof.httpSignature.method", identityAgentMethod, 0, true)
	if err != nil {
		return nil, err
	}
	out["method"] = strings.ToUpper(method)
	if out["authority"], err = identityAgentText(proof.Authority, "agentProof.httpSignature.authority", nil, identityAgentMaxAuthority, true); err != nil {
		return nil, err
	}
	path, err := identityAgentText(proof.Path, "agentProof.httpSignature.path", nil, identityAgentMaxPath, true)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(path, "/") {
		return nil, invalid(`agentProof.httpSignature.path must start with "/"`)
	}
	out["path"] = path
	query, err := identityAgentText(proof.Query, "agentProof.httpSignature.query", nil, identityAgentMaxPath, false)
	if err != nil {
		return nil, err
	}
	if query != "" {
		out["query"] = strings.TrimPrefix(query, "?")
	}
	if err = identityAgentPutText(out, "contentDigest", proof.ContentDigest, "agentProof.httpSignature.contentDigest", nil, identityAgentMaxSignatureHeader); err != nil {
		return nil, err
	}
	if err = identityAgentPutText(out, "bodyDigest", proof.BodyDigest, "agentProof.httpSignature.bodyDigest", identityAgentBodyDigest, identityAgentMaxBodyDigest); err != nil {
		return nil, err
	}
	return out, nil
}

func identityAgentVerifyContext(verifyContext *IdentityAgentVerifyContext) (map[string]any, error) {
	if verifyContext == nil {
		return nil, nil
	}
	out := map[string]any{}
	toolName, err := identityAgentText(verifyContext.ToolName, "context.toolName", identityAgentToolName, 0, false)
	if err != nil {
		return nil, err
	}
	if toolName != "" {
		out["toolName"] = toolName
	}
	if verifyContext.ProductContext != "" {
		if out["productContext"], err = identityAgentOneOf(verifyContext.ProductContext, "context.productContext", identityAgentProductContexts); err != nil {
			return nil, err
		}
	}
	for _, ref := range []struct{ name, value string }{
		{"recipientRef", verifyContext.RecipientRef}, {"accountRef", verifyContext.AccountRef},
		{"instrumentRef", verifyContext.InstrumentRef}, {"institutionRef", verifyContext.InstitutionRef},
	} {
		if err = identityAgentPutText(out, ref.name, ref.value, "context."+ref.name, identityAgentReference, identityAgentMaxReference); err != nil {
			return nil, err
		}
	}
	if verifyContext.LookbackDays != nil {
		if out["lookbackDays"], err = identityAgentInteger(*verifyContext.LookbackDays, "context.lookbackDays", 0, identityAgentMaxLookbackDays); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// identityAgentVerifyBody is the body of POST /api/v1/identity/agents/verify:
// Surface and IdempotencyKey are required; MandateID needs Amount unless
// Action is given; Amount and Currency go together; Reserve and Consume
// cannot both be true; ReserveTTLSeconds only with Reserve.
func identityAgentVerifyBody(request IdentityAgentVerifyRequest) (map[string]any, error) {
	proof, err := identityAgentProofBody(request.AgentProof)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"agentProof": proof}
	if body["surface"], err = identityAgentOneOf(request.Surface, "surface", identityAgentSurfaces); err != nil {
		return nil, err
	}
	if body["idempotencyKey"], err = identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true); err != nil {
		return nil, err
	}
	if err = identityAgentPutText(body, "action", request.Action, "action", identityAgentActionCode, 0); err != nil {
		return nil, err
	}
	if request.MandateID != "" {
		if body["mandateId"], err = identityAgentMandateID(request.MandateID); err != nil {
			return nil, err
		}
		if request.Amount == "" && request.Action == "" {
			return nil, invalid("amount is required with mandateId unless action is given")
		}
	}
	if (request.Amount != "") != (request.Currency != "") {
		return nil, invalid("amount and currency go together")
	}
	if request.Amount != "" {
		if body["amount"], err = identityAgentMinor(request.Amount, "amount"); err != nil {
			return nil, err
		}
		if body["currency"], err = identityAgentText(request.Currency, "currency", identityAgentCurrency, 0, true); err != nil {
			return nil, err
		}
	}
	subjectRef, err := identityAgentText(request.SubjectRef, "subjectRef", identityAgentReference, identityAgentMaxReference, false)
	if err != nil {
		return nil, err
	}
	if subjectRef != "" {
		body["subjectRef"] = subjectRef
	}
	verifyContext, err := identityAgentVerifyContext(request.Context)
	if err != nil {
		return nil, err
	}
	if verifyContext != nil {
		body["context"] = verifyContext
	}
	if request.Consume != nil {
		body["consume"] = *request.Consume
	}
	reserve := request.Reserve != nil && *request.Reserve
	if request.Reserve != nil {
		if reserve && request.Consume != nil && *request.Consume {
			return nil, invalid("reserve and consume cannot both be true")
		}
		body["reserve"] = *request.Reserve
	}
	if request.ReserveTTLSeconds != 0 {
		if !reserve {
			return nil, invalid("reserveTtlSeconds is accepted only with reserve")
		}
		if body["reserveTtlSeconds"], err = identityAgentInteger(request.ReserveTTLSeconds, "reserveTtlSeconds",
			identityAgentMinReserveTTL, identityAgentMaxReserveTTL); err != nil {
			return nil, err
		}
	}
	if err = identityAgentPutText(body, "argumentsDigest", request.ArgumentsDigest, "argumentsDigest", identityAgentDigest, 0); err != nil {
		return nil, err
	}
	if request.SessionToken != "" {
		if body["sessionToken"], err = identityAgentSessionToken(request.SessionToken, false); err != nil {
			return nil, err
		}
	}
	include, err := identityAgentVerifyInclude(request.Include)
	if err != nil {
		return nil, err
	}
	if include != nil {
		body["include"] = include
	}
	return body, nil
}

// identityAgentProofBody is agentProof: only an HTTP message signature; nil
// is an empty object (no proof).
func identityAgentProofBody(proof *IdentityAgentProof) (map[string]any, error) {
	out := map[string]any{}
	if proof != nil && proof.HTTPSignature != nil {
		signature, err := identityAgentSignature(*proof.HTTPSignature)
		if err != nil {
			return nil, err
		}
		out["httpSignature"] = signature
	}
	return out, nil
}

// identityAgentSessionToken checks an agent session token. The message
// names the field, never the token.
func identityAgentSessionToken(value string, required bool) (string, error) {
	return identityAgentText(value, "sessionToken", identityAgentSessionTokenPattern, 0, required)
}

// identityAgentSessionOpenBody is the body of
// POST /api/v1/identity/agents/sessions: Surface, MandateID, SubjectRef and
// IdempotencyKey are required.
func identityAgentSessionOpenBody(request IdentityAgentSessionOpenRequest) (map[string]any, error) {
	proof, err := identityAgentProofBody(request.AgentProof)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"agentProof": proof}
	if body["surface"], err = identityAgentOneOf(request.Surface, "surface", identityAgentSurfaces); err != nil {
		return nil, err
	}
	if body["mandateId"], err = identityAgentMandateID(request.MandateID); err != nil {
		return nil, err
	}
	if body["subjectRef"], err = identityAgentText(request.SubjectRef, "subjectRef", identityAgentReference, identityAgentMaxReference, true); err != nil {
		return nil, err
	}
	if body["idempotencyKey"], err = identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true); err != nil {
		return nil, err
	}
	if request.TTLSeconds != 0 {
		if body["ttlSeconds"], err = identityAgentInteger(request.TTLSeconds, "ttlSeconds", identityAgentMinSessionTTL, identityAgentMaxSessionTTL); err != nil {
			return nil, err
		}
	}
	if request.IdleTimeoutSeconds != 0 {
		if body["idleTimeoutSeconds"], err = identityAgentInteger(request.IdleTimeoutSeconds, "idleTimeoutSeconds",
			identityAgentMinSessionIdle, identityAgentMaxSessionIdle); err != nil {
			return nil, err
		}
	}
	if request.Context != nil {
		toolName, err := identityAgentText(request.Context.ToolName, "context.toolName", identityAgentToolName, 0, false)
		if err != nil {
			return nil, err
		}
		if toolName != "" {
			body["context"] = map[string]any{"toolName": toolName}
		}
	}
	return body, nil
}

// identityAgentCommitBody is the body of the reservation commit.
func identityAgentCommitBody(request IdentityAgentCommitReservationRequest) (map[string]any, error) {
	key, err := identityAgentText(request.IdempotencyKey, "idempotencyKey", identityAgentIdempotencyKey, 0, true)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"idempotencyKey": key}
	if request.Amount != "" {
		if body["amount"], err = identityAgentMinor(request.Amount, "amount"); err != nil {
			return nil, err
		}
	}
	if err = identityAgentPutText(body, "argumentsDigest", request.ArgumentsDigest, "argumentsDigest", identityAgentDigest, 0); err != nil {
		return nil, err
	}
	if request.Confirmation != nil {
		if body["confirmation"], err = identityAgentConfirmationBody(*request.Confirmation); err != nil {
			return nil, err
		}
	}
	for _, field := range []struct {
		key, value string
		pattern    *regexp.Regexp
		max        int
	}{
		{"currency", request.Currency, identityAgentCurrency, 0},
		{"action", request.Action, identityAgentActionCode, 0},
		{"recipientRef", request.RecipientRef, identityAgentReference, identityAgentMaxReference},
		{"agentKeyId", request.AgentKeyID, identityAgentKeyID, 0},
	} {
		if err = identityAgentPutText(body, field.key, field.value, field.key, field.pattern, field.max); err != nil {
			return nil, err
		}
	}
	return body, nil
}

// identityAgentRecipientDisplay checks the masked recipient of a reservation
// challenge as the Node SDK does: at most 128 UTF-16 code units as given and
// at least one after trimming; the trimmed text has no control or
// line-separator characters and at most 6 decimal digits. The value is sent
// as given (the server trims it). Messages never carry the value.
func identityAgentRecipientDisplay(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", invalid("recipientDisplay has an invalid format")
	}
	display := strings.TrimFunc(value, identityAgentJSWhitespace)
	if display == "" || len(utf16.Encode([]rune(value))) > identityAgentMaxRecipientDisplay {
		return "", invalid(fmt.Sprintf("recipientDisplay must be 1 to %d characters", identityAgentMaxRecipientDisplay))
	}
	digits := 0
	for _, r := range display {
		if r <= 0x1f || (r >= 0x7f && r <= 0x9f) || r == 0x2028 || r == 0x2029 {
			return "", invalid("recipientDisplay has an invalid format")
		}
		if unicode.Is(unicode.Nd, r) {
			digits++
		}
	}
	if digits > identityAgentMaxRecipientDigits {
		return "", invalid(fmt.Sprintf("recipientDisplay must be masked: at most %d digits", identityAgentMaxRecipientDigits))
	}
	return value, nil
}

// identityAgentJSWhitespace is the whitespace JavaScript's String.trim
// removes (WhiteSpace and LineTerminator).
func identityAgentJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x2028, 0x2029, 0xFEFF:
		return true
	}
	return unicode.Is(unicode.Zs, r)
}

// identityAgentConfirmationBody is the passkey assertion: shape and sizes
// only.
func identityAgentConfirmationBody(confirmation IdentityAgentConfirmation) (map[string]any, error) {
	if confirmation.Type != "" && confirmation.Type != "webauthn" {
		return nil, invalid("confirmation.type must be webauthn")
	}
	challengeID, err := identityAgentUUIDText(confirmation.ChallengeID, "confirmation.challengeId")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"type": "webauthn", "challengeId": challengeID}
	for _, part := range []struct {
		name, value string
		max         int
	}{
		{"credentialId", confirmation.CredentialID, identityAgentMaxCredentialID},
		{"clientDataJSON", confirmation.ClientDataJSON, 4096},
		{"authenticatorData", confirmation.AuthenticatorData, 2048},
		{"signature", confirmation.Signature, 1024},
	} {
		if out[part.name], err = identityAgentText(part.value, "confirmation."+part.name, identityAgentBase64URL, part.max, true); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// identityAgentSubject is the subject of a mandate or a confirmation key.
func identityAgentSubject(subject IdentityAgentMandateSubject) (map[string]any, error) {
	if subject.Type != "" && subject.Type != "account" {
		return nil, invalid("subject.type must be account")
	}
	id, err := identityAgentText(subject.ID, "subject.id", identityAgentReference, identityAgentMaxReference, true)
	if err != nil {
		return nil, err
	}
	return map[string]any{"type": "account", "id": id}, nil
}

// identityAgentRegisterKeyBody is the body of
// POST /api/v1/identity/agent-confirmation-keys.
func identityAgentRegisterKeyBody(request IdentityAgentConfirmationKeyRegisterRequest) (map[string]any, error) {
	subject, err := identityAgentSubject(request.Subject)
	if err != nil {
		return nil, err
	}
	credentialID, err := identityAgentText(request.CredentialID, "credentialId", identityAgentBase64URL, identityAgentMaxCredentialID, true)
	if err != nil {
		return nil, err
	}
	key := request.PublicKey
	jwk := map[string]any{}
	if jwk["kty"], err = identityAgentOneOf(key.Kty, "publicKey.kty", []string{"EC", "RSA", "OKP"}); err != nil {
		return nil, err
	}
	if key.Crv != "" {
		if jwk["crv"], err = identityAgentOneOf(key.Crv, "publicKey.crv", []string{"P-256", "Ed25519"}); err != nil {
			return nil, err
		}
	}
	for _, member := range []struct{ name, value string }{{"x", key.X}, {"y", key.Y}, {"n", key.N}, {"e", key.E}} {
		if err = identityAgentPutText(jwk, member.name, member.value, "publicKey."+member.name, identityAgentBase64URL, identityAgentMaxJWKMember); err != nil {
			return nil, err
		}
	}
	if err = identityAgentPutText(jwk, "alg", key.Alg, "publicKey.alg", nil, 16); err != nil {
		return nil, err
	}
	if key.Use != "" {
		if jwk["use"], err = identityAgentOneOf(key.Use, "publicKey.use", []string{"sig"}); err != nil {
			return nil, err
		}
	}
	if err = identityAgentPutText(jwk, "kid", key.Kid, "publicKey.kid", nil, 128); err != nil {
		return nil, err
	}
	algorithm, err := identityAgentOneOf(request.Algorithm, "algorithm", identityAgentConfirmationAlgorithms)
	if err != nil {
		return nil, err
	}
	rpID, err := identityAgentText(request.RPID, "rpId", nil, identityAgentMaxRPID, true)
	if err != nil {
		return nil, err
	}
	return map[string]any{"subject": subject, "credentialId": credentialID, "publicKey": jwk, "algorithm": algorithm, "rpId": rpID}, nil
}

// identityAgentVerificationQuery are the filters of agents.listVerifications.
func identityAgentVerificationQuery(filters IdentityAgentVerificationListFilters) (map[string]any, error) {
	query, err := identityAgentPageQuery(filters.Limit, filters.Cursor)
	if err != nil {
		return nil, err
	}
	if filters.Classification != "" {
		if query["classification"], err = identityAgentOneOf(filters.Classification, "classification", identityAgentClassifications); err != nil {
			return nil, err
		}
	}
	if filters.MandateID != "" {
		if query["mandateId"], err = identityAgentMandateID(filters.MandateID); err != nil {
			return nil, err
		}
	}
	if err = identityAgentPutText(query, "action", filters.Action, "action", identityAgentActionCode, 0); err != nil {
		return nil, err
	}
	if filters.Recommendation != "" {
		if query["recommendation"], err = identityAgentOneOf(filters.Recommendation, "recommendation", identityAgentRecommendationDecisions); err != nil {
			return nil, err
		}
	}
	if filters.SessionID != "" {
		if query["sessionId"], err = identityAgentUUIDText(filters.SessionID, "sessionId"); err != nil {
			return nil, err
		}
	}
	if !filters.CreatedFrom.IsZero() {
		query["createdFrom"] = identityAgentInstant(filters.CreatedFrom)
	}
	if !filters.CreatedTo.IsZero() {
		query["createdTo"] = identityAgentInstant(filters.CreatedTo)
	}
	return query, nil
}

// identityAgentInstant is the ISO 8601 UTC text of t, with milliseconds.
func identityAgentInstant(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// identityAgentMandateBody is the body of POST /api/v1/identity/agent-mandates.
func identityAgentMandateBody(request IdentityAgentMandateCreateRequest) (map[string]any, error) {
	return identityAgentMandateFields(request)
}

// identityAgentMandateFields are the mandate fields of a create or a
// delegation body. PerTransactionMax cannot exceed TotalMax (compared
// exactly). Without money limits (a no-money mandate) Actions must list only
// catalog codes (IdentityAgentActions(), no custom:) and ConfirmationAbove and
// Velocity[].MaxAmount are refused; which catalog actions carry no amount is
// the server's decision. The same rule applies to a delegation.
func identityAgentMandateFields(request IdentityAgentMandateCreateRequest) (map[string]any, error) {
	subject, err := identityAgentSubject(request.Subject)
	if err != nil {
		return nil, err
	}
	issuerID, err := identityAgentText(request.Agent.IssuerID, "agent.issuerId", identityAgentID, 0, true)
	if err != nil {
		return nil, err
	}
	if request.Agent.ActorID != "" {
		return nil, invalid("agent.actorId is not supported: a mandate is granted to the publisher's agent (agent.issuerId)")
	}
	agent := map[string]any{"issuerId": issuerID}

	limits, err := identityAgentMandateLimits(request.Limits, identityAgentOnlyCatalogActions(request.Actions))
	if err != nil {
		return nil, err
	}
	body := map[string]any{"subject": subject, "agent": agent}
	if limits != nil {
		body["limits"] = limits
	}
	if request.Scope != nil {
		scope, err := identityAgentScope(*request.Scope)
		if err != nil {
			return nil, err
		}
		body["scope"] = scope
	}
	if !request.ValidFrom.IsZero() {
		body["validFrom"] = identityAgentInstant(request.ValidFrom)
	}
	if request.ValidUntil.IsZero() {
		return nil, invalid("validUntil is required")
	}
	body["validUntil"] = identityAgentInstant(request.ValidUntil)
	if err = identityAgentMandateScopeFields(request, body); err != nil {
		return nil, err
	}
	if limits == nil || limits["perTransactionMax"] == nil {
		if err = identityAgentNoMoneyRules(request); err != nil {
			return nil, err
		}
	}
	return body, nil
}

// identityAgentMandateScopeFields adds actions, tools, audience, velocity,
// confirmationAbove and integrity when given.
func identityAgentMandateScopeFields(request IdentityAgentMandateCreateRequest, body map[string]any) error {
	if request.Actions != nil {
		actions, err := identityAgentActionRules(request.Actions)
		if err != nil {
			return err
		}
		body["actions"] = actions
	}
	if request.Tools != nil {
		if len(request.Tools) == 0 || len(request.Tools) > identityAgentMaxTools {
			return invalid(fmt.Sprintf("tools must be a list of 1 to %d entries", identityAgentMaxTools))
		}
		tools := make([]string, 0, len(request.Tools))
		for index, entry := range request.Tools {
			tool, err := identityAgentText(entry, fmt.Sprintf("tools[%d]", index), identityAgentToolName, 0, true)
			if err != nil {
				return err
			}
			tools = append(tools, tool)
		}
		body["tools"] = tools
	}
	if err := identityAgentPutText(body, "audience", request.Audience, "audience", nil, identityAgentMaxAudience); err != nil {
		return err
	}
	if request.Velocity != nil {
		velocity, err := identityAgentVelocity(request.Velocity)
		if err != nil {
			return err
		}
		body["velocity"] = velocity
	}
	if request.ConfirmationAbove != "" {
		if !validMinor(request.ConfirmationAbove, false, false) {
			return invalid("confirmationAbove must be a non-negative canonical string in minor units")
		}
		body["confirmationAbove"] = request.ConfirmationAbove
	}
	if request.Integrity != nil {
		body["integrity"] = map[string]any{"requireBodyBound": request.Integrity.RequireBodyBound}
	}
	if request.Delegation != nil {
		delegation, err := identityAgentDelegationBody(*request.Delegation)
		if err != nil {
			return err
		}
		body["delegation"] = delegation
	}
	return nil
}

// identityAgentMandateLimits is limits of a mandate: the three money fields
// together (or none of them when moneyOptional), MaxCount when given. Nil
// when nothing is given.
func identityAgentMandateLimits(given IdentityAgentMandateLimits, onlyCatalogActions bool) (map[string]any, error) {
	limits := map[string]any{}
	money := given.PerTransactionMax != "" || given.TotalMax != "" || given.Currency != ""
	if !money && !onlyCatalogActions {
		return nil, invalid(identityAgentNoMoneyLimits)
	}
	if money {
		perTransactionMax, err := identityAgentMinor(given.PerTransactionMax, "limits.perTransactionMax")
		if err != nil {
			return nil, err
		}
		totalMax, err := identityAgentMinor(given.TotalMax, "limits.totalMax")
		if err != nil {
			return nil, err
		}
		perTransaction, _ := new(big.Int).SetString(perTransactionMax, 10)
		total, _ := new(big.Int).SetString(totalMax, 10)
		if perTransaction.Cmp(total) > 0 {
			return nil, invalid("limits.perTransactionMax cannot exceed limits.totalMax")
		}
		currency, err := identityAgentText(given.Currency, "limits.currency", identityAgentCurrency, 0, true)
		if err != nil {
			return nil, err
		}
		limits["perTransactionMax"], limits["totalMax"], limits["currency"] = perTransactionMax, totalMax, currency
	}
	if given.MaxCount != 0 {
		if given.MaxCount < 1 || given.MaxCount > identityAgentMaxCount {
			return nil, invalid(fmt.Sprintf("limits.maxCount must be an integer from 1 to %d", identityAgentMaxCount))
		}
		limits["maxCount"] = given.MaxCount
	}
	if len(limits) == 0 {
		return nil, nil
	}
	return limits, nil
}

// identityAgentNoMoneyLimits is the message of a mandate without money
// limits whose actions are not all catalog actions (the Node SDK's text).
const identityAgentNoMoneyLimits = "limits.perTransactionMax, limits.totalMax and limits.currency are required unless actions lists only " +
	"catalog actions that carry no amount (a no-money mandate)"

// identityAgentOnlyCatalogActions is true for a non-empty actions list whose
// every code is in IdentityAgentActions() (no custom: or unknown code).
func identityAgentOnlyCatalogActions(actions []IdentityAgentMandateAction) bool {
	if len(actions) == 0 {
		return false
	}
	for _, action := range actions {
		if !slices.Contains(identityAgentActions, action.Code) {
			return false
		}
	}
	return true
}

// identityAgentNoMoneyRules: a mandate without money limits cannot carry
// confirmationAbove or velocity[].maxAmount (the server refuses them).
func identityAgentNoMoneyRules(request IdentityAgentMandateCreateRequest) error {
	if request.ConfirmationAbove != "" {
		return invalid("confirmationAbove needs the money limits (limits.perTransactionMax, totalMax, currency)")
	}
	for index, rule := range request.Velocity {
		if rule.MaxAmount != "" {
			return invalid(fmt.Sprintf("velocity[%d].maxAmount needs the money limits (limits.perTransactionMax, totalMax, currency)", index))
		}
	}
	return nil
}

func identityAgentActionRules(actions []IdentityAgentMandateAction) ([]map[string]any, error) {
	if len(actions) == 0 || len(actions) > identityAgentMaxActions {
		return nil, invalid(fmt.Sprintf("actions must be a list of 1 to %d entries", identityAgentMaxActions))
	}
	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(actions))
	for index, action := range actions {
		field := fmt.Sprintf("actions[%d]", index)
		code, err := identityAgentText(action.Code, field+".code", identityAgentActionCode, 0, true)
		if err != nil {
			return nil, err
		}
		if seen[code] {
			return nil, invalid(field + ".code is given twice")
		}
		seen[code] = true
		rule := map[string]any{"code": code}
		if action.Attributes != nil {
			if rule["attributes"], err = identityAgentActionAttributes(*action.Attributes, field+".attributes"); err != nil {
				return nil, err
			}
		}
		if action.Limits != nil {
			if rule["limits"], err = identityAgentActionLimits(*action.Limits, field+".limits"); err != nil {
				return nil, err
			}
		}
		if action.RequiresConfirmation != nil {
			rule["requiresConfirmation"] = *action.RequiresConfirmation
		}
		if action.RequireBodyBound != nil {
			rule["requireBodyBound"] = *action.RequireBodyBound
		}
		out = append(out, rule)
	}
	return out, nil
}

func identityAgentActionAttributes(attributes IdentityAgentActionAttributes, field string) (map[string]any, error) {
	out := map[string]any{}
	var err error
	if attributes.Nature != "" {
		if out["nature"], err = identityAgentOneOf(attributes.Nature, field+".nature", identityAgentActionNatures); err != nil {
			return nil, err
		}
	}
	if attributes.LimitForms != nil {
		if len(attributes.LimitForms) == 0 || len(attributes.LimitForms) > len(identityAgentActionLimitForms) {
			return nil, invalid(fmt.Sprintf("%s.limitForms must be a list of 1 to %d entries", field, len(identityAgentActionLimitForms)))
		}
		forms := make([]string, 0, len(attributes.LimitForms))
		for index, form := range attributes.LimitForms {
			value, err := identityAgentOneOf(form, fmt.Sprintf("%s.limitForms[%d]", field, index), identityAgentActionLimitForms)
			if err != nil {
				return nil, err
			}
			forms = append(forms, value)
		}
		out["limitForms"] = forms
	}
	if attributes.Risk != "" {
		if out["risk"], err = identityAgentOneOf(attributes.Risk, field+".risk", identityAgentActionRisks); err != nil {
			return nil, err
		}
	}
	if attributes.Reversible != nil {
		out["reversible"] = *attributes.Reversible
	}
	return out, nil
}

func identityAgentActionLimits(limits IdentityAgentMandateActionLimits, field string) (map[string]any, error) {
	out := map[string]any{}
	var err error
	if limits.PerTransactionMax != "" {
		if out["perTransactionMax"], err = identityAgentMinor(limits.PerTransactionMax, field+".perTransactionMax"); err != nil {
			return nil, err
		}
	}
	if limits.TotalMax != "" {
		if out["totalMax"], err = identityAgentMinor(limits.TotalMax, field+".totalMax"); err != nil {
			return nil, err
		}
	}
	if limits.PerTransactionMax != "" && limits.TotalMax != "" {
		perTransaction, _ := new(big.Int).SetString(limits.PerTransactionMax, 10)
		total, _ := new(big.Int).SetString(limits.TotalMax, 10)
		if perTransaction.Cmp(total) > 0 {
			return nil, invalid(field + ".perTransactionMax cannot exceed " + field + ".totalMax")
		}
	}
	if limits.MaxCount != 0 {
		if out["maxCount"], err = identityAgentInteger(limits.MaxCount, field+".maxCount", 1, identityAgentMaxCount); err != nil {
			return nil, err
		}
	}
	if limits.DataScope != nil {
		scope := map[string]any{}
		accounts, err := identityAgentRefs(limits.DataScope.AccountRefs, field+".dataScope.accountRefs", identityAgentMaxListRefs)
		if err != nil {
			return nil, err
		}
		if accounts != nil {
			scope["accountRefs"] = accounts
		}
		if limits.DataScope.LookbackDays != 0 {
			if scope["lookbackDays"], err = identityAgentInteger(limits.DataScope.LookbackDays, field+".dataScope.lookbackDays", 1, identityAgentMaxLookbackDays); err != nil {
				return nil, err
			}
		}
		if len(scope) == 0 {
			return nil, invalid(field + ".dataScope needs accountRefs or lookbackDays")
		}
		out["dataScope"] = scope
	}
	if limits.AllowList != nil {
		list := map[string]any{}
		for _, refs := range []struct {
			name   string
			values []string
		}{
			{"recipientRefs", limits.AllowList.RecipientRefs}, {"instrumentRefs", limits.AllowList.InstrumentRefs},
			{"institutionRefs", limits.AllowList.InstitutionRefs},
		} {
			values, err := identityAgentRefs(refs.values, field+".allowList."+refs.name, identityAgentMaxListRefs)
			if err != nil {
				return nil, err
			}
			if values != nil {
				list[refs.name] = values
			}
		}
		if len(list) == 0 {
			return nil, invalid(field + ".allowList needs recipientRefs, instrumentRefs or institutionRefs")
		}
		out["allowList"] = list
	}
	return out, nil
}

func identityAgentVelocity(rules []IdentityAgentMandateVelocity) ([]map[string]any, error) {
	if len(rules) == 0 || len(rules) > identityAgentMaxVelocityRules {
		return nil, invalid(fmt.Sprintf("velocity must be a list of 1 to %d entries", identityAgentMaxVelocityRules))
	}
	windows := map[int]bool{}
	out := make([]map[string]any, 0, len(rules))
	for index, rule := range rules {
		field := fmt.Sprintf("velocity[%d]", index)
		window, err := identityAgentInteger(rule.WindowSeconds, field+".windowSeconds", identityAgentMinVelocityWindow, identityAgentMaxVelocityWindow)
		if err != nil {
			return nil, err
		}
		if windows[window] {
			return nil, invalid(field + ".windowSeconds is given twice")
		}
		windows[window] = true
		entry := map[string]any{"windowSeconds": window}
		if rule.MaxAmount != "" {
			if entry["maxAmount"], err = identityAgentMinor(rule.MaxAmount, field+".maxAmount"); err != nil {
				return nil, err
			}
		}
		if rule.MaxCount != 0 {
			if entry["maxCount"], err = identityAgentInteger(rule.MaxCount, field+".maxCount", 1, identityAgentMaxCount); err != nil {
				return nil, err
			}
		}
		if rule.MaxAmount == "" && rule.MaxCount == 0 {
			return nil, invalid(field + " needs maxAmount or maxCount")
		}
		out = append(out, entry)
	}
	return out, nil
}

func identityAgentScope(scope IdentityAgentMandateScope) (map[string]any, error) {
	out := map[string]any{}
	if scope.ProductContexts != nil {
		if len(scope.ProductContexts) > len(identityAgentProductContexts) {
			return nil, invalid(fmt.Sprintf("scope.productContexts must be a list of at most %d entries", len(identityAgentProductContexts)))
		}
		contexts := make([]string, 0, len(scope.ProductContexts))
		for index, entry := range scope.ProductContexts {
			value, err := identityAgentOneOf(entry, fmt.Sprintf("scope.productContexts[%d]", index), identityAgentProductContexts)
			if err != nil {
				return nil, err
			}
			contexts = append(contexts, value)
		}
		out["productContexts"] = contexts
	}
	if scope.RecipientRefs != nil {
		if len(scope.RecipientRefs) > identityAgentMaxRecipients {
			return nil, invalid(fmt.Sprintf("scope.recipientRefs must be a list of at most %d entries", identityAgentMaxRecipients))
		}
		recipients := make([]string, 0, len(scope.RecipientRefs))
		for index, entry := range scope.RecipientRefs {
			value, err := identityAgentText(entry, fmt.Sprintf("scope.recipientRefs[%d]", index), identityAgentReference, identityAgentMaxReference, true)
			if err != nil {
				return nil, err
			}
			recipients = append(recipients, value)
		}
		out["recipientRefs"] = recipients
	}
	return out, nil
}

// identityAgentPageQuery is the limit (1-100; 0 sends none) and cursor of a
// keyset-paginated list.
func identityAgentPageQuery(limit int, cursor string) (map[string]any, error) {
	query := map[string]any{}
	if limit != 0 {
		if limit < 1 || limit > identityAgentMaxPage {
			return nil, invalid(fmt.Sprintf("limit must be an integer from 1 to %d", identityAgentMaxPage))
		}
		query["limit"] = limit
	}
	if err := identityAgentPutText(query, "cursor", cursor, "cursor", nil, identityAgentMaxCursor); err != nil {
		return nil, err
	}
	return query, nil
}

// identityAgentListQuery are the filters of agentMandates.list.
func identityAgentListQuery(filters IdentityAgentMandateListFilters) (map[string]any, error) {
	query, err := identityAgentPageQuery(filters.Limit, filters.Cursor)
	if err != nil {
		return nil, err
	}
	if filters.Status != "" {
		if query["status"], err = identityAgentOneOf(filters.Status, "status", identityAgentMandateStatuses); err != nil {
			return nil, err
		}
	}
	if filters.ParentMandateID != "" {
		if query["parentMandateId"], err = identityAgentUUIDText(filters.ParentMandateID, "parentMandateId"); err != nil {
			return nil, err
		}
	}
	return query, nil
}

// identityAgentFailure: a mandate, reservation, confirmation key or
// verification that is not found is answered with HTTP 404 (code
// identity.agent_mandate.not_found, …), which the transport already
// returns as *APIError. An envelope with success:false under HTTP 200 is
// still tolerated: it is returned as *APIError with the status from
// meta.statusCode (0 when absent) and the code kept, instead of an empty
// value.
func identityAgentFailure(r *Response) error {
	root := objectFields(r.Envelope)
	if string(root["success"]) != "false" {
		return nil
	}
	status := 0
	var statusCode int
	if json.Unmarshal(objectFields(root["meta"])["statusCode"], &statusCode) == nil {
		status = statusCode
	}
	code := stringField(root, "code")
	if !safeCode.MatchString(code) {
		code = "HTTP_ERROR"
	}
	return &APIError{StatusCode: status, Code: code, RequestID: r.RequestID}
}

// identityAgentPage is one keyset page of an agent list, with the same
// failure handling as identityAgentData.
func identityAgentPage(r *Response, err error) (*CursorPage, error) {
	if err != nil {
		return nil, err
	}
	if err = identityAgentFailure(r); err != nil {
		return nil, err
	}
	return tablePage(r), nil
}

func identityAgentData(r *Response, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	if err = identityAgentFailure(r); err != nil {
		return nil, err
	}
	return r.Data, nil
}
