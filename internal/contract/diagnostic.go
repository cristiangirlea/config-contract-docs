package contract

import (
	"fmt"
	"slices"
	"strings"
)

// Source identifies which input a diagnostic refers to.
type Source int

const (
	SourceEnv Source = iota
	SourceSchema
	SourceDocs
	// SourceBase and SourceHead are the two schemas of a comparison.
	SourceBase
	SourceHead
)

func (s Source) String() string {
	switch s {
	case SourceEnv:
		return "env"
	case SourceSchema:
		return "schema"
	case SourceBase:
		return "base"
	case SourceHead:
		return "head"
	default:
		return "docs"
	}
}

// Code is a stable diagnostic identifier.
type Code string

const (
	CodeDocsDrift          Code = "docs-drift"
	CodeDocsNotGenerated   Code = "docs-not-generated"
	CodeDocsOutdated       Code = "docs-outdated"
	CodeDuplicateDocs      Code = "duplicate-docs"
	CodeDuplicateKey       Code = "duplicate-key"
	CodeInternal           Code = "internal-error"
	CodeInvalidAnnotation  Code = "invalid-annotation"
	CodeInvalidEncoding    Code = "invalid-encoding"
	CodeInvalidName        Code = "invalid-name"
	CodeMalformedLine      Code = "malformed-line"
	CodeMetadataMismatch   Code = "metadata-mismatch"
	CodeMissingDocs        Code = "missing-docs"
	CodeMissingKey         Code = "missing-key"
	CodeMissingRequirement Code = "missing-requirement"
	CodeMissingType        Code = "missing-type"
	CodeNoKeys             Code = "no-keys"
	CodeOrphanAnnotation   Code = "orphan-annotation"
	CodeSchemaField        Code = "schema-field"
	CodeSchemaShape        Code = "schema-shape"
	CodeSchemaSyntax       Code = "schema-syntax"
	CodeStaleDocs          Code = "stale-docs"
	CodeUndeclaredKey      Code = "undeclared-key"
	CodeUndocumentedKey    Code = "undocumented-key"
	CodeUnknownType        Code = "unknown-type"
	CodeUnterminatedValue  Code = "unterminated-value"
)

var messages = map[Code]string{
	CodeDocsDrift:          "documented metadata differs from the contract",
	CodeDocsNotGenerated:   "file does not start with the config-contract-docs header",
	CodeDocsOutdated:       "documentation differs from generated output",
	CodeDuplicateDocs:      "key is documented more than once",
	CodeDuplicateKey:       "key is declared more than once",
	CodeInternal:           "unregistered diagnostic code; please report this as a bug",
	CodeInvalidAnnotation:  "annotation is unknown, repeated or conflicting",
	CodeInvalidEncoding:    "file is not valid UTF-8 text",
	CodeInvalidName:        "name must match [A-Z][A-Z0-9_]* and be at most 128 bytes",
	CodeMalformedLine:      "expected KEY=, a comment or a blank line; parsing stopped",
	CodeMetadataMismatch:   "annotations disagree with the schema",
	CodeMissingDocs:        "key is not covered by the documentation",
	CodeMissingKey:         "required schema key is absent from .env.example",
	CodeMissingRequirement: "key does not declare required or optional",
	CodeMissingType:        "key does not declare a type",
	CodeNoKeys:             "no valid keys are declared",
	CodeOrphanAnnotation:   "annotation is not directly above a key",
	CodeSchemaField:        "schema field is unknown or repeated",
	CodeSchemaShape:        "schema does not have the documented structure; parsing stopped",
	CodeSchemaSyntax:       "schema is not valid JSON",
	CodeStaleDocs:          "documented key is no longer declared",
	CodeUndeclaredKey:      "key is not declared in the schema",
	CodeUndocumentedKey:    "key has no declared metadata",
	CodeUnknownType:        "declared type is not supported",
	CodeUnterminatedValue:  "value is malformed or spans lines; parsing stopped",
}

// Diagnostic is one finding. It has no free-text field, so input text other
// than a validated key name cannot reach the output through it.
type Diagnostic struct {
	Source Source
	Line   int // 0 when no single line applies
	Code   Code
	Key    Name // zero when no valid name applies
}

// registered returns the code if it is one of the constants above, and
// CodeInternal otherwise. Code is a string type, so this keeps text that was
// converted to a Code by mistake out of every output.
func (c Code) registered() Code {
	if _, ok := messages[c]; ok {
		return c
	}
	return CodeInternal
}

func (d Diagnostic) String() string {
	code := d.Code.registered()
	var b strings.Builder
	b.WriteString(d.Source.String())
	if d.Line > 0 {
		fmt.Fprintf(&b, ":%d", d.Line)
	}
	fmt.Fprintf(&b, ": %s: ", code)
	if d.Key != (Name{}) {
		fmt.Fprintf(&b, "%s: ", d.Key)
	}
	b.WriteString(messages[code])
	return b.String()
}

// SortDiagnostics orders findings by source, line, code and key.
func SortDiagnostics(ds []Diagnostic) {
	slices.SortStableFunc(ds, func(a, b Diagnostic) int {
		if a.Source != b.Source {
			return int(a.Source) - int(b.Source)
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if c := strings.Compare(string(a.Code), string(b.Code)); c != 0 {
			return c
		}
		return strings.Compare(a.Key.text, b.Key.text)
	})
}
