package lunixi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"
)

// WalletCustomerTokenRecord is the stored session of one customer: the
// tokens of a CustomerSessions.Complete (or refresh) answer. ExpiresAt and
// RefreshExpiresAt are epoch seconds (ExpiresAt = the time of saving +
// expiresIn). The tokens are secrets: encrypt the record at rest. Each
// portal call and each refresh also carries the signature of the key that
// opened the session, so a leaked token alone does not open the wallet;
// keep them encrypted all the same. String and GoString redact the tokens.
type WalletCustomerTokenRecord struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	SessionID        string `json:"sessionId,omitempty"`
	ExpiresAt        int64  `json:"expiresAt"`
	RefreshExpiresAt int64  `json:"refreshExpiresAt"`
}

func (r WalletCustomerTokenRecord) String() string {
	return "WalletCustomerTokenRecord{AccessToken:[REDACTED] RefreshToken:[REDACTED] SessionID:" + r.SessionID + "}"
}

// GoString redacts the tokens in %#v.
func (r WalletCustomerTokenRecord) GoString() string { return r.String() }

// WalletCustomerTokenStore keeps one WalletCustomerTokenRecord per customer
// key (for example programID + ":" + externalCustomerID). Get returns
// (nil, nil) when nothing is stored. Encrypting the records is your job.
//
// Refresh is single-flight per customer key inside the process (every
// WalletPortalClient of one Client shares it). When several processes or
// servers share the store, implement WalletCustomerTokenLocker as well: a
// refresh token sent twice revokes the whole session (401
// AUTH_REFRESH_REUSED).
type WalletCustomerTokenStore interface {
	Get(ctx context.Context, customerKey string) (*WalletCustomerTokenRecord, error)
	Set(ctx context.Context, customerKey string, record WalletCustomerTokenRecord) error
	Delete(ctx context.Context, customerKey string) error
}

// WalletCustomerTokenLocker is the optional lock of a shared token store:
// WithLock runs work while holding a lock on customerKey that every process
// sharing the store respects (a database row lock, a Redis lock).
type WalletCustomerTokenLocker interface {
	WithLock(ctx context.Context, customerKey string, work func(context.Context) error) error
}

// InMemoryWalletCustomerTokenStore keeps the records in this process: for
// tests and single-process servers only. It hands out copies and is safe
// for concurrent use.
type InMemoryWalletCustomerTokenStore struct {
	mu      sync.Mutex
	records map[string]WalletCustomerTokenRecord
}

// NewInMemoryWalletCustomerTokenStore returns an empty in-memory store.
func NewInMemoryWalletCustomerTokenStore() *InMemoryWalletCustomerTokenStore {
	return &InMemoryWalletCustomerTokenStore{records: map[string]WalletCustomerTokenRecord{}}
}

// Get returns a copy of the record, nil when none is stored.
func (s *InMemoryWalletCustomerTokenStore) Get(_ context.Context, customerKey string) (*WalletCustomerTokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[customerKey]
	if !ok {
		return nil, nil
	}
	return &record, nil
}

// Set stores a copy of the record.
func (s *InMemoryWalletCustomerTokenStore) Set(_ context.Context, customerKey string, record WalletCustomerTokenRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.records == nil {
		s.records = map[string]WalletCustomerTokenRecord{}
	}
	s.records[customerKey] = record
	return nil
}

// Delete removes the record.
func (s *InMemoryWalletCustomerTokenStore) Delete(_ context.Context, customerKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, customerKey)
	return nil
}

// walletRefreshInProgressWaits: how long to wait for another process's
// refresh (the gateway's refresh lock lasts 5 s).
var walletRefreshInProgressWaits = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, 1000 * time.Millisecond, 1500 * time.Millisecond}

// customerSessionRefresher sends one refresh (WalletCustomerSessions).
type customerSessionRefresher interface {
	Refresh(ctx context.Context, refreshToken string, options ...WalletCustomerSessionOptions) (json.RawMessage, error)
}

// walletCustomerTokens hands out a usable access token per customer and
// refreshes it, one refresh at a time per customer key (every portal client
// of one Client shares this).
type walletCustomerTokens struct {
	sessions customerSessionRefresher
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
	mu       sync.Mutex
	inflight map[string]*tokenFlight
}

