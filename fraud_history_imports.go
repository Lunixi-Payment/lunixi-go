package lunixi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const fraudHistoryImportsPath = "/api/v1/fraud/history-imports"

const fraudHistoryImportActor = "actorID (X-Actor-Id) is required: the person in your organization running the import, 1–64 characters of letters, digits and . _ @ + -"

var (
	fraudHistoryImportTimestamp        = regexp.MustCompile(`(?i)` + FraudHistoryImportTimestampPattern)
	fraudHistoryImportNonNegativeMinor = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	fraudHistoryImportRejectionsCursor = regexp.MustCompile(`^[0-9]{1,19}$`)
)

// fraudHistoryImportBatchKind is, per kind, the batch endpoint path segment,
// the body key, the batch size and the row fields checked before sending
// (events follow the live event contract and are only checked to be objects).
type fraudHistoryImportBatchKind struct {
	path   string
	key    string
	max    int
	fields []string
}

var fraudHistoryImportBatchKinds = map[string]fraudHistoryImportBatchKind{
	FraudHistoryImportKindEvents:           {path: "events", key: "events", max: FraudHistoryImportMaxEventsPerBatch},
	FraudHistoryImportKindLabels:           {path: "labels", key: "labels", max: FraudHistoryImportMaxLabelsPerBatch, fields: fraudHistoryImportLabelFields},
	FraudHistoryImportKindListEntries:      {path: "list-entries", key: "entries", max: FraudHistoryImportMaxListEntriesPerBatch, fields: fraudHistoryImportListEntryFields},
	FraudHistoryImportKindCustomerProfiles: {path: "customer-profiles", key: "profiles", max: FraudHistoryImportMaxCustomerProfilesPerBatch, fields: fraudHistoryImportCustomerProfileFields},
}

// FraudHistoryImportsClient uploads past events, outcome labels, list entries
// and declared customer profiles in batches to a job
// (/api/v1/fraud/history-imports). Open a job, upload batches, then Seal it:
// counters are built from the imported rows in the background. Imported rows
// are not billed and raise no alerts. Writes need the fraud:override
// permission and an actorID (sent as X-Actor-Id); reads need
// fraud:view_decisions. A batch is identified by kind + batchSeq: sending the
// same batch again returns the stored result (replayed: true). A bad row is
// rejected with a code (rejections); the rest of the batch is kept.
type FraudHistoryImportsClient struct{ client *Client }

// FraudHistoryImportListQuery pages your jobs. A zero Limit uses the default
// page size; Status is one of FraudHistoryImportStatuses().
type FraudHistoryImportListQuery struct {
	Limit  int
	Cursor string
	Status string
}

// FraudHistoryImportRejectionsQuery pages a job's rejected rows. A zero Limit
// uses the default page size; Cursor is the previous page's nextCursor.
type FraudHistoryImportRejectionsQuery struct {
	Limit  int
	Cursor string
}

// FraudHistoryImportUploadSummary is the result of Upload: the totals of the
// batches sent and every rejected row with the batchSeq it was sent in.
type FraudHistoryImportUploadSummary struct {
	Batches      int
	LastBatchSeq int
	Received     int64
	Inserted     int64
	Deduplicated int64
	Rejected     int64
	Rejections   []map[string]any
}

// Create opens a job (rangeFrom, optional cutoverAt, kinds, label). rangeFrom
// is at most 13 months before cutoverAt (default: now); timestamps need an
// explicit offset. idempotencyKey may be empty.
func (h *FraudHistoryImportsClient) Create(ctx context.Context, job map[string]any, actorID, idempotencyKey string) (*Response, error) {
	actor, e := fraudHistoryImportActorID(actorID)
	if e != nil {
		return nil, e
	}
	if e := validateFraudHistoryImportCreate(job); e != nil {
		return nil, e
	}
	return h.client.Do(ctx, Request{Method: "POST", Path: fraudHistoryImportsPath, Body: job, ActorID: actor, IdempotencyKey: idempotencyKey})
}

// Get returns a job: status, per-kind counters, imported time range and field
// coverage.
func (h *FraudHistoryImportsClient) Get(ctx context.Context, jobID string) (*Response, error) {
	path, e := fraudHistoryImportPath(jobID)
	if e != nil {
		return nil, e
	}
	return h.client.Do(ctx, Request{Method: "GET", Path: path})
}

