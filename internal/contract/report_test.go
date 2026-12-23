package contract

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// encode runs the inputs through the package and returns the JSON report.
func encode(t *testing.T, command Command, env, schema string) string {
	t.Helper()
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
	data, err := EncodeReport(command, c, append(diags, d...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The two documents below freeze report format 1 byte for byte. Changing them
// means changing the format: see docs/report-format.md before doing so.
const reportOK = `{
  "format_version": 1,
  "command": "lint",
  "status": "ok",
  "key_count": 2,
  "keys": [
    {
      "name": "A",
      "requirement": "optional",
      "type": "url",
      "has_default": false
    },
    {
      "name": "B",
      "requirement": "required",
      "type": "int",
      "has_default": true
    }
  ],
  "finding_count": 0,
  "findings": []
}
`

const reportFindings = `{
  "format_version": 1,
  "command": "generate",
  "status": "findings",
  "key_count": 0,
  "keys": [],
  "finding_count": 3,
  "findings": [
    {
      "source": "env",
      "line": 1,
      "code": "undocumented-key",
      "key": "B",
      "message": "key has no declared metadata"
    },
    {
      "source": "env",
      "line": 2,
      "code": "invalid-name",
      "key": "",
      "message": "name must match [A-Z][A-Z0-9_]* and be at most 128 bytes"
    },
    {
      "source": "env",
      "line": 4,
      "code": "unknown-type",
      "key": "A",
      "message": "declared type is not supported"
    }
  ]
}
`

func TestReportFormatV1(t *testing.T) {
	got := encode(t, CommandLint, "# @required @type=int\nB=synthetic-canary\n# @optional @type=url\nA=\n", "")
	if got != reportOK {
		t.Errorf("report without findings:\n%s\nwant:\n%s", got, reportOK)
	}
	got = encode(t, CommandGenerate, "B=1\nsynthetic-canary=2\n# @required @type=synthetic-canary\nA=<&>\n", "")
	if got != reportFindings {
		t.Errorf("report with findings:\n%s\nwant:\n%s", got, reportFindings)
	}
}

func TestReportCommands(t *testing.T) {
	for command, want := range map[Command]string{
		CommandLint: "lint", CommandGenerate: "generate", CommandVerify: "verify",
	} {
		data, err := EncodeReport(command, Contract{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var decoded struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil || decoded.Command != want {
			t.Errorf("command %d is reported as %q, want %q (%v)", command, decoded.Command, want, err)
		}
	}
}

func TestReportIsIndependentOfInputOrder(t *testing.T) {
	name := func(s string) Name {
		n, ok := ParseName(s)
		if !ok {
			t.Fatalf("invalid test name %q", s)
		}
		return n
	}
	diags := []Diagnostic{
		{Source: SourceDocs, Line: 9, Code: CodeStaleDocs, Key: name("B")},
		{Source: SourceDocs, Code: CodeMissingDocs, Key: name("B")},
		{Source: SourceDocs, Code: CodeMissingDocs, Key: name("A")},
		{Source: SourceSchema, Line: 3, Code: CodeUnknownType, Key: name("A")},
		{Source: SourceSchema, Line: 3, Code: CodeSchemaField},
		{Source: SourceEnv, Line: 12, Code: CodeDuplicateKey, Key: name("A")},
		{Source: SourceEnv, Line: 2, Code: CodeMissingType, Key: name("C")},
		{Source: SourceEnv, Line: 2, Code: CodeMissingRequirement, Key: name("C")},
		{Source: SourceEnv, Code: CodeMissingKey, Key: name("D")},
	}
	want, err := EncodeReport(CommandVerify, Contract{}, diags)
	if err != nil {
		t.Fatal(err)
	}

	// The order of the "source:line: code: KEY" prefixes is part of format 1.
	var decoded struct {
		Findings []struct {
			Source string `json:"source"`
			Line   int    `json:"line"`
			Code   string `json:"code"`
			Key    string `json:"key"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(want, &decoded); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, f := range decoded.Findings {
		order = append(order, f.Source+" "+f.Code+" "+f.Key)
	}
	wantOrder := []string{
		"env missing-key D",
		"env missing-requirement C",
		"env missing-type C",
		"env duplicate-key A",
		"schema schema-field ",
		"schema unknown-type A",
		"docs missing-docs A",
		"docs missing-docs B",
		"docs stale-docs B",
	}
	if !slices.Equal(order, wantOrder) {
		t.Fatalf("findings are ordered\n%s\nwant\n%s", strings.Join(order, "\n"), strings.Join(wantOrder, "\n"))
	}

	// Every rotation and its reverse must give the same bytes.
	for shift := range diags {
		rotated := append(slices.Clone(diags[shift:]), diags[:shift]...)
		for pass := 0; pass < 2; pass++ {
			input := slices.Clone(rotated)
			got, err := EncodeReport(CommandVerify, Contract{}, rotated)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Fatalf("report depends on input order (shift %d):\n%s", shift, got)
			}
			if !slices.Equal(rotated, input) {
				t.Fatal("EncodeReport modified its argument")
			}
			slices.Reverse(rotated)
		}
	}
}

func TestReportKeysAreSortedByName(t *testing.T) {
	blocks := []string{
		"# @required @type=url\nB_URL=synthetic-canary\n",
		"# @optional @type=int\nA_COUNT=\n",
		"# @optional @type=bool\nC_FLAG=synthetic-canary\n",
	}
	forward := encode(t, CommandLint, strings.Join(blocks, ""), "")
	slices.Reverse(blocks)
	if forward != encode(t, CommandLint, strings.Join(blocks, ""), "") {
		t.Fatal("report depends on declaration order")
	}
	a, b, c := strings.Index(forward, "A_COUNT"), strings.Index(forward, "B_URL"), strings.Index(forward, "C_FLAG")
	if a < 0 || a > b || b > c {
		t.Fatalf("keys are not sorted:\n%s", forward)
	}
}

// TestReportNeverContainsInputText feeds the canary through every place where
// input text is read, and checks that only fixed text and key names come out.
func TestReportNeverContainsInputText(t *testing.T) {
	tests := []struct {
		name   string
		env    string
		schema string
	}{
		{"values", "# @required @type=url\nA=synthetic-canary\n# @optional @type=string\nB=\"synthetic-canary\" # synthetic-canary\n", ""},
		{"prose comment", "# synthetic-canary\n# @required @type=url\nA=\n", ""},
		{"annotation", "# @synthetic-canary @type=synthetic-canary\nA=synthetic-canary\n", ""},
		{"invalid name", "synthetic-canary=synthetic-canary\n", ""},
		{"line without equals", "synthetic-canary\n", ""},
		{"open quote", "A='synthetic-canary\nSYNTHETIC_CANARY=1\n", ""},
		{"schema type", "", schemaOf(`{"name": "A", "required": true, "type": "synthetic-canary"}`)},
		{"schema name", "", schemaOf(`{"name": "synthetic-canary", "required": true, "type": "int"}`)},
		{"schema field", "", schemaOf(`{"name": "A", "required": true, "type": "int", "synthetic-canary": "synthetic-canary"}`)},
		{"schema value field", "", schemaOf(`{"name": "A", "required": true, "type": "int", "default": ["synthetic-canary"]}`)},
		{"schema syntax", "", `{"version": synthetic-canary}`},
		{"schema shape", "", `["synthetic-canary"]`},
		{"both", "A=synthetic-canary\nB=synthetic-canary\n", schemaOf(`{"name": "A", "required": true, "type": "synthetic-canary"}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, command := range []Command{CommandLint, CommandGenerate, CommandVerify} {
				got := encode(t, command, tt.env, tt.schema)
				if strings.Contains(strings.ToLower(got), canary) {
					t.Fatalf("report reveals input text:\n%s", got)
				}
				if !json.Valid([]byte(got)) {
					t.Fatalf("report is not valid JSON:\n%s", got)
				}
			}
		})
	}

	c, findings := evaluate("# @required @type=int\nA=1\n", "")
	expect(t, findings)
	data, err := EncodeReport(CommandVerify, c, VerifyDocs(c, []byte(Render(c)+"| `OLD` | synthetic-canary |\nsynthetic-canary\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); strings.Contains(got, canary) || !strings.Contains(got, `"code": "stale-docs"`) {
		t.Fatalf("report on documentation:\n%s", got)
	}
}

// TestUnregisteredCodeIsNotPrinted covers a Code built from arbitrary text,
// which the type system does not prevent.
func TestUnregisteredCodeIsNotPrinted(t *testing.T) {
	d := Diagnostic{Source: SourceEnv, Line: 1, Code: Code(canary)}
	if got := d.String(); got != "env:1: internal-error: "+messages[CodeInternal] {
		t.Errorf("String() = %q", got)
	}
	data, err := EncodeReport(CommandLint, Contract{}, []Diagnostic{d})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); strings.Contains(got, canary) || !strings.Contains(got, `"code": "internal-error"`) {
		t.Errorf("report:\n%s", got)
	}
}

// TestCodesAreStable lists every code of report format 1. A code may be added
// here, but removing or renaming one breaks consumers and needs a new format
// version.
func TestCodesAreStable(t *testing.T) {
	stable := []Code{
		"docs-drift",
		"docs-not-generated",
		"docs-outdated",
		"duplicate-docs",
		"duplicate-key",
		"internal-error",
		"invalid-annotation",
		"invalid-encoding",
		"invalid-name",
		"malformed-line",
		"metadata-mismatch",
		"missing-docs",
		"missing-key",
		"missing-requirement",
		"missing-type",
		"no-keys",
		"orphan-annotation",
		"schema-field",
		"schema-shape",
		"schema-syntax",
		"stale-docs",
		"undeclared-key",
		"undocumented-key",
		"unknown-type",
		"unterminated-value",
	}
	for _, code := range stable {
		if messages[code] == "" {
			t.Errorf("code %s was removed or has no message", code)
		}
	}
	shape := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	for code, message := range messages {
		if !shape.MatchString(string(code)) {
			t.Errorf("code %q is not lower-case words joined by hyphens", code)
		}
		if !slices.Contains(stable, code) {
			t.Errorf("code %s is not listed in this test and docs/report-format.md", code)
		}
		if message == "" || strings.ContainsAny(message, "\n\"\\") || strings.Contains(strings.ToLower(message), canary) {
			t.Errorf("code %s has an unsuitable message", code)
		}
	}
}

// TestTypesCannotHoldValues pins the fields of every type that reaches an
// output. Adding a field, in particular a string, must be a deliberate change
// to this test.
func TestTypesCannotHoldValues(t *testing.T) {
	tests := []struct {
		value any
		want  []string
	}{
		{Key{}, []string{"Name contract.Name", "Requirement contract.Requirement", "Type contract.Type", "HasDefault bool", "Line int"}},
		{Contract{}, []string{"Keys []contract.Key", "Truncated bool"}},
		{Diagnostic{}, []string{"Source contract.Source", "Line int", "Code contract.Code", "Key contract.Name"}},
		{report{}, []string{"FormatVersion int", "Command string", "Status string", "KeyCount int", "Keys []contract.reportKey", "FindingCount int", "Findings []contract.reportFinding"}},
		{reportKey{}, []string{"Name string", "Requirement string", "Type string", "HasDefault bool"}},
		{reportFinding{}, []string{"Source string", "Line int", "Code string", "Key string", "Message string"}},
		{Change{}, []string{"Key contract.Name", "Kind contract.ChangeKind", "Breaking bool", "Base contract.Key", "Head contract.Key"}},
		{Comparison{}, []string{"BaseKeys int", "HeadKeys int", "Changes []contract.Change", "Findings []contract.Diagnostic"}},
		{comparison{}, []string{"FormatVersion int", "Command string", "Compatibility string", "BaseKeyCount int", "HeadKeyCount int", "ChangeCount int", "BreakingCount int", "Changes []contract.comparisonChange", "FindingCount int", "Findings []contract.reportFinding"}},
		{comparisonChange{}, []string{"Key string", "Code string", "Compatibility string", "Base *contract.comparisonKey", "Head *contract.comparisonKey", "Message string"}},
		{comparisonKey{}, []string{"Requirement string", "Type string", "HasDefault bool"}},
	}
	for _, tt := range tests {
		typ := reflect.TypeOf(tt.value)
		var got []string
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			got = append(got, field.Name+" "+field.Type.String())
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s has fields %q, want %q", typ, got, tt.want)
		}
	}
}

// TestDeclaredMetadataIsFromFixedSets checks the two string types that are
// printed as they are: neither can carry text from the input.
func TestDeclaredMetadataIsFromFixedSets(t *testing.T) {
	if got := parseType(canary); got != TypeUnknown {
		t.Errorf("parseType kept its input: %q", got)
	}
	inputs := []string{
		"# @required @type=synthetic-canary\nA=1\n# @synthetic-canary\nB=2\n# @optional @type=int\nC=3\nD=4\n",
	}
	for _, input := range inputs {
		c, _ := ParseEnvExample([]byte(input))
		for _, k := range c.Keys {
			if k.Requirement != "" && k.Requirement != Required && k.Requirement != Optional {
				t.Errorf("%s has requirement %q", k.Name, k.Requirement)
			}
			if k.Type != "" && k.Type != TypeUnknown && !slices.Contains(supportedTypes, k.Type) {
				t.Errorf("%s has type %q", k.Name, k.Type)
			}
		}
	}
}
