package lunixi

// The vectors are a copy of contracts/vectors/identity-arguments-digest.json
// of the SDK monorepo: every Lunixi SDK must produce the same digests and
// refuse the same inputs.

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

const testArgumentsDigestVectors = `{
  "algorithm": "sha256 over canonical JSON (RFC 8785; integers only)",
  "vectors": [
    {
      "name": "empty object",
      "value": {},
      "canonical": "{}",
      "digest": "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
    },
    {
      "name": "key order",
      "value": {
        "b": 1,
        "a": "x"
      },
      "canonical": "{\"a\":\"x\",\"b\":1}",
      "digest": "sha256:cdab067e9f3beb32d1252cfd63e492592fecbf591b0d08cadb24bb17f3864246"
    },
    {
      "name": "payment tool call",
      "value": {
        "amount": "12500",
        "currency": "TRY",
        "recipient": {
          "iban": "TR000000000000000000000001",
          "name": "Örnek Alıcı"
        },
        "note": null,
        "instant": true
      },
      "canonical": "{\"amount\":\"12500\",\"currency\":\"TRY\",\"instant\":true,\"note\":null,\"recipient\":{\"iban\":\"TR000000000000000000000001\",\"name\":\"Örnek Alıcı\"}}",
      "digest": "sha256:f75a53b46eb6bfa9075d76a10ba6f7133bcb3ea78245c51e2bf54eedc8ef17e0"
    },
    {
      "name": "nested arrays",
      "value": {
        "items": [
          {
            "sku": "A-1",
            "qty": 2
          },
          {
            "sku": "B-2",
            "qty": 1
          }
        ],
        "tags": [],
        "meta": {}
      },
      "canonical": "{\"items\":[{\"qty\":2,\"sku\":\"A-1\"},{\"qty\":1,\"sku\":\"B-2\"}],\"meta\":{},\"tags\":[]}",
      "digest": "sha256:aad0f65baa5ccd7250d86d074ab6467ddb07f72ff4a586eee419d2d02bd87c30"
    },
    {
      "name": "string escapes",
      "value": {
        "text": "line1\nline2\t\"quoted\" back\\slash \u000f ",
        "slash": "a/b"
      },
      "canonical": "{\"slash\":\"a/b\",\"text\":\"line1\\nline2\\t\\\"quoted\\\" back\\\\slash \\u000f \"}",
      "digest": "sha256:ec832a4fd8b1bc627c9a0a494bf65b3d501ac3355a0f64897dee5e6b36dceb56"
    },
    {
      "name": "non-ascii text",
      "value": {
        "city": "İstanbul",
        "price": "€ 10",
        "emoji": "😀"
      },
      "canonical": "{\"city\":\"İstanbul\",\"emoji\":\"😀\",\"price\":\"€ 10\"}",
      "digest": "sha256:4a12cd50eea36c830062e3eeea565ff53cfdd241e9d8ab0cb416ee5d70d4348b"
    },
    {
      "name": "utf16 key order",
      "value": {
        "דּ": 1,
        "😀": 2,
        "z": 3,
        "é": 4,
        "A": 5
      },
      "canonical": "{\"A\":5,\"z\":3,\"é\":4,\"😀\":2,\"דּ\":1}",
      "digest": "sha256:cfe52c2abea67e10dbb735856d53b4e8780cc54c4aedcbfa010383f083380b95"
    },
    {
      "name": "integers",
      "value": {
        "zero": 0,
        "negative": -42,
        "max": 9007199254740991,
        "min": -9007199254740991
      },
      "canonical": "{\"max\":9007199254740991,\"min\":-9007199254740991,\"negative\":-42,\"zero\":0}",
      "digest": "sha256:b91682325dc74686709e11ae286a14fb749aad1f0bd5a8867ed8e1dae798d9b9"
    },
    {
      "name": "booleans and null",
      "value": {
        "a": true,
        "b": false,
        "c": null
      },
      "canonical": "{\"a\":true,\"b\":false,\"c\":null}",
      "digest": "sha256:58ea9f23c715c4f8fee078efd41139485403f053775482d58b6f4f454b34ecf0"
    },
    {
      "name": "top-level array",
      "value": [
        1,
        "two",
        {
          "three": 3
        }
      ],
      "canonical": "[1,\"two\",{\"three\":3}]",
      "digest": "sha256:5638683081b5aceda62f960bcb919a2c773077b6fdcb2e434beba64c36d0f8d9"
    }
  ],
  "rejected": [
    {
      "name": "fraction",
      "json": "{\"amount\":12.5}"
    },
    {
      "name": "exponent fraction",
      "json": "{\"rate\":1e-7}"
    },
    {
      "name": "beyond safe integer",
      "json": "{\"n\":9007199254740993}"
    }
  ]
}`

type testDigestVectorFile struct {
	Vectors []struct {
		Name      string          `json:"name"`
		Value     json.RawMessage `json:"value"`
		Canonical string          `json:"canonical"`
		Digest    string          `json:"digest"`
	} `json:"vectors"`
	Rejected []struct {
		Name string `json:"name"`
		JSON string `json:"json"`
	} `json:"rejected"`
}

