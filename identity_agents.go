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
}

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

// IdentityAgentMandateAgent is the agent a mandate is for.
type IdentityAgentMandateAgent struct {
	// IssuerID is required: the agent issuer id (1-128 of
	// A-Z a-z 0-9 . _ : / @ -).
	IssuerID string
	// ActorID is the agent actor id (same format); empty for any actor of
	// the issuer.
	ActorID string
}

// IdentityAgentMandateLimits are the amount limits of a mandate: positive
// canonical minor-unit strings, PerTransactionMax ≤ TotalMax.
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
	// CreatedFrom and CreatedTo bound the creation time, both inclusive;
	// zero sends nothing.
	CreatedFrom time.Time
	CreatedTo   time.Time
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
	// ReleaseReason is "requested", "expired" or "subject_erased" for a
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
}

// IdentityAgentConfirmationChallenge is the answer of
// AgentMandates.CreateConfirmationChallenge and
// Agents.CreateReservationConfirmationChallenge. Pass Challenge (base64url)
// to the browser's passkey prompt as is; it is single use and expires after 5
// minutes.
type IdentityAgentConfirmationChallenge struct {
	ChallengeID string `json:"challengeId"`
	Challenge   string `json:"challenge"`
	// Purpose is "mandate_create" or "reservation_commit".
	Purpose   string `json:"purpose"`
	ExpiresAt string `json:"expiresAt"`
}

// IdentityAgentMandateConfirmationView holds the confirmation and erasure
// fields of a mandate answer.
type IdentityAgentMandateConfirmationView struct {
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
	// ReleaseReason is requested, expired or subject_erased; null otherwise.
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
}

// IdentityAgentMandateActionView is one action type as a mandate stores it:
// references come back only as keyed hashes.
type IdentityAgentMandateActionView struct {
	Code                 string                                `json:"code"`
	Attributes           *IdentityAgentActionAttributes        `json:"attributes,omitempty"`
	Limits               *IdentityAgentMandateActionLimitsView `json:"limits,omitempty"`
	RequiresConfirmation *bool                                 `json:"requiresConfirmation,omitempty"`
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
}

// IdentityAgentMandateListFilters are the filters of AgentMandates.List.
type IdentityAgentMandateListFilters struct {
	// Limit is the page size, 1-100; 0 sends none.
	Limit int
	// Cursor is the previous page's NextCursor, sent back unchanged.
	Cursor string
	// Status is one of IdentityAgentMandateStatuses().
	Status string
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
// a new challenge and commit again with Confirmation. A
// reservation that does not exist returns *APIError with StatusCode 404 and
// Code IdentityAgentErrorCodeReservationNotFound.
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
// answer decodes into IdentityAgentConfirmationChallenge. A hold that is no
// longer open returns *APIError with StatusCode 409 and Code
// IdentityAgentErrorCodeReservationNotOpen; one that does not exist,
// StatusCode 404 and IdentityAgentErrorCodeReservationNotFound.
func (a *IdentityAgentsClient) CreateReservationConfirmationChallenge(ctx context.Context, reservationID string) (json.RawMessage, error) {
	id, err := identityAgentUUIDText(reservationID, "reservationId")
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "createAgentReservationConfirmationChallenge",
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
// reason is optional (at most 256 characters; empty sends {}).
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
	proof := map[string]any{}
	if request.AgentProof != nil && request.AgentProof.HTTPSignature != nil {
		signature, err := identityAgentSignature(*request.AgentProof.HTTPSignature)
		if err != nil {
			return nil, err
		}
		proof["httpSignature"] = signature
	}
	body := map[string]any{"agentProof": proof}
	var err error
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
	return body, nil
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
// PerTransactionMax cannot exceed TotalMax (compared exactly).
func identityAgentMandateBody(request IdentityAgentMandateCreateRequest) (map[string]any, error) {
	subject, err := identityAgentSubject(request.Subject)
	if err != nil {
		return nil, err
	}
	issuerID, err := identityAgentText(request.Agent.IssuerID, "agent.issuerId", identityAgentID, 0, true)
	if err != nil {
		return nil, err
	}
	agent := map[string]any{"issuerId": issuerID}
	actorID, err := identityAgentText(request.Agent.ActorID, "agent.actorId", identityAgentID, 0, false)
	if err != nil {
		return nil, err
	}
	if actorID != "" {
		agent["actorId"] = actorID
	}

	perTransactionMax, err := identityAgentMinor(request.Limits.PerTransactionMax, "limits.perTransactionMax")
	if err != nil {
		return nil, err
	}
	totalMax, err := identityAgentMinor(request.Limits.TotalMax, "limits.totalMax")
	if err != nil {
		return nil, err
	}
	perTransaction, _ := new(big.Int).SetString(perTransactionMax, 10)
	total, _ := new(big.Int).SetString(totalMax, 10)
	if perTransaction.Cmp(total) > 0 {
		return nil, invalid("limits.perTransactionMax cannot exceed limits.totalMax")
	}
	currency, err := identityAgentText(request.Limits.Currency, "limits.currency", identityAgentCurrency, 0, true)
	if err != nil {
		return nil, err
	}
	limits := map[string]any{"perTransactionMax": perTransactionMax, "totalMax": totalMax, "currency": currency}
	if request.Limits.MaxCount != 0 {
		if request.Limits.MaxCount < 1 || request.Limits.MaxCount > identityAgentMaxCount {
			return nil, invalid(fmt.Sprintf("limits.maxCount must be an integer from 1 to %d", identityAgentMaxCount))
		}
		limits["maxCount"] = request.Limits.MaxCount
	}

	body := map[string]any{
		"subject": subject,
		"agent":   agent,
		"limits":  limits,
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
	return body, nil
}

// identityAgentMandateScopeFields adds actions, tools, audience, velocity and
// confirmationAbove when given.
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
