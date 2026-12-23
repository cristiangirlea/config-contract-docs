package contract

import (
	"slices"
	"strings"
	"testing"
)

const canary = "synthetic-canary"

// evaluate runs the inputs through the package the way the command does; "" means not given.
func evaluate(env, schema string) (Contract, []string) {
	var e, s *Contract
	var diags []Diagnostic
	if env != "" {
		c, d := ParseEnvExample([]byte(env))
		e, diags = &c, append(diags, d...)
	}
	if schema != "" {
		c, d := ParseSchema([]byte(schema))
		s, diags = &c, append(diags, d...)
	}
	c, d := Evaluate(e, s)
	diags = append(diags, d...)
	SortDiagnostics(diags)
	var lines []string
	for _, diag := range diags {
		lines = append(lines, diag.String())
	}
	return c, lines
}

func schemaOf(keys string) string {
	return `{"version": 1, "keys": [` + keys + `]}`
}

// expect compares diagnostics by their "source:line: code: KEY" prefix.
func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	ok := len(got) == len(want)
	for i := 0; ok && i < len(want); i++ {
		ok = strings.HasPrefix(got[i], want[i]+": ")
	}
	if !ok {
		t.Fatalf("diagnostics:\n%s\nwant prefixes:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range got {
		if strings.Contains(strings.ToLower(line), canary) {
			t.Fatalf("diagnostic reveals input text: %s", line)
		}
	}
}

func TestEnvFindings(t *testing.T) {
	const documented = "# @required @type=string\n"
	tests := []struct {
		name string
		env  string
		want []string
	}{
		{"optional documented passes", "# @optional @type=int\nWORKERS=\n", nil},
		{"crlf and bom pass", "\ufeff# @optional @type=int\r\nWORKERS=1\r\n", nil},
		{"duplicate", documented + "A=1\n" + documented + "A=2\n", []string{"env:4: duplicate-key: A"}},
		{"undocumented", "A=1\n", []string{"env:1: undocumented-key: A"}},
		{"missing type", "# @required\nA=1\n", []string{"env:2: missing-type: A"}},
		{"missing requirement", "# @type=int\nA=1\n", []string{"env:2: missing-requirement: A"}},
		{"unknown type", "# @required @type=synthetic-canary\nA=1\n", []string{"env:2: unknown-type: A"}},
		{"conflicting annotation", "# @required @type=int @optional\nA=1\n", []string{"env:1: invalid-annotation"}},
		{"unknown annotation", documented + "# @synthetic-canary\nA=1\n", []string{"env:2: invalid-annotation"}},
		{"orphan annotation", documented + "A=1\n# @optional\n\n", []string{"env:3: orphan-annotation"}},
		{"orphan annotation at end", documented + "A=1\n# @optional", []string{"env:3: orphan-annotation"}},
		{"invalid name", documented + "A=1\nsynthetic-canary=2\n", []string{"env:3: invalid-name"}},
		{"line without equals stops", documented + "A=1\nSYNTHETIC-CANARY\nTAIL=1\n", []string{"env:3: malformed-line"}},
		{"open quote stops", documented + "A='synthetic-canary\nTAIL=1\n", []string{"env:2: unterminated-value: A"}},
		{"continuation stops", documented + "A=synthetic-canary\\\nTAIL=1\n", []string{"env:2: unterminated-value: A"}},
		{"text after quote", documented + `A="x"synthetic-canary`, []string{"env:2: unterminated-value: A"}},
		{"no keys", "# prose\n", []string{"env: no-keys"}},
		{"invalid utf-8", "A=\xff\n", []string{"env: invalid-encoding"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := evaluate(tt.env, "")
			expect(t, got, tt.want...)
		})
	}
}

func TestSchemaFindings(t *testing.T) {
	const a = `{"name": "A", "required": true, "type": "int"}`
	tests := []struct {
		name   string
		schema string
		want   []string
	}{
		{"optional documented passes", schemaOf(`{"name": "A", "required": false, "type": "int"}`), nil},
		{"duplicate", schemaOf(a + ",\n" + a), []string{"schema:2: duplicate-key: A"}},
		{"undocumented", schemaOf(`{"name": "A"}`), []string{"schema:1: undocumented-key: A"}},
		{"unknown type", schemaOf(`{"name": "A", "required": true, "type": "synthetic-canary"}`), []string{"schema:1: unknown-type: A"}},
		{"invalid name", schemaOf(a + `, {"name": "synthetic-canary"}`), []string{"schema:1: invalid-name"}},
		{"value field rejected", schemaOf(`{"name": "A", "required": true, "type": "int", "default": {"x": "synthetic-canary"}}`), []string{"schema:1: schema-field"}},
		{"repeated field", schemaOf(`{"name": "A", "required": true, "type": "int", "type": "url"}`), []string{"schema:1: schema-field"}},
		{"field case matters", schemaOf(`{"name": "A", "required": true, "type": "int", "Has_Default": true}`), []string{"schema:1: schema-field"}},
		{"wrong field type", schemaOf(`{"name": "A", "required": "synthetic-canary"}`), []string{"schema:1: schema-shape"}},
		{"name missing", schemaOf(`{"required": true}`), []string{"schema:1: schema-shape"}},
		{"wrong version", `{"version": 2, "keys": []}`, []string{"schema:1: schema-shape"}},
		{"version missing", `{"keys": [` + a + `]}`, []string{"schema:1: schema-shape"}},
		{"not an object", `"synthetic-canary"`, []string{"schema:1: schema-shape"}},
		{"syntax error", "{\n\"version\": synthetic-canary}", []string{"schema:2: schema-syntax"}},
		{"trailing data", schemaOf(a) + "\n\"synthetic-canary\"", []string{"schema:2: schema-syntax"}},
		{"no keys", schemaOf(""), []string{"schema: no-keys"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := evaluate("", tt.schema)
			expect(t, got, tt.want...)
		})
	}
}

