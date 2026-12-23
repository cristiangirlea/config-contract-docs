package contract

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Declared metadata of one synthetic key, for use with keyOf.
const (
	reqInt    = `"required": true, "type": "int"`
	reqIntDef = `"required": true, "type": "int", "has_default": true`
	optInt    = `"required": false, "type": "int"`
	optIntDef = `"required": false, "type": "int", "has_default": true`
)

func keyOf(name, metadata string) string {
	return `{"name": "` + name + `", ` + metadata + `}`
}

func changeLines(c Comparison) []string {
	var lines []string
	for _, change := range c.Changes {
		lines = append(lines, change.String())
	}
	return lines
}

func encodeComparison(t *testing.T, base, head string) string {
	t.Helper()
	data, err := EncodeComparison(CompareSchemas([]byte(base), []byte(head)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestCompareSchemas pins the compatibility rule of every change: a change is
// breaking when a configuration that satisfies base can fail to satisfy head.
func TestCompareSchemas(t *testing.T) {
	tests := []struct {
		name string
		base string
		head string
		want []string
	}{
		{"same metadata", keyOf("A", reqInt), keyOf("A", reqInt), nil},
		{"omitted default flag means no default", keyOf("A", optInt), keyOf("A", `"required": false, "type": "int", "has_default": false`), nil},
		{"optional becomes required", keyOf("A", optInt), keyOf("A", reqInt),
			[]string{"A: requirement-changed: breaking: requirement changed from optional to required"}},
		{"required becomes optional", keyOf("A", reqInt), keyOf("A", optInt),
			[]string{"A: requirement-changed: compatible: requirement changed from required to optional"}},
		{"becomes required with a default", keyOf("A", optInt), keyOf("A", reqIntDef), []string{
			"A: default-added: compatible: a default is now declared",
			"A: requirement-changed: compatible: requirement changed from optional to required",
		}},
		{"becomes required and loses its default", keyOf("A", optIntDef), keyOf("A", reqInt), []string{
			"A: default-removed: breaking: a default is no longer declared",
			"A: requirement-changed: breaking: requirement changed from optional to required",
		}},
		{"required key loses its default", keyOf("A", reqIntDef), keyOf("A", reqInt),
			[]string{"A: default-removed: breaking: a default is no longer declared"}},
		{"optional key loses its default", keyOf("A", optIntDef), keyOf("A", optInt),
			[]string{"A: default-removed: compatible: a default is no longer declared"}},
		{"becomes optional and loses its default", keyOf("A", reqIntDef), keyOf("A", optInt), []string{
			"A: default-removed: compatible: a default is no longer declared",
			"A: requirement-changed: compatible: requirement changed from required to optional",
		}},
		{"required key gains a default", keyOf("A", reqInt), keyOf("A", reqIntDef),
			[]string{"A: default-added: compatible: a default is now declared"}},
		{"type widens to string", keyOf("A", reqInt), keyOf("A", `"required": true, "type": "string"`),
			[]string{"A: type-changed: compatible: type changed from int to string"}},
		{"type narrows from string", keyOf("A", `"required": true, "type": "string"`), keyOf("A", reqInt),
			[]string{"A: type-changed: breaking: type changed from string to int"}},
		{"type changes between other types", keyOf("A", reqInt), keyOf("A", `"required": true, "type": "float"`),
			[]string{"A: type-changed: breaking: type changed from int to float"}},
		{"optional key removed", keyOf("A", reqInt) + "," + keyOf("B", optIntDef), keyOf("A", reqInt),
			[]string{"B: key-removed: breaking: key is declared only in base"}},
		{"optional key added", keyOf("A", reqInt), keyOf("A", reqInt) + "," + keyOf("B", optInt),
			[]string{"B: key-added: compatible: key is declared only in head"}},
		{"required key added", keyOf("A", reqInt), keyOf("A", reqInt) + "," + keyOf("B", reqInt),
			[]string{"B: key-added: breaking: key is declared only in head"}},
		{"required key added with a default", keyOf("A", reqInt), keyOf("A", reqInt) + "," + keyOf("B", reqIntDef),
			[]string{"B: key-added: compatible: key is declared only in head"}},
		{"key renamed", keyOf("B", reqInt), keyOf("A", reqInt), []string{
			"A: key-added: breaking: key is declared only in head",
			"B: key-removed: breaking: key is declared only in base",
		}},
		{"every field of one key", keyOf("A", optIntDef), keyOf("A", `"required": true, "type": "float"`), []string{
			"A: default-removed: breaking: a default is no longer declared",
			"A: requirement-changed: breaking: requirement changed from optional to required",
			"A: type-changed: breaking: type changed from int to float",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := CompareSchemas([]byte(schemaOf(tt.base)), []byte(schemaOf(tt.head)))
			if len(c.Findings) > 0 {
				t.Fatalf("findings: %v", c.Findings)
			}
			got := changeLines(c)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}

			want := Identical
			for _, line := range tt.want {
				if strings.Contains(line, ": breaking: ") {
					want = Breaking
				} else if want == Identical {
					want = Compatible
				}
			}
			if verdict := c.Compatibility(); verdict != want {
				t.Errorf("compatibility is %s, want %s", verdict, want)
			}
		})
	}
}

// The two documents below freeze comparison format 1 byte for byte. Changing
// them means changing the format: see docs/compare-format.md before doing so.
const comparisonChanges = `{
  "format_version": 1,
  "command": "compare",
  "compatibility": "breaking",
  "base_key_count": 2,
  "head_key_count": 2,
  "change_count": 3,
  "breaking_count": 2,
  "changes": [
    {
      "key": "A",
      "code": "requirement-changed",
      "compatibility": "compatible",
      "base": {
        "requirement": "required",
        "type": "int",
        "has_default": false
      },
      "head": {
        "requirement": "optional",
        "type": "int",
        "has_default": false
      },
      "message": "requirement changed"
    },
    {
      "key": "B",
      "code": "key-removed",
      "compatibility": "breaking",
      "base": {
        "requirement": "optional",
        "type": "url",
        "has_default": true
      },
      "head": null,
      "message": "key is declared only in base"
    },
    {
      "key": "C",
      "code": "key-added",
      "compatibility": "breaking",
      "base": null,
      "head": {
        "requirement": "required",
        "type": "string",
        "has_default": false
      },
      "message": "key is declared only in head"
    }
  ],
  "finding_count": 0,
  "findings": []
}
`

const comparisonFindings = `{
  "format_version": 1,
  "command": "compare",
  "compatibility": "unknown",
  "base_key_count": 0,
  "head_key_count": 0,
  "change_count": 0,
  "breaking_count": 0,
  "changes": [],
  "finding_count": 2,
  "findings": [
    {
      "source": "base",
      "line": 1,
      "code": "unknown-type",
      "key": "A",
      "message": "declared type is not supported"
    },
    {
      "source": "head",
      "line": 1,
      "code": "schema-shape",
      "key": "",
      "message": "schema does not have the documented structure; parsing stopped"
    }
  ]
}
`

func TestComparisonFormatV1(t *testing.T) {
	base := schemaOf(keyOf("B", `"required": false, "type": "url", "has_default": true`) + "," + keyOf("A", reqInt))
	head := schemaOf(keyOf("C", `"required": true, "type": "string"`) + "," + keyOf("A", optInt))
	if got := encodeComparison(t, base, head); got != comparisonChanges {
		t.Errorf("comparison with changes:\n%s\nwant:\n%s", got, comparisonChanges)
	}
	base = schemaOf(keyOf("A", `"required": true, "type": "synthetic-canary"`))
	if got := encodeComparison(t, base, `["synthetic-canary"]`); got != comparisonFindings {
		t.Errorf("comparison with findings:\n%s\nwant:\n%s", got, comparisonFindings)
	}
}

func TestComparisonIsIndependentOfDeclarationOrder(t *testing.T) {
	base := []string{keyOf("A", reqInt), keyOf("B", optIntDef), keyOf("C", optInt), keyOf("D", reqIntDef)}
	head := []string{keyOf("A", optInt), keyOf("C", `"required": true, "type": "url"`), keyOf("D", reqInt), keyOf("E", reqInt)}
	want := encodeComparison(t, schemaOf(strings.Join(base, ",")), schemaOf(strings.Join(head, ",")))
	if strings.Count(want, `"code"`) != 6 {
		t.Fatalf("expected six changes:\n%s", want)
	}
	for shift := range base {
		b := append(slices.Clone(base[shift:]), base[:shift]...)
		h := append(slices.Clone(head[shift:]), head[:shift]...)
		for pass := 0; pass < 2; pass++ {
			if got := encodeComparison(t, schemaOf(strings.Join(b, ",")), schemaOf(strings.Join(h, ","))); got != want {
				t.Fatalf("comparison depends on declaration order (shift %d):\n%s", shift, got)
			}
			slices.Reverse(b)
			slices.Reverse(h)
		}
	}
}

// TestCompareRefusesSchemasWithFindings checks that nothing is compared unless
// both schemas pass the checks that lint applies to one schema.
func TestCompareRefusesSchemasWithFindings(t *testing.T) {
	valid := schemaOf(keyOf("A", reqInt))
	tests := []struct {
		name string
		base string
		head string
		want []string
	}{
		{"unknown type in base", schemaOf(keyOf("A", `"required": true, "type": "synthetic-canary"`)), valid, []string{"base:1: unknown-type: A"}},
		{"value field in head", valid, schemaOf(keyOf("A", reqInt+`, "default": "synthetic-canary"`)), []string{"head:1: schema-field"}},
		{"undocumented key", valid, schemaOf(`{"name": "A"}`), []string{"head:1: undocumented-key: A"}},
		{"missing requirement", schemaOf(`{"name": "A", "type": "int"}`), valid, []string{"base:1: missing-requirement: A"}},
		{"duplicate key", valid, schemaOf(keyOf("A", reqInt) + ",\n" + keyOf("A", optInt)), []string{"head:2: duplicate-key: A"}},
		{"no keys", schemaOf(""), valid, []string{"base: no-keys"}},
		{"syntax error", valid, "{\n\"version\": synthetic-canary}", []string{"head:2: schema-syntax"}},
		{"invalid encoding", "\xff", valid, []string{"base: invalid-encoding"}},
		{"both sides, base first", `"synthetic-canary"`, schemaOf(keyOf("A", reqInt) + `, {"name": "synthetic-canary"}`), []string{"base:1: schema-shape", "head:1: invalid-name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := CompareSchemas([]byte(tt.base), []byte(tt.head))
			var got []string
			for _, d := range c.Findings {
				got = append(got, d.String())
			}
			expect(t, got, tt.want...)
			if len(c.Changes) != 0 || c.BaseKeys != 0 || c.HeadKeys != 0 || c.Compatibility() != Uncompared {
				t.Errorf("schemas with findings were compared: %+v", c)
			}
			data, err := EncodeComparison(c)
			if err != nil {
				t.Fatal(err)
			}
			if text := string(data); strings.Contains(strings.ToLower(text), canary) || !json.Valid(data) ||
				!strings.Contains(text, `"compatibility": "unknown"`) {
				t.Errorf("comparison document:\n%s", text)
			}
		})
	}
}

// TestEncodeComparisonHidesChangesBesideFindings covers a Comparison built by
// hand, which CompareSchemas never returns.
func TestEncodeComparisonHidesChangesBesideFindings(t *testing.T) {
	c := CompareSchemas([]byte(schemaOf(keyOf("A", optInt))), []byte(schemaOf(keyOf("A", reqInt))))
	if len(c.Changes) != 1 {
		t.Fatalf("changes: %v", c.Changes)
	}
	c.Findings = []Diagnostic{{Source: SourceHead, Code: CodeNoKeys}, {Source: SourceBase, Code: CodeNoKeys}}
	input := slices.Clone(c.Findings)
	data, err := EncodeComparison(c)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "requirement-changed") || !strings.Contains(got, `"change_count": 0`) ||
		!strings.Contains(got, `"breaking_count": 0`) || !strings.Contains(got, `"base_key_count": 0`) {
		t.Errorf("comparison lists changes beside findings:\n%s", got)
	}
	if b, h := strings.Index(got, `"source": "base"`), strings.Index(got, `"source": "head"`); b < 0 || b > h {
		t.Errorf("findings are not sorted:\n%s", got)
	}
	if !slices.Equal(c.Findings, input) {
		t.Error("EncodeComparison modified its argument")
	}
}

// TestChangeCodesAreStable lists every change code of comparison format 1. A
// code may be added, but removing or renaming one needs a new format version.
func TestChangeCodesAreStable(t *testing.T) {
	want := []string{
		"default-added", "default-removed", "key-added", "key-removed", "requirement-changed", "type-changed",
	}
	var got []string
	for kind := DefaultAdded; kind <= TypeChanged; kind++ {
		got = append(got, kind.String())
		if message := kind.message(); message == "" || strings.ContainsAny(message, "\n\"\\") {
			t.Errorf("change %s has an unsuitable message", kind)
		}
	}
	// The constants are declared in the order of their codes.
	if !slices.Equal(got, want) || !slices.IsSorted(got) {
		t.Errorf("change codes are %q, want %q", got, want)
	}
	for verdict, text := range map[Compatibility]string{
		Identical: "identical", Compatible: "compatible", Breaking: "breaking", Uncompared: "unknown",
	} {
		if verdict.String() != text {
			t.Errorf("compatibility %d is %q, want %q", verdict, verdict, text)
		}
	}
}