type tokenFlight struct {
	done   chan struct{}
	record *WalletCustomerTokenRecord
	err    error
}

func newWalletCustomerTokens(sessions customerSessionRefresher, now func() time.Time) *walletCustomerTokens {
	return &walletCustomerTokens{sessions: sessions, now: now, sleep: sleepContext, inflight: map[string]*tokenFlight{}}
}

func sleepContext(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (t *walletCustomerTokens) clock() int64 { return t.now().Unix() }

// read returns the stored record; a missing session is a
// WalletCustomerSessionError (ErrWalletCustomerSessionExpired, StatusCode 0).
func (t *walletCustomerTokens) read(ctx context.Context, customerKey string, store WalletCustomerTokenStore) (*WalletCustomerTokenRecord, error) {
	record, err := store.Get(ctx, customerKey)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, missingCustomerSession(customerKey)
	}
	if record.AccessToken == "" || record.RefreshToken == "" || record.ExpiresAt <= 0 || record.RefreshExpiresAt <= 0 {
		return nil, invalid("the token store returned a record without accessToken, refreshToken, expiresAt and refreshExpiresAt")
	}
	return record, nil
}

func (t *walletCustomerTokens) save(ctx context.Context, customerKey string, store WalletCustomerTokenStore, issued json.RawMessage) (*WalletCustomerTokenRecord, error) {
	record, err := customerSessionRecord(issued, nil, t.clock())
	if err != nil {
		return nil, err
	}
	if err = store.Set(ctx, customerKey, *record); err != nil {
		return nil, err
	}
	return record, nil
}

// accessToken returns an access token valid for at least skew seconds more,
// refreshed first otherwise.
func (t *walletCustomerTokens) accessToken(ctx context.Context, customerKey string, store WalletCustomerTokenStore, skew int64) (string, error) {
	record, err := t.read(ctx, customerKey, store)
	if err != nil {
		return "", err
	}
	if record.ExpiresAt-skew > t.clock() {
		return record.AccessToken, nil
	}
	refreshed, err := t.refresh(ctx, customerKey, store, record.AccessToken)
	if err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}