func TestCompareEnvWithSchema(t *testing.T) {
	schema := schemaOf(`{"name": "B", "required": true, "type": "int"},
{"name": "A", "required": true, "type": "int"},
{"name": "C", "required": false, "type": "int"}`)
	tests := []struct {
		name string
		env  string
		want []string
	}{
		{"unannotated keys and absent optional pass", "A=1\nB=\n", nil},
		{"missing required keys", "C=1\n", []string{"env: missing-key: A", "env: missing-key: B"}},
		{"undeclared key", "A=1\nB=1\nD=synthetic-canary\n", []string{"env:3: undeclared-key: D"}},
		{"mismatch", "# @optional\nA=1\n# @type=url\nB=1\n", []string{"env:2: metadata-mismatch: A", "env:4: metadata-mismatch: B"}},
		{"unknown type", "# @type=synthetic-canary\nA=1\nB=1\n", []string{"env:2: unknown-type: A"}},
		{"truncated env does not report missing keys", "A='synthetic-canary\n", []string{"env:1: unterminated-value: A"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := evaluate(tt.env, schema)
			expect(t, got, tt.want...)
		})
	}
}

func TestClassifyValue(t *testing.T) {
	tests := map[string]valueState{
		"":              valueAbsent,
		"  ":            valueAbsent,
		" # comment":    valueAbsent,
		`""`:            valueAbsent,
		`'' # comment`:  valueAbsent,
		"#fff":          valuePresent,
		"x":             valuePresent,
		"a=b":           valuePresent,
		`"a\"b"`:        valuePresent,
		`'a' # comment`: valuePresent,
		`"a\"`:          valueMalformed,
		`"`:             valueMalformed,
		`x\`:            valueMalformed,
	}
	for raw, want := range tests {
		if got := classifyValue(raw); got != want {
			t.Errorf("classifyValue(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestParseName(t *testing.T) {
	for _, s := range []string{"A", "A1", "DATABASE_URL", strings.Repeat("A", 128)} {
		if n, ok := ParseName(s); !ok || n.String() != s {
			t.Errorf("ParseName(%q) rejected a valid name", s)
		}
	}
	for _, s := range []string{"", "1A", "_A", "a", "A-B", "A B", "É", strings.Repeat("A", 129)} {
		if n, ok := ParseName(s); ok || n != (Name{}) {
			t.Errorf("ParseName(%q) accepted an invalid name", s)
		}
	}
}

func TestRenderIsIndependentOfDeclarationOrder(t *testing.T) {
	blocks := []string{
		"# @required @type=url\nB_URL=synthetic-canary\n",
		"# @optional @type=int\nA_COUNT=\n",
		"# @optional @type=bool\nC_FLAG=synthetic-canary\n",
	}
	forward, findings := evaluate(strings.Join(blocks, ""), "")
	expect(t, findings)
	slices.Reverse(blocks)
	backward, findings := evaluate(strings.Join(blocks, ""), "")
	expect(t, findings)

	got := Render(forward)
	if got != Render(backward) {
		t.Fatal("output depends on declaration order")
	}
	if strings.Contains(got, canary) {
		t.Fatal("documentation reveals a value")
	}
	a, b, c := strings.Index(got, "A_COUNT"), strings.Index(got, "B_URL"), strings.Index(got, "C_FLAG")
	if a < 0 || a > b || b > c {
		t.Fatalf("keys are not sorted:\n%s", got)
	}
}

func TestVerifyDocs(t *testing.T) {
	c, findings := evaluate("# @required @type=int\nA=1\n# @optional @type=int\nB=\n", "")
	expect(t, findings)
	docs := Render(c)
	tests := []struct {
		name string
		docs string
		want []string
	}{
		{"current", docs, nil},
		{"current with crlf", strings.ReplaceAll(docs, "\n", "\r\n"), nil},
		{"missing and stale", strings.Replace(docs, "`B`", "`OLD`", 1), []string{"docs: missing-docs: B", "docs:7: stale-docs: OLD"}},
		{"changed metadata", strings.Replace(docs, "required | int", "optional | int", 1), []string{"docs:6: docs-drift: A"}},
		{"changed default", strings.Replace(docs, "| no |", "| yes |", 1), []string{"docs:7: docs-drift: B"}},
		{"duplicate row", docs + "| `B` | optional | int | no |\n", []string{"docs:8: duplicate-docs: B"}},
		{"drift and duplicate", strings.Replace(docs, "required | int", "optional | int", 1) + "| `A` | required | int | yes |\n", []string{"docs:6: docs-drift: A", "docs:8: duplicate-docs: A"}},
		{"trailing text", docs + "synthetic-canary\n", []string{"docs:8: docs-outdated"}},
		{"malformed row", docs + "| `synthetic-canary` |\n", []string{"docs:8: docs-outdated"}},
		{"missing final line ending", strings.TrimSuffix(docs, "\n"), []string{"docs:7: docs-outdated"}},
		{"changed title", strings.Replace(docs, "# Configuration contract", "# synthetic-canary", 1), []string{"docs:2: docs-outdated"}},
		{"not generated", "# synthetic-canary\n", []string{"docs: docs-not-generated"}},
		{"invalid utf-8", "\xff", []string{"docs: invalid-encoding"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diags := VerifyDocs(c, []byte(tt.docs))
			SortDiagnostics(diags)
			var got []string
			for _, d := range diags {
				got = append(got, d.String())
			}
			expect(t, got, tt.want...)
		})
	}
}
