// Package schema writes our Go types as JSON Schema, for the API description and the MCP tools.
package schema

import (
	"encoding/json"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

func enum[T ~string](values []T) *jsonschema.Schema {
	s := &jsonschema.Schema{Type: "string"}
	for _, v := range values {
		s.Enum = append(s.Enum, string(v))
	}
	return s
}

var named = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[scrape.Format]():    enum(scrape.Formats),
	reflect.TypeFor[scrape.Engine]():    enum(scrape.Engines),
	reflect.TypeFor[scrape.Mode]():      enum(scrape.Modes),
	reflect.TypeFor[scrape.ErrorCode](): enum(scrape.ErrorCodes),
}

// For describes T. It panics if T cannot be described, which a test would show.
func For[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: named})
	if err != nil {
		panic(err)
	}
	return s
}

// WithDefaults is For with the values of example as defaults.
func WithDefaults[T any](example T) *jsonschema.Schema {
	s := For[T]()
	raw, err := json.Marshal(example)
	if err != nil {
		panic(err)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		panic(err)
	}
	for name, p := range s.Properties {
		required := false
		for _, r := range s.Required {
			required = required || r == name
		}
		if value, ok := values[name]; ok && !required {
			p.Default = value
		}
	}
	return s
}
