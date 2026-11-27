package jsonschema

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Capability is a compiled capability schema document (catalog/*.schema.json, or a third-party
// capability in a repository's release.json): its parts as $defs (spec 11 §2).
type Capability struct {
	Key         string // id@N
	ID          string
	Version     int
	Title       string
	Description string
	Roles       []string // x-roles (catalog capabilities only)
	Params      *Schema  // nil = none
	Config      *Schema
	Events      map[string]*Schema // nil schema = no data
	Commands    map[string]*Schema
}

var (
	catalogID    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	thirdPartyID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.[a-z0-9][a-z0-9_-]*/[a-z][a-z0-9_]*$`)
	partName     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// ParseKey splits a capability key "id@N". thirdParty reports the vendor.name/thing form.
func ParseKey(key string) (id string, version int, thirdParty bool, err error) {
	id, v, ok := strings.Cut(key, "@")
	if !ok {
		return "", 0, false, fmt.Errorf("capability %q: needs @version, e.g. %s@1", key, key)
	}
	version, err = strconv.Atoi(v)
	if err != nil || version < 1 || v != strconv.Itoa(version) {
		return "", 0, false, fmt.Errorf("capability %q: the version must be a whole number from 1", key)
	}
	switch {
	case catalogID.MatchString(id):
		return id, version, false, nil
	case thirdPartyID.MatchString(id):
		return id, version, true, nil
	}
	return "", 0, false, fmt.Errorf("capability %q: names are catalog_name@N or vendor.name/thing@N (lowercase)", key)
}

var docKeys = []string{"$schema", "$id", "title", "description", "$defs", "x-roles"}

// CompileCapability compiles a capability schema document. key is the capability it must
// describe (the file name or the key in release.json); its title, if given, must match.
func CompileCapability(key string, raw []byte) (*Capability, error) {
	id, version, _, err := ParseKey(key)
	if err != nil {
		return nil, err
	}
	v, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: schema: %w", key, err)
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: the schema must be an object", key)
	}
	c := &Capability{Key: key, ID: id, Version: version, Events: map[string]*Schema{}, Commands: map[string]*Schema{}}
	for _, k := range sortedKeys(doc) {
		if !slices.Contains(docKeys, k) {
			return nil, fmt.Errorf("%s: unsupported top-level keyword %q (allowed: %s)", key, k, strings.Join(docKeys, ", "))
		}
	}
	str := func(k string) (string, error) {
		if doc[k] == nil {
			return "", nil
		}
		s, ok := doc[k].(string)
		if !ok {
			return "", fmt.Errorf("%s: %s must be a string", key, k)
		}
		return s, nil
	}
	if c.Title, err = str("title"); err != nil {
		return nil, err
	}
	if c.Title != "" && c.Title != key {
		return nil, fmt.Errorf("%s: title is %q, expected %q", key, c.Title, key)
	}
	if c.Description, err = str("description"); err != nil {
		return nil, err
	}
	if _, err = str("$schema"); err != nil {
		return nil, err
	}
	if _, err = str("$id"); err != nil {
		return nil, err
	}
	if roles, ok := doc["x-roles"]; ok {
		list, ok := roles.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: x-roles must be a list of names", key)
		}
		for _, r := range list {
			s, ok := r.(string)
			if !ok || !partName.MatchString(s) {
				return nil, fmt.Errorf("%s: x-roles must be a list of names", key)
			}
			c.Roles = append(c.Roles, s)
		}
	}
	defs, _ := doc["$defs"].(map[string]any)
	if doc["$defs"] != nil && defs == nil {
		return nil, fmt.Errorf("%s: $defs must be an object", key)
	}
	for _, name := range sortedKeys(defs) {
		part, ptr := name, "/$defs/"+escape(name)
		var target **Schema
		var named map[string]*Schema
		var sub string
		switch {
		case part == "params":
			target = &c.Params
		case part == "config":
			target = &c.Config
		case strings.HasPrefix(part, "event."):
			named, sub = c.Events, strings.TrimPrefix(part, "event.")
		case strings.HasPrefix(part, "command."):
			named, sub = c.Commands, strings.TrimPrefix(part, "command.")
		default:
			return nil, fmt.Errorf("%s: $defs/%s: parts are params, config, event.<name> and command.<name>", key, name)
		}
		if named != nil && !partName.MatchString(sub) {
			return nil, fmt.Errorf("%s: $defs/%s: names are lowercase letters, digits and _", key, name)
		}
		s, err := compile(defs[name], ptr)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if noData(s) {
			s = nil
		}
		if named != nil {
			named[sub] = s
		} else {
			*target = s
		}
	}
	return c, nil
}

// noData: a part without any constraint ({"description": "no data"}) – the event or command has
// no d.
func noData(s *Schema) bool {
	return len(s.types) == 0 && s.properties == nil && s.enum == nil && !s.hasConst && s.items == nil &&
		s.addl == nil && s.addlBool == nil && len(s.required) == 0
}

// ValidatePart checks a payload against one part ("params", "config", "event.<name>",
// "command.<name>"). A part the capability doesn't have is an error; a part without data
// accepts anything but a non-empty object warns.
func (c *Capability) ValidatePart(part string, raw []byte) ([]string, error) {
	var s *Schema
	var ok bool
	switch {
	case part == "params":
		s, ok = c.Params, c.Params != nil
	case part == "config":
		s, ok = c.Config, c.Config != nil
	case strings.HasPrefix(part, "event."):
		s, ok = c.Events[strings.TrimPrefix(part, "event.")]
	case strings.HasPrefix(part, "command."):
		s, ok = c.Commands[strings.TrimPrefix(part, "command.")]
	}
	if !ok {
		if part == "params" || part == "config" {
			if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
				return nil, nil
			}
			return []string{fmt.Sprintf("%s takes no %s", c.Key, part)}, nil
		}
		return nil, fmt.Errorf("%s has no %s", c.Key, strings.Replace(part, ".", " ", 1))
	}
	if s == nil || len(raw) == 0 {
		if len(raw) > 0 && string(raw) != "null" && string(raw) != "{}" {
			return []string{fmt.Sprintf("%s carries no data", strings.Replace(part, ".", " ", 1))}, nil
		}
		return nil, nil
	}
	return s.Validate(raw)
}

// EventNames and CommandNames are sorted.
func (c *Capability) EventNames() []string   { return sortedKeys(c.Events) }
func (c *Capability) CommandNames() []string { return sortedKeys(c.Commands) }
