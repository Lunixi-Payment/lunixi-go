package lunixi

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"regexp"
)

// The derived challenge of a reservation confirmation, checked on your side
// (the Node SDK's confirmation-challenge.js):
//
//	contextDigest = lowercase hex of SHA-256 over the UTF-8 canonical JSON of
//	                context (the canonical JSON of ArgumentsDigest; the
//	                context holds only strings, null and the integer v)
//	challenge     = base64url (no padding) of SHA-256(serverNonce bytes (32)
//	                ‖ contextDigest bytes (32))

const (
	// IdentityAgentConfirmationContextType is the typ of a confirmation
	// context.
	IdentityAgentConfirmationContextType = "agent_confirmation_context"
	// IdentityAgentConfirmationContextVersion is the v of a confirmation
	// context this SDK verifies.
	IdentityAgentConfirmationContextVersion = 1

	identityConfirmationNonceSize = 32
)

var (
	identityConfirmationNonce     = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	identityConfirmationDigest    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	identityConfirmationChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// ConfirmationContextDigest returns the contextDigest of a confirmation
// context: the lowercase hex SHA-256 of its canonical JSON. context is the
// answer's context as json.RawMessage, a map with string keys, or an
// IdentityAgentConfirmationContext (or a pointer to one). Anything that is
// not an object, or that canonical JSON cannot encode, returns
// ErrConfiguration.
func ConfirmationContextDigest(context any) (string, error) {
	const message = "ConfirmationContextDigest takes the context object of the challenge answer"
	switch typed := context.(type) {
	case IdentityAgentConfirmationContext, *IdentityAgentConfirmationContext:
		raw, err := json.Marshal(typed)
		if err != nil || bytes.Equal(raw, []byte("null")) {
			return "", invalid(message)
		}
		context = json.RawMessage(raw)
	}
	var canonical bytes.Buffer
	if err := identityDigestWrite(&canonical, reflect.ValueOf(context)); err != nil || !bytes.HasPrefix(canonical.Bytes(), []byte("{")) {
		return "", invalid(message)
	}
	sum := sha256.Sum256(canonical.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

// DeriveConfirmationChallenge returns the challenge derived from a server
// nonce (base64url of 32 bytes) and a context digest (64 lowercase hex). A
// malformed input returns ErrConfiguration (the message never carries the
// value).
func DeriveConfirmationChallenge(serverNonce, contextDigest string) (string, error) {
	nonce, ok := identityConfirmationNonceBytes(serverNonce)
	if !ok {
		return "", invalid("serverNonce must be the base64url of 32 bytes")
	}
	if !identityConfirmationDigest.MatchString(contextDigest) {
		return "", invalid("contextDigest must be 64 lowercase hex characters")
	}
	return identityConfirmationChallengeOf(nonce, contextDigest), nil
}

// VerifyConfirmationChallenge reports whether a reservation challenge (the
// answer of Agents.CreateReservationConfirmationChallenge, as returned) is
// consistent: challenge is derived from serverNonce and the digest of
// context, and contextDigest, when present, is that digest; both compared
// in constant time. Anything malformed, a context whose typ is not
// agent_confirmation_context, whose v is not 1 or with a member other than v
// that is not a string or null, or an answer without serverNonce / context
// (a challenge that is not derived, such as a mandate challenge) answers
// false. It does not say the context is the one you expected: compare
// context with your own call (reservation id, amount, currency, action,
// arguments digest) before showing statement to the user. Pure: no request
// is sent.
func VerifyConfirmationChallenge(answer json.RawMessage) bool {
	var fields struct {
		Challenge     json.RawMessage `json:"challenge"`
		ServerNonce   json.RawMessage `json:"serverNonce"`
		ContextDigest json.RawMessage `json:"contextDigest"`
		Context       json.RawMessage `json:"context"`
	}
	if !bytes.HasPrefix(bytes.TrimSpace(answer), []byte("{")) || json.Unmarshal(answer, &fields) != nil {
		return false
	}
	var serverNonce, challenge string
	if json.Unmarshal(fields.ServerNonce, &serverNonce) != nil || json.Unmarshal(fields.Challenge, &challenge) != nil {
		return false
	}
	nonce, ok := identityConfirmationNonceBytes(serverNonce)
	if !ok || !identityConfirmationVerifiableContext(fields.Context) || !identityConfirmationChallenge.MatchString(challenge) {
		return false
	}
	var contextDigest string
	if fields.ContextDigest != nil {
		if json.Unmarshal(fields.ContextDigest, &contextDigest) != nil || !identityConfirmationDigest.MatchString(contextDigest) {
			return false
		}
	}
	digest, err := ConfirmationContextDigest(fields.Context)
	if err != nil {
		return false
	}
	digestMatches := fields.ContextDigest == nil || subtle.ConstantTimeCompare([]byte(digest), []byte(contextDigest)) == 1
	challengeMatches := subtle.ConstantTimeCompare([]byte(identityConfirmationChallengeOf(nonce, digest)), []byte(challenge)) == 1
	return digestMatches && challengeMatches
}

// identityConfirmationNonceBytes decodes a canonical base64url nonce of 32
// bytes.
func identityConfirmationNonceBytes(serverNonce string) ([]byte, bool) {
	if !identityConfirmationNonce.MatchString(serverNonce) {
		return nil, false
	}
	nonce, err := base64.RawURLEncoding.Strict().DecodeString(serverNonce)
	if err != nil || len(nonce) != identityConfirmationNonceSize || base64.RawURLEncoding.EncodeToString(nonce) != serverNonce {
		return nil, false
	}
	return nonce, true
}

// identityConfirmationVerifiableContext: an object whose typ and v are known
// and whose other members are strings or null.
func identityConfirmationVerifiableContext(raw json.RawMessage) bool {
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return false
	}
	var members map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&members) != nil {
		return false
	}
	var typ string
	if json.Unmarshal(members["typ"], &typ) != nil || typ != IdentityAgentConfirmationContextType {
		return false
	}
	var version json.Number
	if bytes.HasPrefix(bytes.TrimSpace(members["v"]), []byte(`"`)) || json.Unmarshal(members["v"], &version) != nil {
		return false
	}
	if number, err := version.Float64(); err != nil || number != IdentityAgentConfirmationContextVersion {
		return false
	}
	for key, value := range members {
		if key == "v" {
			continue
		}
		trimmed := bytes.TrimSpace(value)
		if !bytes.Equal(trimmed, []byte("null")) && !bytes.HasPrefix(trimmed, []byte(`"`)) {
			return false
		}
	}
	return true
}

func identityConfirmationChallengeOf(nonce []byte, contextDigest string) string {
	digest, _ := hex.DecodeString(contextDigest)
	sum := sha256.Sum256(append(append([]byte{}, nonce...), digest...))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
