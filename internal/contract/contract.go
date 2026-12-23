// Package contract models a key-only configuration contract.
//
// No type in this package can hold a configuration value. Parsers reduce each
// value to a single "is one present" bit and then drop it. Diagnostics are
// built only from fixed codes, line numbers and validated key names.
package contract

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxNameLength = 128

// Name is a validated configuration key name. Its field is unexported so that
// other packages can only obtain a non-empty Name through ParseName.
type Name struct {
	text string
}

// ParseName accepts names matching [A-Z][A-Z0-9_]* up to 128 bytes.
func ParseName(s string) (Name, bool) {
	if s == "" || len(s) > maxNameLength {
		return Name{}, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		upper := c >= 'A' && c <= 'Z'
		tail := c == '_' || (c >= '0' && c <= '9')
		if !upper && !(tail && i > 0) {
			return Name{}, false
		}
	}
	// Clone so the name does not keep the source text, values included, alive.
	return Name{text: strings.Clone(s)}, true
}

func (n Name) String() string { return n.text }

// Requirement says whether a key must be configured. Empty means undeclared.
type Requirement string

const (
	Required Requirement = "required"
	Optional Requirement = "optional"
)

// Type is a declared key type. Empty means undeclared.
type Type string

// TypeUnknown marks a declared type outside the supported set. The original
// text is deliberately not kept.
const TypeUnknown Type = "unknown"

var supportedTypes = []Type{
	"bool", "duration", "float", "int", "json", "list", "path", "string", "url",
}

// parseType returns an element of supportedTypes or TypeUnknown, never the input.
func parseType(s string) Type {
	for _, t := range supportedTypes {
		if string(t) == s {
			return t
		}
	}
	return TypeUnknown
}

// Key is the declared metadata of one configuration key.
type Key struct {
	Name        Name
	Requirement Requirement
	Type        Type
	HasDefault  bool
	Line        int
}

// Contract is a set of uniquely named keys in declaration order.
type Contract struct {
	Keys []Key
	// Truncated is set when parsing stopped early, so absent keys prove nothing.
	Truncated bool
}

func (c Contract) index() map[Name]Key {
	m := make(map[Name]Key, len(c.Keys))
	for _, k := range c.Keys {
		m[k.Name] = k
	}
	return m
}

func (c Contract) sortedKeys() []Key {
	keys := slices.Clone(c.Keys)
	slices.SortFunc(keys, func(a, b Key) int {
		return strings.Compare(a.Name.text, b.Name.text)
	})
	return keys
}

// decodeText validates the encoding, strips a UTF-8 BOM and normalizes CRLF.
func decodeText(data []byte) (string, bool) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), true
}
