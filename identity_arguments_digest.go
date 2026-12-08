package lunixi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// identityDigestMaxInteger is the largest integer magnitude a canonical JSON
// number may have (2^53 - 1).
const identityDigestMaxInteger = 9007199254740991

const identityDigestNumberMessage = "argumentsDigest accepts whole numbers between -9007199254740991 and 9007199254740991 only; pass amounts and decimals as strings"

// ArgumentsDigest returns the digest of a tool call's arguments for
// IdentityAgentVerifyRequest.ArgumentsDigest and
// IdentityAgentCommitReservationRequest.ArgumentsDigest: "sha256:" + the
// lowercase hex SHA-256 of the UTF-8 canonical JSON of value (RFC 8785,
// integers only). Every Lunixi SDK returns the same digest for the same
// arguments.
//
// value may hold nil, bool, string, numbers, maps with string keys, slices
// and arrays (pointers and interfaces are followed), json.Number and
// json.RawMessage (decoded with exact numbers). A number whose value is
// whole with a magnitude of at most 9007199254740991 is written as that
// integer whatever its Go type (1.0 → 1, 1e3 → 1000, -0.0 → 0). Object
// members are sorted by key in UTF-16 code-unit order and strings are
// written without escaping anything but the quote, the backslash and
// control characters. A fraction, a larger magnitude, NaN, infinity, a
// string that is not valid UTF-8 or any other type returns
// ErrConfiguration: pass amounts and decimals as strings ("12.50", "12500").
func ArgumentsDigest(value any) (string, error) {
	var out bytes.Buffer
	if err := identityDigestWrite(&out, reflect.ValueOf(value)); err != nil {
		return "", err
	}
	sum := sha256.Sum256(out.Bytes())
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

var (
	identityDigestRawType    = reflect.TypeOf(json.RawMessage(nil))
	identityDigestNumberType = reflect.TypeOf(json.Number(""))
)

func identityDigestWrite(out *bytes.Buffer, value reflect.Value) error {
	if !value.IsValid() {
		out.WriteString("null")
		return nil
	}
	switch value.Type() {
	case identityDigestRawType:
		return identityDigestRaw(out, value.Bytes())
	case identityDigestNumberType:
		return identityDigestNumber(out, value.String())
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if value.IsNil() {
			out.WriteString("null")
			return nil
		}
		return identityDigestWrite(out, value.Elem())
	case reflect.Bool:
		out.WriteString(strconv.FormatBool(value.Bool()))
	case reflect.String:
		return identityDigestString(out, value.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number := value.Int()
		if number > identityDigestMaxInteger || number < -identityDigestMaxInteger {
			return invalid(identityDigestNumberMessage)
		}
		out.WriteString(strconv.FormatInt(number, 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		number := value.Uint()
		if number > identityDigestMaxInteger {
			return invalid(identityDigestNumberMessage)
		}
		out.WriteString(strconv.FormatUint(number, 10))
	case reflect.Float32, reflect.Float64:
		return identityDigestFloat(out, value.Float())
	case reflect.Slice:
		if value.IsNil() {
			out.WriteString("null")
			return nil
		}
		return identityDigestArray(out, value)
	case reflect.Array:
		return identityDigestArray(out, value)
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return invalid("argumentsDigest accepts maps with string keys only")
		}
		if value.IsNil() {
			out.WriteString("null")
			return nil
		}
		return identityDigestObject(out, value)
	default:
		return invalid("argumentsDigest accepts nil, booleans, strings, integers, maps with string keys and slices only; pass amounts and decimals as strings")
	}
	return nil
}

// identityDigestRaw decodes JSON text keeping its numbers exact, then writes
// it canonically.
func identityDigestRaw(out *bytes.Buffer, raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return invalid("argumentsDigest: json.RawMessage is not valid JSON")
	}
	if decoder.More() {
		return invalid("argumentsDigest: json.RawMessage holds more than one JSON value")
	}
	return identityDigestWrite(out, reflect.ValueOf(decoded))
}

// identityDigestNumber writes a json.Number whose value is a whole number
// within the safe range (1.0 and 1e3 included).
func identityDigestNumber(out *bytes.Buffer, text string) error {
	if number, err := strconv.ParseInt(text, 10, 64); err == nil {
		if number > identityDigestMaxInteger || number < -identityDigestMaxInteger {
			return invalid(identityDigestNumberMessage)
		}
		out.WriteString(strconv.FormatInt(number, 10))
		return nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return invalid(identityDigestNumberMessage)
	}
	return identityDigestFloat(out, number)
}

// identityDigestFloat writes a whole float within the safe range as an
// integer; negative zero is 0.
func identityDigestFloat(out *bytes.Buffer, number float64) error {
	if math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) || math.Abs(number) > identityDigestMaxInteger {
		return invalid(identityDigestNumberMessage)
	}
	out.WriteString(strconv.FormatInt(int64(number), 10))
	return nil
}

func identityDigestArray(out *bytes.Buffer, value reflect.Value) error {
	out.WriteByte('[')
	for index := range value.Len() {
		if index > 0 {
			out.WriteByte(',')
		}
		if err := identityDigestWrite(out, value.Index(index)); err != nil {
			return err
		}
	}
	out.WriteByte(']')
	return nil
}

func identityDigestObject(out *bytes.Buffer, value reflect.Value) error {
	type member struct {
		key   string
		units []uint16
		value reflect.Value
	}
	members := make([]member, 0, value.Len())
	iterator := value.MapRange()
	for iterator.Next() {
		key := iterator.Key().String()
		if !utf8.ValidString(key) {
			return invalid("argumentsDigest: a map key is not valid UTF-8")
		}
		members = append(members, member{key: key, units: utf16.Encode([]rune(key)), value: iterator.Value()})
	}
	// RFC 8785 §3.2.3: member names sorted by their UTF-16 code units.
	slices.SortFunc(members, func(a, b member) int { return slices.Compare(a.units, b.units) })
	out.WriteByte('{')
	for index, entry := range members {
		if index > 0 {
			out.WriteByte(',')
		}
		if err := identityDigestString(out, entry.key); err != nil {
			return err
		}
		out.WriteByte(':')
		if err := identityDigestWrite(out, entry.value); err != nil {
			return err
		}
	}
	out.WriteByte('}')
	return nil
}

// identityDigestString writes a JSON string as RFC 8785 §3.2.2.2 does: only
// the quote, the backslash and control characters below U+0020 are escaped;
// everything else, U+007F, <, >, & and non-ASCII included, is raw UTF-8.
func identityDigestString(out *bytes.Buffer, text string) error {
	if !utf8.ValidString(text) {
		return invalid("argumentsDigest: a string is not valid UTF-8")
	}
	const hexDigits = "0123456789abcdef"
	out.WriteByte('"')
	for index := range len(text) {
		character := text[index]
		switch character {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\t':
			out.WriteString(`\t`)
		case '\n':
			out.WriteString(`\n`)
		case '\f':
			out.WriteString(`\f`)
		case '\r':
			out.WriteString(`\r`)
		default:
			if character < 0x20 {
				out.WriteString(`\u00`)
				out.WriteByte(hexDigits[character>>4])
				out.WriteByte(hexDigits[character&0xf])
			} else {
				out.WriteByte(character)
			}
		}
	}
	out.WriteByte('"')
	return nil
}
