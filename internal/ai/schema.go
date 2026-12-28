package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// invalidOutput is the user-facing error for model output that doesn't
// match what was asked for.
func invalidOutput(cause error) error {
	return apperr.Wrap(cause, apperr.CodeAIInvalidOutput, "Gemini's answer wasn't in the expected format. Try again.")
}

var (
	schemaMu    sync.Mutex
	schemaCache = map[string]*jsonschema.Schema{}
)

func compile(schema []byte) (*jsonschema.Schema, error) {
	key := string(schema)
	schemaMu.Lock()
	defer schemaMu.Unlock()
	if s, ok := schemaCache[key]; ok {
		return s, nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil, fmt.Errorf("schema is not JSON: %w", err)
	}
	c := jsonschema.NewCompiler()
	const loc = "mem://legaj/schema.json"
	if err := c.AddResource(loc, doc); err != nil {
		return nil, err
	}
	s, err := c.Compile(loc)
	if err != nil {
		return nil, fmt.Errorf("schema does not compile: %w", err)
	}
	schemaCache[key] = s
	return s, nil
}

// ValidateJSON checks that text is exactly one JSON value matching schema,
// including the keywords Gemini ignores server-side (minLength, maxLength,
// …). The returned error is an apperr with CodeAIInvalidOutput, and its
// cause never quotes the output.
func ValidateJSON(schema []byte, text string) error {
	s, err := compile(schema)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber() // the validator expects json.Number
	var v any
	if err := dec.Decode(&v); err != nil {
		return invalidOutput(errors.New("model output is not JSON"))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalidOutput(errors.New("model output has data after the JSON value"))
	}
	if err := s.Validate(v); err != nil {
		var ve *jsonschema.ValidationError
		if errors.As(err, &ve) {
			return invalidOutput(fmt.Errorf("model output failed schema validation at /%s", strings.Join(ve.InstanceLocation, "/")))
		}
		return invalidOutput(errors.New("model output failed schema validation"))
	}
	return nil
}

// sizeKeywords are the limits StripLimits removes.
var sizeKeywords = map[string]bool{"minItems": true, "maxItems": true, "minLength": true, "maxLength": true}

// nameMaps are keywords whose value maps names to schemas: their keys are
// names, never keywords, so a property called "maxLength" is kept.
var nameMaps = map[string]bool{"properties": true, "patternProperties": true, "$defs": true, "definitions": true, "dependentSchemas": true}

// dataKeywords hold instance data, not schemas: copied as they are.
var dataKeywords = map[string]bool{"enum": true, "const": true, "default": true, "examples": true}

// StripLimits returns schema without its size keywords (minItems, maxItems,
// minLength, maxLength) at any depth, everything else unchanged and in the
// same key order: Gemini writes its answer's fields in the schema's order.
// It's for a schema too complex for Gemini to serve with its limits (D57);
// the caller then checks the reply against the full schema with
// ValidateJSON, so no limit is lost.
func StripLimits(schema []byte) ([]byte, error) {
	var out bytes.Buffer
	dec := json.NewDecoder(bytes.NewReader(schema))
	dec.UseNumber()
	if err := stripValue(dec, &out, modeSchema); err != nil {
		return nil, fmt.Errorf("strip limits: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("strip limits: data after the schema")
	}
	return out.Bytes(), nil
}

type stripMode int

const (
	modeSchema stripMode = iota // keys are keywords
	modeNames                   // keys are names; each value is a schema
	modeData                    // copied unchanged
)

func stripValue(dec *json.Decoder, out *bytes.Buffer, mode stripMode) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case json.Delim('{'):
		out.WriteByte('{')
		first := true
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := keyTok.(string) // object keys are always strings
			if mode == modeSchema && sizeKeywords[key] {
				var skip json.RawMessage
				if err := dec.Decode(&skip); err != nil {
					return err
				}
				continue
			}
			if !first {
				out.WriteByte(',')
			}
			first = false
			writeJSON(out, key)
			out.WriteByte(':')
			if err := stripValue(dec, out, childMode(mode, key)); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil { // '}'
			return err
		}
		out.WriteByte('}')
	case json.Delim('['):
		out.WriteByte('[')
		for i := 0; dec.More(); i++ {
			if i > 0 {
				out.WriteByte(',')
			}
			// An array in a schema holds schemas (anyOf, prefixItems) or
			// strings (required, type); in data it stays data.
			if err := stripValue(dec, out, mode); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil { // ']'
			return err
		}
		out.WriteByte(']')
	default:
		writeJSON(out, tok)
	}
	return nil
}

// childMode is the mode of the value under key in an object read in mode.
func childMode(mode stripMode, key string) stripMode {
	switch {
	case mode == modeData:
		return modeData
	case mode == modeNames:
		return modeSchema
	case nameMaps[key]:
		return modeNames
	case dataKeywords[key]:
		return modeData
	default:
		return modeSchema
	}
}

func writeJSON(out *bytes.Buffer, v any) {
	b, _ := json.Marshal(v) // strings, json.Number, bools and nil always marshal
	out.Write(b)
}
