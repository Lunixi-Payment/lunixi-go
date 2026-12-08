package lunixi

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const testNamedListID = "6c1f0e2a-8b4d-4f3e-9a7c-1d2e3f4a5b6c"

func TestFraudNamedListsListSendsIncludeArchivedOnlyWhenTrue(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":{"lists":[{"id":"`+testNamedListID+`","reference":"@list:vip_customers"}]}}`)
	response, e := client.Fraud.NamedLists.List(context.Background(), false)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(response.Data), `"reference":"@list:vip_customers"`) {
		t.Fatalf("lists %s", response.Data)
	}
	if _, e := client.Fraud.NamedLists.List(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	sent := requests()
	if len(sent) != 2 || sent[0].URI != "/api/v1/fraud/named-lists" || sent[1].URI != "/api/v1/fraud/named-lists?includeArchived=true" {
		t.Fatalf("list requests %+v", sent)
	}
	if got := actors(); got[0] != "" || got[1] != "" {
		t.Fatalf("X-Actor-Id on a read: %v", got)
	}
}

func TestFraudNamedListsWritesUseDocumentedMethodPathAndActor(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":{"id":"`+testNamedListID+`"}}`)
	lists := client.Fraud.NamedLists
	ctx := context.Background()
	calls := []func() (*Response, error){
		func() (*Response, error) {
			return lists.Create(ctx, map[string]any{"slug": "vip_customers", "label": "VIP customers", "valueKind": FraudNamedListKindCustomerID}, "ops.jane")
		},
		func() (*Response, error) {
			return lists.Update(ctx, testNamedListID, map[string]any{"label": "VIP"}, "ops.jane")
		},
		func() (*Response, error) { return lists.Archive(ctx, testNamedListID, "ops.jane") },
		func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "C-10045", "note": "Corporate account"}, {"value": "C-10046", "expiresAt": "2027-06-30T00:00:00+03:00"}}, "ops.jane", false)
		},
		func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "TR"}}, "ops.jane", true)
		},
		func() (*Response, error) {
			return lists.RemoveItems(ctx, testNamedListID, []string{"C-10046"}, nil, "ops.jane")
		},
	}
	for index, call := range calls {
		if _, e := call(); e != nil {
			t.Fatalf("call %d: %v", index, e)
		}
	}
	base := "/api/v1/fraud/named-lists"
	want := []string{
		"POST " + base,
		"PATCH " + base + "/" + testNamedListID,
		"DELETE " + base + "/" + testNamedListID,
		"POST " + base + "/" + testNamedListID + "/items",
		"POST " + base + "/" + testNamedListID + "/items",
		"POST " + base + "/" + testNamedListID + "/items/remove",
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
	if body := decodeBody(t, sent[1].Body); len(body) != 1 || body["label"] != "VIP" {
		t.Fatalf("update body %v", body)
	}
	if len(sent[2].Body) != 0 {
		t.Fatalf("archive body %s", sent[2].Body)
	}
	if body := decodeBody(t, sent[3].Body); body["dryRun"] != nil || len(body["items"].([]any)) != 2 {
		t.Fatalf("add body %v", body)
	}
	if body := decodeBody(t, sent[4].Body); body["dryRun"] != true {
		t.Fatalf("dry run body %v", body)
	}
	if body := decodeBody(t, sent[5].Body); len(body) != 1 || body["values"].([]any)[0] != "C-10046" {
		t.Fatalf("remove body %v", body)
	}
}

func TestFraudNamedListItemsSendsPageQuery(t *testing.T) {
	client, requests, actors := newActorRecordingClient(t, `{"success":true,"data":{"items":[],"total":0,"limit":100,"offset":200}}`)
	if _, e := client.Fraud.NamedLists.ListItems(context.Background(), testNamedListID, FraudNamedListItemsQuery{Limit: 100, Offset: 200, Search: "a@b.co"}); e != nil {
		t.Fatal(e)
	}
	sent := requests()
	if len(sent) != 1 || sent[0].Method != "GET" || sent[0].URI != "/api/v1/fraud/named-lists/"+testNamedListID+"/items?limit=100&offset=200&search=a%40b.co" {
		t.Fatalf("items request %+v", sent)
	}
	if actors()[0] != "" {
		t.Fatal("X-Actor-Id on a read")
	}
}

