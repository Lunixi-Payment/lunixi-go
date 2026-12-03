package lunixi

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// fieldRule is a per-field value check of the wallet customer session and
// wallet portal routes (the gateway DTO rules), applied before sending to
// the fields that are present:
//
//	pattern  the text must match
//	min/max  text length in UTF-16 code units, as the gateway counts (0: no bound)
//	trim     the gateway trims the value; the trimmed value is checked and sent
//	oneOf    one of the listed values
//	integer  an integer (a Go integer, a json.Number or digit text) within the range
//	list     a list of strings (or comma-separated text), sent comma-separated
//
// Errors name the field, never its value (passwords and codes included).
type fieldRule struct {
	pattern *regexp.Regexp
	min     int
	max     int
	trim    bool
	oneOf   []string
	integer *integerRule
	list    *listRule
}

type integerRule struct {
	min int64
	max int64 // 0: no upper bound
}

type listRule struct {
	max     int
	pattern *regexp.Regexp
}

// applyFieldRules checks the present members of values against rules and
// returns a copy with the values to send.
func applyFieldRules(label string, rules map[string]fieldRule, values map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	for field, rule := range rules {
		value, ok := out[field]
		if !ok || value == nil {
			continue
		}
		checked, err := checkFieldRule(label+"."+field, rule, value)
		if err != nil {
			return nil, err
		}
		out[field] = checked
	}
	return out, nil
}

func checkFieldRule(label string, rule fieldRule, value any) (any, error) {
	if rule.integer != nil {
		return checkIntegerRule(label, *rule.integer, value)
	}
	if rule.list != nil {
		return checkListRule(label, *rule.list, value)
	}
	text, ok := value.(string)
	if !ok {
		return nil, invalid(label + " must be a string")
	}
	if rule.trim {
		text = strings.TrimSpace(text)
	}
	length := utf16Length(text)
	if rule.min > 0 && length < rule.min {
		return nil, invalid(label + " must be at least " + strconv.Itoa(rule.min) + " characters")
	}
	if rule.max > 0 && length > rule.max {
		return nil, invalid(label + " must be at most " + strconv.Itoa(rule.max) + " characters")
	}
	if rule.oneOf != nil && !slices.Contains(rule.oneOf, text) {
		return nil, invalid(label + " must be one of " + strings.Join(rule.oneOf, ", "))
	}
	if rule.pattern != nil && !rule.pattern.MatchString(text) {
		return nil, invalid(label + " has an invalid format")
	}
	return text, nil
}

func checkIntegerRule(label string, rule integerRule, value any) (int64, error) {
	number, ok := integerOf(value)
	if text, isText := value.(string); isText {
		ok = false
		if text != "" && strings.Trim(text, "0123456789") == "" {
			number, ok = parseSafeInteger(text)
		}
	}
	if !ok || number < rule.min || (rule.max > 0 && number > rule.max) {
		bound := " " + strconv.FormatInt(rule.min, 10)
		if rule.max > 0 {
			bound += "-" + strconv.FormatInt(rule.max, 10)
		}
		return 0, invalid(label + " must be an integer" + bound)
	}
	return number, nil
}

func parseSafeInteger(text string) (int64, bool) {
	number, err := strconv.ParseInt(text, 10, 64)
	return number, err == nil && number <= MaxSafeInteger
}

func checkListRule(label string, rule listRule, value any) (string, error) {
	var items []string
	if text, ok := value.(string); ok {
		items = strings.Split(text, ",")
	} else if list, ok := stringsOf(value); ok {
		items = list
	}
	if len(items) == 0 || (rule.max > 0 && len(items) > rule.max) {
		return "", invalid(label + " must be a list of 1-" + strconv.Itoa(rule.max) + " values")
	}
	for _, item := range items {
		if rule.pattern != nil && !rule.pattern.MatchString(item) {
			return "", invalid(label + " has an invalid value")
		}
	}
	return strings.Join(items, ","), nil
}

// checkedQuery checks a filter set against a route's query parameters: an
// unknown filter is refused, the RequiredQuery parameters must be present
// and the rules are applied. Empty filters are left out.
func checkedQuery(label string, route Route, rules map[string]fieldRule, filters map[string]any) (map[string]any, error) {
	picked := map[string]any{}
	var unknown []string
	for key, value := range filters {
		if value == nil {
			continue
		}
		if !slices.Contains(route.Query, key) {
			unknown = append(unknown, key)
			continue
		}
		if emptyFilter(value) {
			continue
		}
		picked[key] = value
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, invalid(label + " does not accept the filter(s) " + strings.Join(unknown, ", "))
	}
	var missing []string
	for _, key := range route.RequiredQuery {
		if _, ok := picked[key]; !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return nil, invalid(label + " requires " + strings.Join(missing, ", "))
	}
	if rules == nil {
		return picked, nil
	}
	return applyFieldRules(label, rules, picked)
}

// walletEndUserIP: X-Lunixi-End-User-Ip, the end user's IP as you saw it
// (IPv4 or IPv6, no zone), a signal only.
func walletEndUserIP(value string) (string, error) {
	text := strings.TrimSpace(value)
	address, err := netip.ParseAddr(text)
	if err != nil || address.Zone() != "" {
		return "", invalid("endUserIp must be an IPv4 or IPv6 address")
	}
	return text, nil
}

// walletKey checks an Idempotency-Key of a wallet or wallet portal route:
// the route's own format when it has one, otherwise 1–128 printable ASCII
// characters without spaces.
func walletKey(label, key string, pattern *regexp.Regexp) (string, error) {
	if pattern != nil {
		if !pattern.MatchString(key) {
			return "", invalid("Idempotency-Key for " + label + " has an invalid format")
		}
		return key, nil
	}
	if !validWalletIdempotency(key) {
		return "", invalid("the wallet Idempotency-Key must be 1–128 printable ASCII characters without spaces")
	}
	return key, nil
}