// refresh refreshes the customer's session once, however many calls ask at
// the same time. staleAccessToken is the token the caller found unusable:
// when the store already holds another, unexpired one (refreshed meanwhile,
// here or by another process), that one is used and no refresh is sent.
func (t *walletCustomerTokens) refresh(ctx context.Context, customerKey string, store WalletCustomerTokenStore, staleAccessToken string) (*WalletCustomerTokenRecord, error) {
	t.mu.Lock()
	if flight, ok := t.inflight[customerKey]; ok {
		t.mu.Unlock()
		select {
		case <-flight.done:
			return copyRecord(flight.record), flight.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &tokenFlight{done: make(chan struct{})}
	t.inflight[customerKey] = flight
	t.mu.Unlock()

	flight.record, flight.err = t.locked(ctx, customerKey, store, func(ctx context.Context) (*WalletCustomerTokenRecord, error) {
		return t.rotate(ctx, customerKey, store, staleAccessToken)
	})
	t.mu.Lock()
	delete(t.inflight, customerKey)
	t.mu.Unlock()
	close(flight.done)
	return copyRecord(flight.record), flight.err
}

func (t *walletCustomerTokens) locked(ctx context.Context, customerKey string, store WalletCustomerTokenStore, work func(context.Context) (*WalletCustomerTokenRecord, error)) (*WalletCustomerTokenRecord, error) {
	locker, ok := store.(WalletCustomerTokenLocker)
	if !ok {
		return work(ctx)
	}
	var record *WalletCustomerTokenRecord
	err := locker.WithLock(ctx, customerKey, func(ctx context.Context) error {
		var e error
		record, e = work(ctx)
		return e
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

func (t *walletCustomerTokens) rotate(ctx context.Context, customerKey string, store WalletCustomerTokenStore, staleAccessToken string) (*WalletCustomerTokenRecord, error) {
	current, err := t.read(ctx, customerKey, store)
	if err != nil {
		return nil, err
	}
	now := t.clock()
	if current.AccessToken != staleAccessToken && current.ExpiresAt > now {
		return current, nil
	}
	if current.RefreshExpiresAt <= now {
		if err = store.Delete(ctx, customerKey); err != nil {
			return nil, err
		}
		return nil, missingCustomerSession(customerKey)
	}
	issued, err := t.sessions.Refresh(ctx, current.RefreshToken)
	if err != nil {
		if errorCode(err) == WalletCustomerSessionCodeRefreshInProgress {
			return t.awaitOtherRefresh(ctx, customerKey, store, current.RefreshToken, err)
		}
		typed := toCustomerSessionError(err, customerKey, false)
		var session *WalletCustomerSessionError
		if errors.As(typed, &session) && session.SessionEnded {
			if deleteErr := store.Delete(ctx, customerKey); deleteErr != nil {
				return nil, errors.Join(typed, deleteErr)
			}
		}
		return nil, typed
	}
	record, err := customerSessionRecord(issued, current, t.clock())
	if err != nil {
		return nil, err
	}
	if err = store.Set(ctx, customerKey, *record); err != nil {
		return nil, err
	}
	return record, nil
}

// awaitOtherRefresh: another process holds the gateway's refresh lock for
// this session. The same refresh token is never sent again (it may already
// be rotated, which would revoke the session): the store is read again
// until the other process has stored the new tokens.
func (t *walletCustomerTokens) awaitOtherRefresh(ctx context.Context, customerKey string, store WalletCustomerTokenStore, oldRefreshToken string, cause error) (*WalletCustomerTokenRecord, error) {
	for _, wait := range walletRefreshInProgressWaits {
		if err := t.sleep(ctx, wait); err != nil {
			return nil, err
		}
		record, err := store.Get(ctx, customerKey)
		if err != nil {
			return nil, err
		}
		if record != nil && record.RefreshToken != oldRefreshToken && record.ExpiresAt > t.clock() {
			return record, nil
		}
	}
	typed := &WalletCustomerSessionError{Code: WalletCustomerSessionCodeRefreshInProgress, StatusCode: 409, CustomerKey: customerKey, cause: cause}
	var api *APIError
	if errors.As(cause, &api) {
		typed.StatusCode, typed.RequestID = api.StatusCode, api.RequestID
	}
	return nil, typed
}

// customerSessionRecord is the stored record of a complete or refresh
// answer ({accessToken "at_cust_…", refreshToken "at_custr_…", sessionId,
// expiresIn, refreshExpiresAt}).
func customerSessionRecord(issued json.RawMessage, previous *WalletCustomerTokenRecord, now int64) (*WalletCustomerTokenRecord, error) {
	var data struct {
		AccessToken      string      `json:"accessToken"`
		RefreshToken     string      `json:"refreshToken"`
		SessionID        *string     `json:"sessionId"`
		ExpiresIn        json.Number `json:"expiresIn"`
		RefreshExpiresAt json.Number `json:"refreshExpiresAt"`
	}
	malformed := &APIError{Code: "INVALID_CUSTOMER_SESSION_RESPONSE"}
	decoder := json.NewDecoder(strings.NewReader(string(issued)))
	decoder.UseNumber()
	if decoder.Decode(&data) != nil {
		return nil, malformed
	}
	expiresIn, e1 := data.ExpiresIn.Float64()
	refreshExpiresAt, e2 := data.RefreshExpiresAt.Float64()
	if !strings.HasPrefix(data.AccessToken, "at_cust_") || !strings.HasPrefix(data.RefreshToken, "at_custr_") ||
		!safeHeader(data.AccessToken, 8192) || !safeHeader(data.RefreshToken, 8192) ||
		e1 != nil || e2 != nil || math.IsInf(expiresIn, 0) || math.IsNaN(expiresIn) || expiresIn <= 0 ||
		math.IsInf(refreshExpiresAt, 0) || math.IsNaN(refreshExpiresAt) {
		return nil, malformed
	}
	record := &WalletCustomerTokenRecord{
		AccessToken:      data.AccessToken,
		RefreshToken:     data.RefreshToken,
		ExpiresAt:        now + int64(math.Floor(expiresIn)),
		RefreshExpiresAt: int64(math.Floor(refreshExpiresAt)),
	}
	if data.SessionID != nil {
		record.SessionID = *data.SessionID
	} else if previous != nil {
		record.SessionID = previous.SessionID
	}
	return record, nil
}

func copyRecord(record *WalletCustomerTokenRecord) *WalletCustomerTokenRecord {
	if record == nil {
		return nil
	}
	copied := *record
	return &copied
}
