package ai_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

const answerSchema = `{
  "type": "object",
  "properties": {
    "answers": {
      "type": "array",
      "minItems": 3,
      "maxItems": 3,
      "items": {"type": "string", "minLength": 1, "maxLength": 40}
    }
  },
  "required": ["answers"],
  "additionalProperties": false
}`

func TestR5_SchemaInvalidRejected(t *testing.T) {
	bad := map[string]string{
		"not json":                         `Sure! Here are three answers: ...`,
		"missing field":                    `{}`,
		"wrong type":                       `{"answers": "one"}`,
		"too few":                          `{"answers": ["a", "b"]}`,
		"too long (client-side maxLength)": `{"answers": ["a", "b", "` + strings.Repeat("x", 41) + `"]}`,
		"extra field":                      `{"answers": ["a", "b", "c"], "note": "x"}`,
		"trailing garbage":                 `{"answers": ["a", "b", "c"]} and more`,
	}
	for name, text := range bad {
		t.Run(name, func(t *testing.T) {
			err := ai.ValidateJSON([]byte(answerSchema), text)
			if err == nil {
				t.Fatal("accepted")
			}
			if apperr.CodeOf(err) != apperr.CodeAIInvalidOutput {
				t.Fatalf("code = %q", apperr.CodeOf(err))
			}
		})
	}
}

func TestR5_SchemaValidAccepted(t *testing.T) {
	if err := ai.ValidateJSON([]byte(answerSchema), `{"answers": ["a", "b", "c"]}`); err != nil {
		t.Fatal(err)
	}
}

func TestR5_BrokenSchemaIsAnError(t *testing.T) {
	if err := ai.ValidateJSON([]byte(`{"type": 5}`), `{}`); err == nil {
		t.Fatal("a broken schema must not validate anything")
	}
}

// TestR62_StripLimitsRemovesOnlySizeKeywords: the four size keywords go at
// every depth; property names, data and every other keyword stay, in their
// order (Gemini answers in the schema's key order).
func TestR62_StripLimitsRemovesOnlySizeKeywords(t *testing.T) {
	in := `{
	  "type": "object",
	  "properties": {
	    "maxLength": {"type": "string", "maxLength": 5},
	    "list": {
	      "type": "array", "minItems": 1, "maxItems": 3,
	      "items": {
	        "type": "object",
	        "properties": {"s": {"type": "string", "minLength": 1, "description": "kept"}},
	        "required": ["s"], "additionalProperties": false
	      }
	    },
	    "kind": {"enum": [{"maxLength": 1}], "default": {"minItems": 2}}
	  },
	  "required": ["maxLength", "list", "kind"],
	  "anyOf": [{"maxItems": 2, "type": "object"}]
	}`
	want := `{"type":"object","properties":{` +
		`"maxLength":{"type":"string"},` +
		`"list":{"type":"array","items":{"type":"object","properties":{"s":{"type":"string","description":"kept"}},"required":["s"],"additionalProperties":false}},` +
		`"kind":{"enum":[{"maxLength":1}],"default":{"minItems":2}}},` +
		`"required":["maxLength","list","kind"],` +
		`"anyOf":[{"type":"object"}]}`
	got, err := ai.StripLimits([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestR62_StripLimitsRejectsBrokenSchemas(t *testing.T) {
	for _, in := range []string{``, `{`, `{"type": "object"} {}`, `{"a": [1, }`} {
		if _, err := ai.StripLimits([]byte(in)); err == nil {
			t.Errorf("StripLimits(%q) = nil error", in)
		}
	}
}
