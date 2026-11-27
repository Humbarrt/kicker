// Package jsonschema validates JSON against the subset of JSON Schema that the capability
// schemas use (spec 11 §2): what protocol.Schema generates for the catalog, and what
// repositories ship for their own capabilities.
//
// Supported keywords: type (one name or a list), properties, required, additionalProperties
// (bool or schema), enum, const, minimum, maximum, minItems, maxItems, items, and the
// annotations title and description. Compile refuses a schema with any other keyword and names
// it, so a repository never ships a schema the kicker only half understands.
//
// Validate reports like the protocol decoder (spec 01 §6): an unknown field is a warning, unless
// additionalProperties is false; the first real problem is the error.
package jsonschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sort"
	"strings"
)

// Schema is a compiled schema.
type Schema struct {
	types      []string // empty = any type
	properties map[string]*Schema
	required   []string
	addlBool   *bool   // additionalProperties: false/true
	addl       *Schema // additionalProperties: schema
	enum       []any   // normalized values
	constVal   any
	hasConst   bool
	minimum    *big.Rat
	maximum    *big.Rat
	minItems   *int
	maxItems   *int
	items      *Schema
	Title      string
	Desc       string
}

var typeNames = []string{"object", "string", "integer", "number", "boolean", "array", "null"}

// Compile parses a schema. The error names the unsupported keyword or bad value and where it is
// (a JSON pointer, e.g. /properties/level).
func Compile(raw []byte) (*Schema, error) {
	v, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	return compile(v, "")
}

// MustCompile is Compile for schemas known to be valid (tests, built-in schemas).
func MustCompile(raw string) *Schema {
	s, err := Compile([]byte(raw))
	if err != nil {
		panic(err)
	}
	return s
}

// Keywords returns the supported keywords (for docs and error messages).
func Keywords() []string {
	return []string{"type", "properties", "required", "additionalProperties", "enum", "const",
		"minimum", "maximum", "minItems", "maxItems", "items", "title", "description"}
}

func compile(v any, ptr string) (*Schema, error) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema at %s: must be an object", root(ptr))
	}
	bad := func(kw, format string, a ...any) error {
		return fmt.Errorf("schema at %s: %s: %s", root(ptr+"/"+kw), kw, fmt.Sprintf(format, a...))
	}
	s := &Schema{}
	for _, kw := range sortedKeys(obj) {
		val := obj[kw]
		switch kw {
		case "title", "description":
			str, ok := val.(string)
			if !ok {
				return nil, bad(kw, "must be a string")
			}
			if kw == "title" {
				s.Title = str
			} else {
				s.Desc = str
			}
		case "type":
			switch t := val.(type) {
			case string:
				s.types = []string{t}
			case []any:
				for _, x := range t {
					str, ok := x.(string)
					if !ok {
						return nil, bad(kw, "must be a type name or a list of them")
					}
					s.types = append(s.types, str)
				}
			default:
				return nil, bad(kw, "must be a type name or a list of them")
			}
			if len(s.types) == 0 {
				return nil, bad(kw, "empty list")
			}
			for _, t := range s.types {
				if !slices.Contains(typeNames, t) {
					return nil, bad(kw, "unknown type %q", t)
				}
			}
		case "properties":
			props, ok := val.(map[string]any)
			if !ok {
				return nil, bad(kw, "must be an object")
			}
			s.properties = map[string]*Schema{}
			for _, name := range sortedKeys(props) {
				sub, err := compile(props[name], ptr+"/properties/"+escape(name))
				if err != nil {
					return nil, err
				}
				s.properties[name] = sub
			}
		case "required":
			list, ok := val.([]any)
			if !ok {
				return nil, bad(kw, "must be a list of names")
			}
			for _, x := range list {
				str, ok := x.(string)
				if !ok {
					return nil, bad(kw, "must be a list of names")
				}
				s.required = append(s.required, str)
			}
		case "additionalProperties":
			switch a := val.(type) {
			case bool:
				s.addlBool = &a
			default:
				sub, err := compile(a, ptr+"/additionalProperties")
				if err != nil {
					return nil, err
				}
				s.addl = sub
			}
		case "enum":
			list, ok := val.([]any)
			if !ok || len(list) == 0 {
				return nil, bad(kw, "must be a non-empty list")
			}
			s.enum = list
		case "const":
			s.constVal, s.hasConst = val, true
		case "minimum", "maximum":
			n, ok := val.(json.Number)
			if !ok {
				return nil, bad(kw, "must be a number")
			}
			r, ok := new(big.Rat).SetString(string(n))
			if !ok {
				return nil, bad(kw, "must be a number")
			}
			if kw == "minimum" {
				s.minimum = r
			} else {
				s.maximum = r
			}
		case "minItems", "maxItems":
			n, ok := val.(json.Number)
			i, err := n.Int64()
			if !ok || err != nil || i < 0 {
				return nil, bad(kw, "must be a non-negative integer")
			}
			c := int(i)
			if kw == "minItems" {
				s.minItems = &c
			} else {
				s.maxItems = &c
			}
		case "items":
			sub, err := compile(val, ptr+"/items")
			if err != nil {
				return nil, err
			}
			s.items = sub
		default:
			return nil, fmt.Errorf("schema at %s: unsupported keyword %q (supported: %s)",
				root(ptr), kw, strings.Join(Keywords(), ", "))
		}
	}
	for _, name := range s.required {
		if s.properties == nil || s.properties[name] == nil {
			if s.addlBool != nil && !*s.addlBool {
				return nil, fmt.Errorf("schema at %s: required field %q is not in properties", root(ptr), name)
			}
		}
	}
	return s, nil
}