// List returns your jobs, newest first; Data is the job array and PageInfo
// carries hasMore, nextCursor and totalCount.
func (h *FraudHistoryImportsClient) List(ctx context.Context, query FraudHistoryImportListQuery) (*Response, error) {
	values := url.Values{}
	if query.Limit != 0 {
		if e := fraudHistoryImportLimit(query.Limit, FraudHistoryImportMaxListPageSize); e != nil {
			return nil, e
		}
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.Cursor != "" {
		values.Set("cursor", query.Cursor)
	}
	if query.Status != "" {
		if !slices.Contains(fraudHistoryImportStatuses, query.Status) {
			return nil, invalid("status must be one of: " + strings.Join(fraudHistoryImportStatuses, ", "))
		}
		values.Set("status", query.Status)
	}
	if len(values) == 0 {
		values = nil
	}
	return h.client.Do(ctx, Request{Method: "GET", Path: fraudHistoryImportsPath, Query: values})
}

// ListRejections returns the rejected rows of a job (your eventId / ref and a
// code; values are not stored), paged like List.
func (h *FraudHistoryImportsClient) ListRejections(ctx context.Context, jobID string, query FraudHistoryImportRejectionsQuery) (*Response, error) {
	path, e := fraudHistoryImportPath(jobID)
	if e != nil {
		return nil, e
	}
	values := url.Values{}
	if query.Limit != 0 {
		if e := fraudHistoryImportLimit(query.Limit, FraudHistoryImportMaxRejectionsPageSize); e != nil {
			return nil, e
		}
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.Cursor != "" {
		if !fraudHistoryImportRejectionsCursor.MatchString(query.Cursor) {
			return nil, invalid("cursor must be the nextCursor string of the previous page")
		}
		values.Set("cursor", query.Cursor)
	}
	if len(values) == 0 {
		values = nil
	}
	return h.client.Do(ctx, Request{Method: "GET", Path: path + "/rejections", Query: values})
}

// RecordEvents uploads up to 500 past events in the live event format. Events
// must be before the job's cutoverAt and not before rangeFrom. batchSeq is 1,
// 2, 3, … per kind; idempotencyKey may be empty.
func (h *FraudHistoryImportsClient) RecordEvents(ctx context.Context, jobID string, batchSeq int, events []map[string]any, actorID, idempotencyKey string) (*Response, error) {
	return h.recordBatch(ctx, FraudHistoryImportKindEvents, jobID, batchSeq, events, actorID, idempotencyKey)
}

// RecordLabels uploads up to 1,000 outcome labels (fraud, legit,
// loss_non_fraud), each bound to one of your events by eventId (or the
// paymentId of an imported event). Needs the labels kind on the job.
func (h *FraudHistoryImportsClient) RecordLabels(ctx context.Context, jobID string, batchSeq int, labels []map[string]any, actorID, idempotencyKey string) (*Response, error) {
	return h.recordBatch(ctx, FraudHistoryImportKindLabels, jobID, batchSeq, labels, actorID, idempotencyKey)
}

// RecordListEntries uploads up to 1,000 block / trusted list entries. They
// take effect on live decisions as soon as they are written. Needs the
// list_entries kind.
func (h *FraudHistoryImportsClient) RecordListEntries(ctx context.Context, jobID string, batchSeq int, entries []map[string]any, actorID, idempotencyKey string) (*Response, error) {
	return h.recordBatch(ctx, FraudHistoryImportKindListEntries, jobID, batchSeq, entries, actorID, idempotencyKey)
}

// RecordCustomerProfiles uploads up to 1,000 declared customer profiles
// (monthly income and/or expected monthly volume as {amount, currency} with a
// minor-unit string amount). For each customer the latest declaredAt wins.
// Needs the customer_profiles kind.
func (h *FraudHistoryImportsClient) RecordCustomerProfiles(ctx context.Context, jobID string, batchSeq int, profiles []map[string]any, actorID, idempotencyKey string) (*Response, error) {
	return h.recordBatch(ctx, FraudHistoryImportKindCustomerProfiles, jobID, batchSeq, profiles, actorID, idempotencyKey)
}

// Upload splits rows of one kind (FraudHistoryImportKinds()) into batches of
// the largest allowed size and uploads them one after another, numbering them
// from startBatchSeq (0 means 1). To resume after an error, call again with
// the remaining rows and the next batchSeq; an already uploaded batch with the
// same content is returned as stored, not written twice. On an error the
// summary of the batches already sent is returned with it.
func (h *FraudHistoryImportsClient) Upload(ctx context.Context, jobID, kind string, rows []map[string]any, actorID string, startBatchSeq int) (*FraudHistoryImportUploadSummary, error) {
	spec, ok := fraudHistoryImportBatchKinds[kind]
	if !ok {
		return nil, invalid("kind must be one of: " + strings.Join(fraudHistoryImportKinds, ", "))
	}
	if len(rows) == 0 {
		return nil, invalid("rows must be a non-empty array")
	}
	actor, e := fraudHistoryImportActorID(actorID)
	if e != nil {
		return nil, e
	}
	if _, e := fraudHistoryImportPath(jobID); e != nil {
		return nil, e
	}
	batchSeq := startBatchSeq
	if batchSeq == 0 {
		batchSeq = 1
	}
	if e := fraudHistoryImportBatchSeq(batchSeq); e != nil {
		return nil, e
	}
	if int64(batchSeq)+int64((len(rows)-1)/spec.max) > FraudHistoryImportMaxBatchSeq {
		return nil, invalid(fmt.Sprintf("batchSeq must be an integer from 1 to %d", FraudHistoryImportMaxBatchSeq))
	}
	summary := &FraudHistoryImportUploadSummary{Rejections: []map[string]any{}}
	for offset := 0; offset < len(rows); offset += spec.max {
		chunk := rows[offset:min(len(rows), offset+spec.max)]
		response, e := h.recordBatch(ctx, kind, jobID, batchSeq, chunk, actor, "")
		if e != nil {
			return summary, e
		}
		summary.Batches++
		summary.LastBatchSeq = batchSeq
		summary.add(response.Data, batchSeq)
		batchSeq++
	}
	return summary, nil
}

func (s *FraudHistoryImportUploadSummary) add(data json.RawMessage, batchSeq int) {
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil {
		return
	}
	for key, total := range map[string]*int64{"received": &s.Received, "inserted": &s.Inserted, "deduplicated": &s.Deduplicated, "rejected": &s.Rejected} {
		if number, ok := result[key].(json.Number); ok {
			if value, e := number.Int64(); e == nil {
				*total += value
			}
		}
	}
	rejections, _ := result["rejections"].([]any)
	for _, entry := range rejections {
		row := map[string]any{}
		if fields, ok := entry.(map[string]any); ok {
			for key, value := range fields {
				row[key] = value
			}
		}
		row["batchSeq"] = batchSeq
		s.Rejections = append(s.Rejections, row)
	}
}

// Seal marks the upload as finished; counters are built in the background.
func (h *FraudHistoryImportsClient) Seal(ctx context.Context, jobID, actorID string) (*Response, error) {
	return h.jobAction(ctx, jobID, "seal", actorID)
}

// Cancel stops an open job. Imported rows are kept; use Rollback to remove
// them.
func (h *FraudHistoryImportsClient) Cancel(ctx context.Context, jobID, actorID string) (*Response, error) {
	return h.jobAction(ctx, jobID, "cancel", actorID)
}

// Rollback removes the rows written by this job (live data is never
// touched). Allowed before counters are built. Large jobs are removed in
// parts: call again while Data.completed is false.
func (h *FraudHistoryImportsClient) Rollback(ctx context.Context, jobID, actorID string) (*Response, error) {
	return h.jobAction(ctx, jobID, "rollback", actorID)
}

// RetryRebuild queues a failed job again; building continues from the last
// completed step.
func (h *FraudHistoryImportsClient) RetryRebuild(ctx context.Context, jobID, actorID string) (*Response, error) {
	return h.jobAction(ctx, jobID, "retry-rebuild", actorID)
}

func (h *FraudHistoryImportsClient) recordBatch(ctx context.Context, kind, jobID string, batchSeq int, rows []map[string]any, actorID, idempotencyKey string) (*Response, error) {
	path, e := fraudHistoryImportPath(jobID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudHistoryImportActorID(actorID)
	if e != nil {
		return nil, e
	}
	body, e := fraudHistoryImportBatchBody(kind, batchSeq, rows)
	if e != nil {
		return nil, e
	}
	return h.client.Do(ctx, Request{Method: "POST", Path: path + "/" + fraudHistoryImportBatchKinds[kind].path, Body: body, ActorID: actor, IdempotencyKey: idempotencyKey})
}

func (h *FraudHistoryImportsClient) jobAction(ctx context.Context, jobID, action, actorID string) (*Response, error) {
	path, e := fraudHistoryImportPath(jobID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudHistoryImportActorID(actorID)
	if e != nil {
		return nil, e
	}
	return h.client.Do(ctx, Request{Method: "POST", Path: path + "/" + action, ActorID: actor})
}

func fraudHistoryImportActorID(actorID string) (string, error) {
	actor := strings.TrimSpace(actorID)
	if !actorIDPattern.MatchString(actor) {
		return "", invalid(fraudHistoryImportActor)
	}
	return actor, nil
}

func fraudHistoryImportPath(jobID string) (string, error) {
	if !fraudNamedListUUIDPattern.MatchString(jobID) {
		return "", invalid("jobID must be the history import job's UUID")
	}
	return fraudHistoryImportsPath + "/" + url.PathEscape(jobID), nil
}

func fraudHistoryImportBatchSeq(batchSeq int) error {
	if batchSeq < 1 || int64(batchSeq) > FraudHistoryImportMaxBatchSeq {
		return invalid(fmt.Sprintf("batchSeq must be an integer from 1 to %d", FraudHistoryImportMaxBatchSeq))
	}
	return nil
}

func fraudHistoryImportLimit(limit, max int) error {
	if limit < 1 || limit > max {
		return invalid(fmt.Sprintf("limit must be an integer from 1 to %d", max))
	}
	return nil
}

func validateFraudHistoryImportCreate(job map[string]any) error {
	if job == nil {
		return invalid("history import job must be an object")
	}
	if e := rejectUnknownUkClaimFields(job, fraudHistoryImportCreateFields, "history import job"); e != nil {
		return e
	}
	if e := requireFraudHistoryImportTimestamp(job["rangeFrom"], "rangeFrom"); e != nil {
		return e
	}
	if cutoverAt, ok := job["cutoverAt"]; ok {
		if e := requireFraudHistoryImportTimestamp(cutoverAt, "cutoverAt"); e != nil {
			return e
		}
	}
	if kinds, ok := job["kinds"]; ok && !validFraudHistoryImportKinds(kinds) {
		return invalid("kinds must be a non-empty array of: " + strings.Join(fraudHistoryImportKinds, ", "))
	}
	if label, ok := job["label"]; ok {
		text, isText := label.(string)
		if !isText || utf8.RuneCountInString(text) > FraudHistoryImportMaxLabelLength {
			return invalid(fmt.Sprintf("label must be a string of at most %d characters", FraudHistoryImportMaxLabelLength))
		}
	}
	return nil
}

func validFraudHistoryImportKinds(value any) bool {
	var kinds []string
	switch list := value.(type) {
	case []string:
		kinds = list
	case []any:
		for _, entry := range list {
			kind, ok := entry.(string)
			if !ok {
				return false
			}
			kinds = append(kinds, kind)
		}
	default:
		return false
	}
	if len(kinds) == 0 || len(kinds) > len(fraudHistoryImportKinds) {
		return false
	}
	for _, kind := range kinds {
		if !slices.Contains(fraudHistoryImportKinds, kind) {
			return false
		}
	}
	return true
}

func requireFraudHistoryImportTimestamp(value any, field string) error {
	if text, ok := value.(string); ok && fraudHistoryImportTimestamp.MatchString(text) {
		return nil
	}
	return invalid(field + " must be an ISO-8601 timestamp with an explicit offset (Z or ±hh:mm)")
}

// fraudHistoryImportBatchBody checks the rows of one kind (objects with known
// fields; everything else is checked by the server row by row) and returns
// {batchSeq, <events|labels|entries|profiles>}.
func fraudHistoryImportBatchBody(kind string, batchSeq int, rows []map[string]any) (map[string]any, error) {
	spec, ok := fraudHistoryImportBatchKinds[kind]
	if !ok {
		return nil, invalid("kind must be one of: " + strings.Join(fraudHistoryImportKinds, ", "))
	}
	if len(rows) == 0 || len(rows) > spec.max {
		return nil, invalid(fmt.Sprintf("a %s batch must hold 1-%d rows", kind, spec.max))
	}
	for index, row := range rows {
		if row == nil {
			return nil, invalid(fmt.Sprintf("row %d of the %s batch must be an object", index, kind))
		}
		if spec.fields != nil {
			if e := rejectUnknownUkClaimFields(row, spec.fields, fmt.Sprintf("%s row %d", kind, index)); e != nil {
				return nil, e
			}
		}
		if kind == FraudHistoryImportKindCustomerProfiles {
			for _, field := range []string{"declaredMonthlyIncome", "expectedMonthlyVolume"} {
				if e := checkFraudHistoryImportMoney(row, field, index); e != nil {
					return nil, e
				}
			}
		}
	}
	if e := fraudHistoryImportBatchSeq(batchSeq); e != nil {
		return nil, e
	}
	return map[string]any{"batchSeq": batchSeq, spec.key: rows}, nil
}

func checkFraudHistoryImportMoney(row map[string]any, field string, index int) error {
	value, ok := row[field]
	if !ok {
		return nil
	}
	var amount, currency any
	switch money := value.(type) {
	case map[string]any:
		amount, currency = money["amount"], money["currency"]
	case map[string]string:
		amount, currency = money["amount"], money["currency"]
	}
	text, isText := amount.(string)
	code, isCode := currency.(string)
	if !isText || !fraudHistoryImportNonNegativeMinor.MatchString(text) || !isCode || code == "" {
		return invalid(fmt.Sprintf(`row %d: %s must be {amount, currency} with a minor-unit integer string amount (e.g. "2500000"), not a number`, index, field))
	}
	return nil
}