func TestFraudNamedListsValidateLocally(t *testing.T) {
	client, requests, _ := newActorRecordingClient(t, `{"data":{}}`)
	lists := client.Fraud.NamedLists
	ctx := context.Background()
	list := func(key string, value any) map[string]any {
		out := map[string]any{"slug": "vip_customers", "label": "VIP", "valueKind": "customer_id"}
		out[key] = value
		return out
	}
	tooMany := make([]map[string]any, 5001)
	for i := range tooMany {
		tooMany[i] = map[string]any{"value": strconv.Itoa(i)}
	}
	cases := map[string]func() (*Response, error){
		"actor":         func() (*Response, error) { return lists.Create(ctx, list("slug", "ab"), "a:b") },
		"actor archive": func() (*Response, error) { return lists.Archive(ctx, testNamedListID, "") },
		"actor add": func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "x"}}, strings.Repeat("x", 65), false)
		},
		"slug case":  func() (*Response, error) { return lists.Create(ctx, list("slug", "VIP"), "ops.jane") },
		"slug digit": func() (*Response, error) { return lists.Create(ctx, list("slug", "1ab"), "ops.jane") },
		"value kind": func() (*Response, error) { return lists.Create(ctx, list("valueKind", "iban"), "ops.jane") },
		"label": func() (*Response, error) {
			return lists.Create(ctx, list("label", strings.Repeat("x", 121)), "ops.jane")
		},
		"tenant":       func() (*Response, error) { return lists.Create(ctx, list("merchantId", "m"), "ops.jane") },
		"empty update": func() (*Response, error) { return lists.Update(ctx, testNamedListID, map[string]any{}, "ops.jane") },
		"update kind": func() (*Response, error) {
			return lists.Update(ctx, testNamedListID, map[string]any{"valueKind": "ip"}, "ops.jane")
		},
		"list id": func() (*Response, error) {
			return lists.Update(ctx, "not-a-uuid", map[string]any{"label": "A"}, "ops.jane")
		},
		"no items": func() (*Response, error) { return lists.AddItems(ctx, testNamedListID, nil, "ops.jane", false) },
		"too many": func() (*Response, error) { return lists.AddItems(ctx, testNamedListID, tooMany, "ops.jane", false) },
		"note": func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "x", "note": strings.Repeat("n", 201)}}, "ops.jane", false)
		},
		"expires": func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "x", "expiresAt": "soon"}}, "ops.jane", false)
		},
		"item tenant": func() (*Response, error) {
			return lists.AddItems(ctx, testNamedListID, []map[string]any{{"value": "x", "merchantId": "m"}}, "ops.jane", false)
		},
		"remove nothing": func() (*Response, error) { return lists.RemoveItems(ctx, testNamedListID, nil, nil, "ops.jane") },
		"remove id": func() (*Response, error) {
			return lists.RemoveItems(ctx, testNamedListID, nil, []string{"x"}, "ops.jane")
		},
		"limit": func() (*Response, error) {
			return lists.ListItems(ctx, testNamedListID, FraudNamedListItemsQuery{Limit: 501})
		},
		"offset": func() (*Response, error) {
			return lists.ListItems(ctx, testNamedListID, FraudNamedListItemsQuery{Offset: -1})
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

func TestFraudNamedListValuesMatchTheGatewayContract(t *testing.T) {
	if len(FraudNamedListValueKinds()) != 13 {
		t.Fatal("value kinds")
	}
	if !slices.Equal(FraudNamedListPersonalDataKinds(), []string{"email", "phone", "tc_number", "card_fingerprint"}) ||
		!slices.Equal(FraudNamedListItemVerdicts(), []string{"new", "duplicate_in_request", "already_listed", "invalid"}) ||
		!slices.Equal(FraudNamedListItemReasons(), []string{"invalid_value", "note_too_long", "invalid_expires_at"}) {
		t.Fatal("named list values")
	}
	if FraudNamedListMaxListsPerMerchant != 200 || FraudNamedListMaxItemsPerList != 100000 || FraudNamedListMaxItemsPerCall != 5000 || FraudNamedListReferencePrefix != "@list:" {
		t.Fatal("named list limits")
	}
}