func testDigestVectors(t *testing.T) testDigestVectorFile {
	t.Helper()
	var file testDigestVectorFile
	if err := json.Unmarshal([]byte(testArgumentsDigestVectors), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 || len(file.Rejected) == 0 {
		t.Fatal("no vectors")
	}
	return file
}

func testDigestDecode(t *testing.T, text []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestArgumentsDigestVectors(t *testing.T) {
	for _, vector := range testDigestVectors(t).Vectors {
		// As exact JSON text, decoded with json.Number numbers and decoded the
		// default way (float64 numbers).
		var floats any
		if err := json.Unmarshal(vector.Value, &floats); err != nil {
			t.Fatal(err)
		}
		decoded := testDigestDecode(t, vector.Value)
		for form, value := range map[string]any{"raw": vector.Value, "decoded": decoded, "float64": floats} {
			digest, err := ArgumentsDigest(value)
			if err != nil || digest != vector.Digest {
				t.Errorf("%s (%s): %s %v, want %s", vector.Name, form, digest, err, vector.Digest)
			}
		}
	}
}

func TestArgumentsDigestRejectsWhatTheVectorsRefuse(t *testing.T) {
	for _, rejected := range testDigestVectors(t).Rejected {
		var floats any
		if err := json.Unmarshal([]byte(rejected.JSON), &floats); err != nil {
			t.Fatal(err)
		}
		decoded := testDigestDecode(t, []byte(rejected.JSON))
		for form, value := range map[string]any{"raw": json.RawMessage(rejected.JSON), "decoded": decoded, "float64": floats} {
			_, err := ArgumentsDigest(value)
			if !errors.Is(err, ErrConfiguration) || !strings.Contains(err.Error(), "pass amounts and decimals as strings") {
				t.Errorf("%s (%s): %v", rejected.Name, form, err)
			}
		}
	}
}

func TestArgumentsDigestGoValues(t *testing.T) {
	type label string
	want, err := ArgumentsDigest(json.RawMessage(`{"amount":"12500","count":2,"tags":["a"],"ok":true,"note":null}`))
	if err != nil {
		t.Fatal(err)
	}
	var none *int
	for name, value := range map[string]any{
		"map[string]any":   map[string]any{"amount": "12500", "count": 2, "tags": []string{"a"}, "ok": true, "note": nil},
		"typed values":     map[label]any{"count": int64(2), "amount": "12500", "tags": [1]string{"a"}, "ok": true, "note": none},
		"json.Number":      map[string]any{"amount": "12500", "count": json.Number("2"), "tags": []any{"a"}, "ok": true, "note": nil},
		"whole float":      map[string]any{"amount": "12500", "count": 2.0, "tags": []any{"a"}, "ok": true, "note": nil},
		"float32":          map[string]any{"amount": "12500", "count": float32(2), "tags": []any{"a"}, "ok": true, "note": nil},
		"exponent number":  map[string]any{"amount": "12500", "count": json.Number("2e0"), "tags": []any{"a"}, "ok": true, "note": nil},
		"pointer to value": &map[string]any{"amount": "12500", "count": uint8(2), "tags": []any{"a"}, "ok": true, "note": nil},
	} {
		got, err := ArgumentsDigest(value)
		if err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", name, got, err, want)
		}
	}
	// Go's encoding/json escapes <, > and & and U+2028; the canonical form does not.
	html, _ := ArgumentsDigest(map[string]any{"q": "<a&b>\u2028\u007f"})
	raw, _ := ArgumentsDigest(json.RawMessage(`{"q":"<a&b>\u2028\u007f"}`))
	if html != raw || !strings.HasPrefix(html, "sha256:") || len(html) != len("sha256:")+64 {
		t.Fatalf("%s %s", html, raw)
	}
	for name, value := range map[string]any{
		"fraction":        map[string]any{"amount": 12.5},
		"NaN":             math.NaN(),
		"infinity":        math.Inf(1),
		"beyond int64":    int64(9007199254740992),
		"beyond uint":     uint64(1) << 60,
		"struct":          struct{ Amount string }{"1"},
		"int keys":        map[int]string{1: "a"},
		"invalid utf-8":   "\xff",
		"function":        func() {},
		"broken raw json": json.RawMessage(`{"a":`),
	} {
		if _, err := ArgumentsDigest(value); !errors.Is(err, ErrConfiguration) {
			t.Errorf("%s: want ErrConfiguration, got %v", name, err)
		}
	}
}

// Whole-valued numbers are integers whatever their type: 1.0 → 1, 1e3 →
// 1000, -0.0 → 0 (the "equivalent" section of the shared vector file).
func TestArgumentsDigestWholeValuedNumbers(t *testing.T) {
	const text = `{"n":1.0,"m":-0.0,"k":1e3}`
	const want = "sha256:32bf1dbb47e6334a2af3d7753a9e73ecd26c7982d79969fb9fe220fa19854427"
	var floats any
	if err := json.Unmarshal([]byte(text), &floats); err != nil {
		t.Fatal(err)
	}
	for form, value := range map[string]any{
		"raw": json.RawMessage(text), "decoded": testDigestDecode(t, []byte(text)), "float64": floats,
		"go values": map[string]any{"n": 1.0, "m": math.Copysign(0, -1), "k": float32(1000)},
	} {
		if digest, err := ArgumentsDigest(value); err != nil || digest != want {
			t.Errorf("%s: %s %v", form, digest, err)
		}
	}
}
