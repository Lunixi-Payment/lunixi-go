package lunixi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const testHistoryImportJobID = "6c1f0e2a-8b4d-4f3e-9a7c-1d2e3f4a5b6c"

const testHistoryImportBatchResult = `{"success":true,"data":{"kind":"labels","received":2,"inserted":1,"deduplicated":0,"rejected":1,"rejections":[{"index":1,"ref":"e-2","code":"FRAUD_HISTORY_IMPORT_LABEL_REFERENCE_NOT_FOUND"}],"replayed":false}}`

func testHistoryImportLabels(count int) []map[string]any {
	rows := make([]map[string]any, count)
	for i := range rows {
		rows[i] = map[string]any{"eventId": "e-" + strconv.Itoa(i), "label": FraudHistoryImportLabelLegit}
	}
	return rows
}

func TestFraudHistoryImportsCreateSendsBodyActorAndKey(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":{"id":"`+testHistoryImportJobID+`","status":"OPEN"}}`)
	job := map[string]any{"rangeFrom": "2025-12-01T00:00:00Z", "cutoverAt": "2026-12-01T00:00:00+03:00", "kinds": []string{"events", "labels"}, "label": "Legacy import"}
	response, e := client.Fraud.HistoryImports.Create(context.Background(), job, "ops.jane", "hist-import-job-0001")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(response.Data), `"status":"OPEN"`) {
		t.Fatalf("job %s", response.Data)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "POST" || sent[0].URI != "/api/v1/fraud/history-imports" || sent[0].IdempotencyKey != "hist-import-job-0001" {
		t.Fatalf("create request %+v", sent)
	}
	if actors()[0] != "ops.jane" {
		t.Fatal("X-Actor-Id")
	}
	if body := decodeBody(t, sent[0].Body); len(body["kinds"].([]any)) != 2 {
		t.Fatalf("create body %v", body)
	}
}

func TestFraudHistoryImportsReadsSendPageQueryWithoutActor(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":[],"pageInfo":{"hasMore":false,"nextCursor":null}}`)
	imports := client.Fraud.HistoryImports
	ctx := context.Background()
	if _, e := imports.Get(ctx, testHistoryImportJobID); e != nil {
		t.Fatal(e)
	}
	if _, e := imports.List(ctx, FraudHistoryImportListQuery{Limit: 20, Cursor: "c1", Status: FraudHistoryImportStatusSealed}); e != nil {
		t.Fatal(e)
	}
	if _, e := imports.ListRejections(ctx, testHistoryImportJobID, FraudHistoryImportRejectionsQuery{Limit: 500, Cursor: "120"}); e != nil {
		t.Fatal(e)
	}
	base := "/api/v1/fraud/history-imports"
	want := []string{
		"GET " + base + "/" + testHistoryImportJobID,
		"GET " + base + "?cursor=c1&limit=20&status=SEALED",
		"GET " + base + "/" + testHistoryImportJobID + "/rejections?cursor=120&limit=500",
	}
	sent := requests()
	got := make([]string, len(sent))
	for i, request := range sent {
		got[i] = request.Method + " " + request.URI
	}
	if !slices.Equal(got, want) {
		t.Fatalf("requests\n got %v\nwant %v", got, want)
	}
	for _, actor := range actors() {
		if actor != "" {
			t.Fatalf("X-Actor-Id on a read: %q", actor)
		}
	}
}