// Validate checks a JSON value. Warnings (unknown fields) don't make it invalid.
func (s *Schema) Validate(raw []byte) (warnings []string, err error) {
	v, err := decode(raw)
	if err != nil {
		return nil, errors.New("not valid JSON")
	}
	err = s.check(v, "", &warnings)
	sort.Strings(warnings)
	return warnings, err
}

// ValidateValue checks an already decoded value (numbers as json.Number or float64/int).
func (s *Schema) ValidateValue(v any) (warnings []string, err error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return s.Validate(raw)
}

// Properties returns the names of the declared properties, sorted (for generated forms).
func (s *Schema) Properties() []string { return sortedKeys(s.properties) }

// Property returns a declared property's schema.
func (s *Schema) Property(name string) *Schema { return s.properties[name] }

// Types returns the allowed types (empty = any).
func (s *Schema) Types() []string { return s.types }

// Required reports whether a property is required.
func (s *Schema) Required(name string) bool { return slices.Contains(s.required, name) }

func (s *Schema) check(v any, path string, warnings *[]string) error {
	field := func(format string, a ...any) error {
		if path == "" {
			return fmt.Errorf(format, a...)
		}
		return fmt.Errorf("field %s: %s", path, fmt.Sprintf(format, a...))
	}
	if len(s.types) > 0 && !slices.ContainsFunc(s.types, func(t string) bool { return isType(v, t) }) {
		return field("must be %s", strings.Join(s.types, " or "))
	}
	if s.hasConst && !equal(v, s.constVal) {
		return field("must be %s", show(s.constVal))
	}
	if s.enum != nil && !slices.ContainsFunc(s.enum, func(e any) bool { return equal(v, e) }) {
		vals := make([]string, len(s.enum))
		for i, e := range s.enum {
			vals[i] = show(e)
		}
		return field("must be one of %s", strings.Join(vals, ", "))
	}
	switch x := v.(type) {
	case json.Number:
		r, _ := new(big.Rat).SetString(string(x))
		if s.minimum != nil && r.Cmp(s.minimum) < 0 {
			return field("must be at least %s", s.minimum.RatString())
		}
		if s.maximum != nil && r.Cmp(s.maximum) > 0 {
			return field("must be at most %s", s.maximum.RatString())
		}
	case []any:
		if s.minItems != nil && len(x) < *s.minItems {
			return field("needs at least %d items", *s.minItems)
		}
		if s.maxItems != nil && len(x) > *s.maxItems {
			return field("allows at most %d items", *s.maxItems)
		}
		if s.items != nil {
			for i, item := range x {
				if err := s.items.check(item, fmt.Sprintf("%s[%d]", path, i), warnings); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		for _, name := range s.required {
			if _, ok := x[name]; !ok {
				return fmt.Errorf("missing field %s", join(path, name))
			}
		}
		for _, k := range sortedKeys(x) {
			p := join(path, k)
			if sub, ok := s.properties[k]; ok {
				if err := sub.check(x[k], p, warnings); err != nil {
					return err
				}
				continue
			}
			switch {
			case s.addl != nil:
				if err := s.addl.check(x[k], p, warnings); err != nil {
					return err
				}
			case s.addlBool != nil && !*s.addlBool:
				return fmt.Errorf("unknown field %s", p)
			case s.addlBool != nil && *s.addlBool:
			case s.properties != nil:
				*warnings = append(*warnings, "unknown field "+p)
			}
		}
	}
	return nil
}

func isType(v any, t string) bool {
	switch t {
	case "null":
		return v == nil
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		r, ok := new(big.Rat).SetString(string(n))
		return ok && r.IsInt()
	}
	return false
}

// equal compares JSON values; numbers by value (1 == 1.0).
func equal(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		rx, ok1 := new(big.Rat).SetString(string(x))
		ry, ok2 := new(big.Rat).SetString(string(y))
		return ok1 && ok2 && rx.Cmp(ry) == 0
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, xv := range x {
			yv, ok := y[k]
			if !ok || !equal(xv, yv) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

func show(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func decode(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data")
	}
	return v, nil
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func root(ptr string) string {
	if ptr == "" {
		return "/"
	}
	return ptr
}

func escape(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "~", "~0"), "/", "~1")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
