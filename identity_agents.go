package lunixi

import (
	"context"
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
type IdentityAgentsClient struct{ client *Client }

// IdentityAgentMandatesClient — agent mandates
// (/api/v1/identity/agent-mandates), reached as Client.Identity.AgentMandates.
//
// A mandate records what a user allowed an agent to do: for which customer
// (subject.id, stored only as a keyed hash), which agent, the amount limits
// (minor-unit strings) and the validity window. It is evidence; it does not
// start or stop a payment. Debiting happens through Agents.Verify with
// Consume. A mandate that does not exist or belongs to another merchant
// returns *APIError with StatusCode 404 and Code
// IdentityAgentErrorCodeMandateNotFound. The signed document (documentJws,
// signingKid) is returned only for an asymmetric signature
// (documentVerifiable true).
type IdentityAgentMandatesClient struct{ client *Client }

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
	// MandateID is the UUID of a mandate to check; needs Amount and Currency.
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
// IdentityAgentErrorCode* constants.
func (a *IdentityAgentsClient) Verify(ctx context.Context, request IdentityAgentVerifyRequest) (json.RawMessage, error) {
	body, err := identityAgentVerifyBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, a.client, identityRoutes, "verifyAgent", tableCall{body: body}))
}

// Create creates a mandate and returns it (id, status, limits, usage,
// validUntil, …).
func (m *IdentityAgentMandatesClient) Create(ctx context.Context, request IdentityAgentMandateCreateRequest) (json.RawMessage, error) {
	body, err := identityAgentMandateBody(request)
	if err != nil {
		return nil, err
	}
	return identityAgentData(sendTableRoute(ctx, m.client, identityRoutes, "createAgentMandate", tableCall{body: body}))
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
	r, err := sendTableRoute(ctx, m.client, identityRoutes, "listAgentMandates", tableCall{query: query})
	if err != nil {
		return nil, err
	}
	if err = identityAgentFailure(r); err != nil {
		return nil, err
	}
	return tablePage(r), nil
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
	id := strings.TrimSpace(value)
	if !identityAgentUUID.MatchString(id) {
		return "", invalid("mandateId must be a UUID")
	}
	return id, nil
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
	recipient, err := identityAgentText(verifyContext.RecipientRef, "context.recipientRef", identityAgentReference, identityAgentMaxReference, false)
	if err != nil {
		return nil, err
	}
	if recipient != "" {
		out["recipientRef"] = recipient
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// identityAgentVerifyBody is the body of POST /api/v1/identity/agents/verify:
// Surface and IdempotencyKey are required; MandateID needs Amount; Amount and
// Currency go together.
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
	if request.MandateID != "" {
		if body["mandateId"], err = identityAgentMandateID(request.MandateID); err != nil {
			return nil, err
		}
		if request.Amount == "" {
			return nil, invalid("amount is required with mandateId")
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
	return body, nil
}

// identityAgentInstant is the ISO 8601 UTC text of t, with milliseconds.
func identityAgentInstant(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// identityAgentMandateBody is the body of POST /api/v1/identity/agent-mandates.
// PerTransactionMax cannot exceed TotalMax (compared exactly).
func identityAgentMandateBody(request IdentityAgentMandateCreateRequest) (map[string]any, error) {
	if request.Subject.Type != "" && request.Subject.Type != "account" {
		return nil, invalid("subject.type must be account")
	}
	subjectID, err := identityAgentText(request.Subject.ID, "subject.id", identityAgentReference, identityAgentMaxReference, true)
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
		"subject": map[string]any{"type": "account", "id": subjectID},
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
	return body, nil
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

// identityAgentListQuery are the filters of agentMandates.list.
func identityAgentListQuery(filters IdentityAgentMandateListFilters) (map[string]any, error) {
	query := map[string]any{}
	if filters.Limit != 0 {
		if filters.Limit < 1 || filters.Limit > identityAgentMaxPage {
			return nil, invalid(fmt.Sprintf("limit must be an integer from 1 to %d", identityAgentMaxPage))
		}
		query["limit"] = filters.Limit
	}
	cursor, err := identityAgentText(filters.Cursor, "cursor", nil, identityAgentMaxCursor, false)
	if err != nil {
		return nil, err
	}
	if cursor != "" {
		query["cursor"] = cursor
	}
	if filters.Status != "" {
		if query["status"], err = identityAgentOneOf(filters.Status, "status", identityAgentMandateStatuses); err != nil {
			return nil, err
		}
	}
	return query, nil
}

// identityAgentFailure: the agent routes can answer HTTP 200 with
// success:false (a mandate that is not found: code
// identity.agent_mandate.not_found, meta.statusCode 404). That is returned as
// *APIError with the status from meta.statusCode (0 when absent) and the code
// kept, instead of an empty value.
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

func identityAgentData(r *Response, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	if err = identityAgentFailure(r); err != nil {
		return nil, err
	}
	return r.Data, nil
}