func TestFraudHistoryImportsBatchesAndActionsUseDocumentedPathAndActor(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, testHistoryImportBatchResult)
	imports := client.Fraud.HistoryImports
	ctx := context.Background()
	id := testHistoryImportJobID
	calls := []func() (*Response, error){
		func() (*Response, error) {
			return imports.RecordEvents(ctx, id, 1, []map[string]any{{"eventId": "e-1", "anyLiveField": true}}, "ops.jane", "hist-import-batch-0001")
		},
		func() (*Response, error) {
			return imports.RecordLabels(ctx, id, 2, []map[string]any{{"eventId": "e-1", "label": "fraud"}}, "ops.jane", "")
		},
		func() (*Response, error) {
			return imports.RecordListEntries(ctx, id, 3, []map[string]any{{"ref": "r-1", "listType": "block"}}, "ops.jane", "")
		},
		func() (*Response, error) {
			return imports.RecordCustomerProfiles(ctx, id, 4, []map[string]any{{"ref": "p-1", "customerId": "c-1", "declaredMonthlyIncome": map[string]any{"amount": "2500000", "currency": "TRY"}}}, "ops.jane", "")
		},
		func() (*Response, error) { return imports.Seal(ctx, id, "ops.jane") },
		func() (*Response, error) { return imports.Cancel(ctx, id, "ops.jane") },
		func() (*Response, error) { return imports.Rollback(ctx, id, "ops.jane") },
		func() (*Response, error) { return imports.RetryRebuild(ctx, id, "ops.jane") },
	}
	for index, call := range calls {
		if _, e := call(); e != nil {
			t.Fatalf("call %d: %v", index, e)
		}
	}
	job := "/api/v1/fraud/history-imports/" + id
	want := []string{
		"POST " + job + "/events",
		"POST " + job + "/labels",
		"POST " + job + "/list-entries",
		"POST " + job + "/customer-profiles",
		"POST " + job + "/seal",
		"POST " + job + "/cancel",
		"POST " + job + "/rollback",
		"POST " + job + "/retry-rebuild",
	}
	sent := requests()
	got := make([]string, len(sent))
	for i, request := range sent {
		got[i] = request.Method + " " + request.URI
	}
	if !slices.Equal(got, want) {
		t.Fatalf("requests\n got %v\nwant %v", got, want)
	}
	for _, actor := range actors() {
		if actor != "ops.jane" {
			t.Fatalf("X-Actor-Id %q", actor)
		}
	}
	if sent[0].IdempotencyKey != "hist-import-batch-0001" || sent[1].IdempotencyKey != "" {
		t.Fatalf("idempotency keys %q %q", sent[0].IdempotencyKey, sent[1].IdempotencyKey)
	}
	if body := decodeBody(t, sent[0].Body); body["batchSeq"] != float64(1) || len(body["events"].([]any)) != 1 {
		t.Fatalf("events body %v", body)
	}
	if body := decodeBody(t, sent[2].Body); body["entries"] == nil {
		t.Fatalf("list entries body %v", body)
	}
	if body := decodeBody(t, sent[3].Body); body["profiles"] == nil {
		t.Fatalf("profiles body %v", body)
	}
	if len(sent[4].Body) != 0 {
		t.Fatalf("seal body %s", sent[4].Body)
	}
}

func TestFraudHistoryImportsUploadSplitsAndSums(t *testing.T) {
	client, requests, _ := newActorRecordingClient(t, testHistoryImportBatchResult)
	summary, e := client.Fraud.HistoryImports.Upload(context.Background(), testHistoryImportJobID, FraudHistoryImportKindLabels, testHistoryImportLabels(2001), "ops.jane", 5)
	if e != nil {
		t.Fatal(e)
	}
	if summary.Batches != 3 || summary.LastBatchSeq != 7 || summary.Received != 6 || summary.Inserted != 3 || summary.Deduplicated != 0 || summary.Rejected != 3 {
		t.Fatalf("summary %+v", summary)
	}
	if len(summary.Rejections) != 3 || summary.Rejections[1]["batchSeq"] != 6 || summary.Rejections[1]["code"] != "FRAUD_HISTORY_IMPORT_LABEL_REFERENCE_NOT_FOUND" {
		t.Fatalf("rejections %v", summary.Rejections)
	}
	sent := requests()
	if len(sent) != 3 {
		t.Fatalf("requests %d", len(sent))
	}
	for index, want := range []struct{ seq, rows int }{{5, 1000}, {6, 1000}, {7, 1}} {
		body := decodeBody(t, sent[index].Body)
		if body["batchSeq"] != float64(want.seq) || len(body["labels"].([]any)) != want.rows {
			t.Fatalf("batch %d: seq %v rows %d", index, body["batchSeq"], len(body["labels"].([]any)))
		}
		if sent[index].IdempotencyKey != "" {
			t.Fatal("upload sent an idempotency key")
		}
	}
}

