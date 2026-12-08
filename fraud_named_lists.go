package lunixi

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const fraudNamedListsPath = "/api/v1/fraud/named-lists"

const fraudNamedListActor = "actorID (X-Actor-Id) is required: the person in your organization making the change, 1–64 characters of letters, digits and . _ @ + -"

var (
	fraudNamedListSlugPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	fraudNamedListUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// FraudNamedListsClient manages named lists, referenced in rule values as
// "@list:<slug>". It needs the fraud:manage_lists permission. Writes need an
// actorID (sent as X-Actor-Id, written to the audit log). Changes reach
// decisions within seconds; flows do not need to be republished. Ready-made
// lists (scope "platform", readOnly true) can be read but not changed.
type FraudNamedListsClient struct{ client *Client }

// FraudNamedListItemsQuery pages a list's values. A zero Limit uses the
// default page size (50); Search matches an exact value.
type FraudNamedListItemsQuery struct {
	Limit  int
	Offset int
	Search string
}

// List returns your lists and the platform's ready-made lists
// (GET /api/v1/fraud/named-lists); Data is {"lists": [...]}.
func (n *FraudNamedListsClient) List(ctx context.Context, includeArchived bool) (*Response, error) {
	var query url.Values
	if includeArchived {
		query = url.Values{"includeArchived": {"true"}}
	}
	return n.client.Do(ctx, Request{Method: "GET", Path: fraudNamedListsPath, Query: query})
}

// Create creates a list (slug, label, valueKind, optional description). The
// slug and value kind cannot be changed later.
func (n *FraudNamedListsClient) Create(ctx context.Context, list map[string]any, actorID string) (*Response, error) {
	actor, e := fraudNamedListActorID(actorID)
	if e != nil {
		return nil, e
	}
	if e := validateFraudNamedListCreate(list); e != nil {
		return nil, e
	}
	return n.client.Do(ctx, Request{Method: "POST", Path: fraudNamedListsPath, Body: list, ActorID: actor})
}

// Update changes the label and/or description of a list.
func (n *FraudNamedListsClient) Update(ctx context.Context, listID string, changes map[string]any, actorID string) (*Response, error) {
	path, e := fraudNamedListPath(listID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudNamedListActorID(actorID)
	if e != nil {
		return nil, e
	}
	if e := validateFraudNamedListUpdate(changes); e != nil {
		return nil, e
	}
	return n.client.Do(ctx, Request{Method: "PATCH", Path: path, Body: changes, ActorID: actor})
}

// Archive archives a list. A list used by a flow or rule group that is not
// archived is refused with 409 fraud.named_list.in_use (details.usage).
func (n *FraudNamedListsClient) Archive(ctx context.Context, listID, actorID string) (*Response, error) {
	path, e := fraudNamedListPath(listID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudNamedListActorID(actorID)
	if e != nil {
		return nil, e
	}
	return n.client.Do(ctx, Request{Method: "DELETE", Path: path, ActorID: actor})
}

// ListItems returns one page of a list's values; Data is {list, items, total,
// limit, offset}. Personal data kinds are returned masked.
func (n *FraudNamedListsClient) ListItems(ctx context.Context, listID string, query FraudNamedListItemsQuery) (*Response, error) {
	path, e := fraudNamedListPath(listID)
	if e != nil {
		return nil, e
	}
	values := url.Values{}
	if query.Limit != 0 {
		if query.Limit < 1 || query.Limit > FraudNamedListMaxPageSize {
			return nil, invalid(fmt.Sprintf("limit must be an integer from 1 to %d", FraudNamedListMaxPageSize))
		}
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.Offset < 0 {
		return nil, invalid("offset must be a non-negative integer")
	}
	if query.Offset > 0 {
		values.Set("offset", strconv.Itoa(query.Offset))
	}
	if query.Search != "" {
		if utf8.RuneCountInString(query.Search) > FraudNamedListMaxValueLength {
			return nil, invalid(fmt.Sprintf("search must be a string of at most %d characters", FraudNamedListMaxValueLength))
		}
		values.Set("search", query.Search)
	}
	if len(values) == 0 {
		values = nil
	}
	return n.client.Do(ctx, Request{Method: "GET", Path: path + "/items", Query: values})
}

// AddItems adds up to 5,000 values (value, optional note and expiresAt).
// Values already on the list are reported, not rewritten. Every row comes back
// with a verdict (new, already_listed, duplicate_in_request, invalid) and, when
// invalid, a reason. With dryRun nothing is written.
func (n *FraudNamedListsClient) AddItems(ctx context.Context, listID string, items []map[string]any, actorID string, dryRun bool) (*Response, error) {
	path, e := fraudNamedListPath(listID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudNamedListActorID(actorID)
	if e != nil {
		return nil, e
	}
	if e := fraudNamedListCallSize(len(items), "items"); e != nil {
		return nil, e
	}
	for index, item := range items {
		if e := validateFraudNamedListItem(item, fmt.Sprintf("items[%d]", index)); e != nil {
			return nil, e
		}
	}
	body := map[string]any{"items": items}
	if dryRun {
		body["dryRun"] = true
	}
	return n.client.Do(ctx, Request{Method: "POST", Path: path + "/items", Body: body, ActorID: actor})
}

// RemoveItems removes values by value and/or by item id (up to 5,000
// together). Data carries removed, notFound, invalid, listVersion, itemCount.
func (n *FraudNamedListsClient) RemoveItems(ctx context.Context, listID string, values, itemIDs []string, actorID string) (*Response, error) {
	path, e := fraudNamedListPath(listID)
	if e != nil {
		return nil, e
	}
	actor, e := fraudNamedListActorID(actorID)
	if e != nil {
		return nil, e
	}
	if e := fraudNamedListCallSize(len(values)+len(itemIDs), "values and itemIDs together"); e != nil {
		return nil, e
	}
	if slices.Contains(values, "") || slices.Contains(itemIDs, "") {
		return nil, invalid("values and itemIDs must be non-empty strings")
	}
	for _, id := range itemIDs {
		if !fraudNamedListUUIDPattern.MatchString(id) {
			return nil, invalid("itemIDs must hold item UUIDs")
		}
	}
	body := map[string]any{}
	if len(values) > 0 {
		body["values"] = values
	}
	if len(itemIDs) > 0 {
		body["itemIds"] = itemIDs
	}
	return n.client.Do(ctx, Request{Method: "POST", Path: path + "/items/remove", Body: body, ActorID: actor})
}

func fraudNamedListActorID(actorID string) (string, error) {
	actor := strings.TrimSpace(actorID)
	if !actorIDPattern.MatchString(actor) {
		return "", invalid(fraudNamedListActor)
	}
	return actor, nil
}

func fraudNamedListPath(listID string) (string, error) {
	if !fraudNamedListUUIDPattern.MatchString(listID) {
		return "", invalid("listID must be the list's UUID")
	}
	return fraudNamedListsPath + "/" + url.PathEscape(listID), nil
}

func fraudNamedListCallSize(count int, what string) error {
	if count < 1 || count > FraudNamedListMaxItemsPerCall {
		return invalid(fmt.Sprintf("%s must hold 1 to %d entries per call", what, FraudNamedListMaxItemsPerCall))
	}
	return nil
}

func fraudNamedListText(object map[string]any, key string, limit int, field string) error {
	value, ok := object[key]
	if !ok {
		return nil
	}
	text, isText := value.(string)
	if !isText || utf8.RuneCountInString(text) > limit {
		return invalid(fmt.Sprintf("%s must be a string of at most %d characters", field, limit))
	}
	return nil
}

func validateFraudNamedListCreate(list map[string]any) error {
	if list == nil {
		return invalid("named list must be an object")
	}
	if e := rejectUnknownUkClaimFields(list, fraudNamedListCreateFields, "named list"); e != nil {
		return e
	}
	if slug, ok := list["slug"].(string); !ok || !fraudNamedListSlugPattern.MatchString(slug) {
		return invalid("slug must start with a lowercase letter and hold 2–64 lowercase letters, digits or underscores")
	}
	if label, ok := list["label"].(string); !ok || strings.TrimSpace(label) == "" {
		return invalid("label is required")
	}
	if e := fraudNamedListText(list, "label", FraudNamedListMaxLabelLength, "label"); e != nil {
		return e
	}
	if kind, ok := list["valueKind"].(string); !ok || !slices.Contains(fraudNamedListValueKinds, kind) {
		return invalid("valueKind must be one of: " + strings.Join(fraudNamedListValueKinds, ", "))
	}
	return fraudNamedListText(list, "description", FraudNamedListMaxDescriptionLen, "description")
}

func validateFraudNamedListUpdate(changes map[string]any) error {
	if e := rejectUnknownUkClaimFields(changes, fraudNamedListUpdateFields, "named list update"); e != nil {
		return e
	}
	if len(changes) == 0 {
		return invalid("pass label and/or description to change")
	}
	if e := fraudNamedListText(changes, "label", FraudNamedListMaxLabelLength, "label"); e != nil {
		return e
	}
	return fraudNamedListText(changes, "description", FraudNamedListMaxDescriptionLen, "description")
}

func validateFraudNamedListItem(item map[string]any, where string) error {
	if item == nil {
		return invalid(where + " must be an object")
	}
	if e := rejectUnknownUkClaimFields(item, fraudNamedListItemFields, where); e != nil {
		return e
	}
	value, ok := item["value"].(string)
	if !ok || value == "" || utf8.RuneCountInString(value) > FraudNamedListMaxValueLength {
		return invalid(fmt.Sprintf("%s.value must be a non-empty string of at most %d characters", where, FraudNamedListMaxValueLength))
	}
	if e := fraudNamedListText(item, "note", FraudNamedListMaxNoteLength, where+".note"); e != nil {
		return e
	}
	if expiresAt, ok := item["expiresAt"]; ok {
		return requireUkClaimTime(expiresAt, where+".expiresAt")
	}
	return nil
}