func TestFraudHistoryImportsValidateLocally(t *testing.T) {
	client, requests, _ := newActorRecordingClient(t, `{"data":{}}`)
	imports := client.Fraud.HistoryImports
	ctx := context.Background()
	id := testHistoryImportJobID
	job := func(key string, value any) map[string]any {
		out := map[string]any{"rangeFrom": "2025-12-01T00:00:00Z"}
		out[key] = value
		return out
	}
	profile := func(field string, amount any) []map[string]any {
		return []map[string]any{{"ref": "p-1", field: map[string]any{"amount": amount, "currency": "TRY"}}}
	}
	label := []map[string]any{{"eventId": "e-1", "label": "fraud"}}
	cases := map[string]func() (any, error){
		"actor":        func() (any, error) { return imports.Create(ctx, job("label", "x"), "a:b", "") },
		"actor seal":   func() (any, error) { return imports.Seal(ctx, id, "") },
		"actor labels": func() (any, error) { return imports.RecordLabels(ctx, id, 1, label, strings.Repeat("x", 65), "") },
		"actor upload": func() (any, error) { return imports.Upload(ctx, id, "labels", label, "", 0) },
		"range offset": func() (any, error) {
			return imports.Create(ctx, job("rangeFrom", "2025-12-01T00:00:00"), "ops.jane", "")
		},
		"cutover date": func() (any, error) { return imports.Create(ctx, job("cutoverAt", "2026-12-01"), "ops.jane", "") },
		"no kinds":     func() (any, error) { return imports.Create(ctx, job("kinds", []string{}), "ops.jane", "") },
		"unknown kind": func() (any, error) { return imports.Create(ctx, job("kinds", []string{"payments"}), "ops.jane", "") },
		"label length": func() (any, error) {
			return imports.Create(ctx, job("label", strings.Repeat("x", 121)), "ops.jane", "")
		},
		"tenant":        func() (any, error) { return imports.Create(ctx, job("merchantId", "m"), "ops.jane", "") },
		"job id":        func() (any, error) { return imports.Get(ctx, "not-a-uuid") },
		"job id action": func() (any, error) { return imports.Seal(ctx, "../x", "ops.jane") },
		"batch seq":     func() (any, error) { return imports.RecordLabels(ctx, id, 0, label, "ops.jane", "") },
		"no rows":       func() (any, error) { return imports.RecordLabels(ctx, id, 1, nil, "ops.jane", "") },
		"too many labels": func() (any, error) {
			return imports.RecordLabels(ctx, id, 1, testHistoryImportLabels(1001), "ops.jane", "")
		},
		"too many events": func() (any, error) {
			return imports.RecordEvents(ctx, id, 1, testHistoryImportLabels(501), "ops.jane", "")
		},
		"label field": func() (any, error) {
			return imports.RecordLabels(ctx, id, 1, []map[string]any{{"eventId": "e-1", "score": 1}}, "ops.jane", "")
		},
		"numeric money": func() (any, error) {
			return imports.RecordCustomerProfiles(ctx, id, 1, profile("declaredMonthlyIncome", 2500000), "ops.jane", "")
		},
		"padded money": func() (any, error) {
			return imports.RecordCustomerProfiles(ctx, id, 1, profile("expectedMonthlyVolume", "01"), "ops.jane", "")
		},
		"upload kind":  func() (any, error) { return imports.Upload(ctx, id, "payments", label, "ops.jane", 0) },
		"upload empty": func() (any, error) { return imports.Upload(ctx, id, "labels", nil, "ops.jane", 0) },
		"list limit":   func() (any, error) { return imports.List(ctx, FraudHistoryImportListQuery{Limit: 101}) },
		"list status":  func() (any, error) { return imports.List(ctx, FraudHistoryImportListQuery{Status: "PENDING"}) },
		"rejection limit": func() (any, error) {
			return imports.ListRejections(ctx, id, FraudHistoryImportRejectionsQuery{Limit: 501})
		},
		"rejection cursor": func() (any, error) {
			return imports.ListRejections(ctx, id, FraudHistoryImportRejectionsQuery{Cursor: "abc"})
		},
	}
	for name, call := range cases {
		if _, e := call(); !errors.Is(e, ErrConfiguration) {
			t.Fatalf("%s: want ErrConfiguration, got %v", name, e)
		}
	}
	if sent := requests(); len(sent) != 0 {
		t.Fatalf("requests sent %+v", sent)
	}
}

func TestFraudHistoryImportAndWarningValuesMatchTheGatewayContract(t *testing.T) {
	if !slices.Equal(FraudHistoryImportKinds(), []string{"events", "labels", "list_entries", "customer_profiles"}) ||
		len(FraudHistoryImportStatuses()) != 7 ||
		!slices.Equal(FraudHistoryImportLabelOutcomes(), []string{"fraud", "legit", "loss_non_fraud"}) ||
		!slices.Equal(FraudHistoryImportListTypes(), []string{"block", "trusted"}) {
		t.Fatal("history import values")
	}
	if FraudHistoryImportMaxEventsPerBatch != 500 || FraudHistoryImportMaxLabelsPerBatch != 1000 || FraudHistoryImportMaxDepthMonths != 13 {
		t.Fatal("history import limits")
	}
	if !slices.Equal(FraudDecisionWarningCodes(), []string{"field_missing"}) || len(FraudDecisionWarningAffects()) != 7 {
		t.Fatal("decision warning values")
	}
	var warnings []FraudDecisionWarning
	if e := json.Unmarshal([]byte(`[{"code":"field_missing","field":"customer.id","affects":"customer_history"}]`), &warnings); e != nil {
		t.Fatal(e)
	}
	if len(warnings) != 1 || warnings[0] != (FraudDecisionWarning{Code: FraudDecisionWarningFieldMissing, Field: "customer.id", Affects: FraudDecisionWarningAffectsCustomerHistory}) {
		t.Fatalf("warnings %+v", warnings)
	}
}
