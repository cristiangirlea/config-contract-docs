package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	validEnv    = "../../testdata/valid/.env.example"
	validSchema = "../../testdata/valid/app.contract.json"
	validDocs   = "../../testdata/valid/CONFIG.md"
	brokenEnv   = "../../testdata/broken/.env.example"
	staleDocs   = "../../testdata/broken/stale.md"
	driftDocs   = "../../testdata/broken/drift.md"
	reports     = "../../testdata/reports/"

	compareBase     = "../../testdata/compare/base.contract.json"
	compareHead     = "../../testdata/compare/head.contract.json"
	compareAdditive = "../../testdata/compare/additive.contract.json"
)

// golden reads a fixture that Git may have checked out with CRLF line endings.
func golden(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// The transcripts below are repeated in README.md.
const brokenTranscript = `env:7: duplicate-key: DATABASE_URL: key is declared more than once
env:10: unknown-type: CACHE_SIZE: declared type is not supported
env:12: undocumented-key: UNDOCUMENTED: key has no declared metadata
env:15: invalid-name: name must match [A-Z][A-Z0-9_]* and be at most 128 bytes
env:18: unterminated-value: UNTERMINATED: value is malformed or spans lines; parsing stopped
failed: 5 finding(s)
`

const staleTranscript = `docs: missing-docs: REQUEST_TIMEOUT: key is not covered by the documentation
docs:9: stale-docs: OLD_SETTING: documented key is no longer declared
failed: 2 finding(s)
`

const driftTranscript = `docs:6: docs-drift: API_TOKEN: documented metadata differs from the contract
docs:9: duplicate-docs: DEBUG: key is documented more than once
failed: 2 finding(s)
`

const compareTranscript = `CACHE_TTL: default-removed: compatible: a default is no longer declared
DATABASE_URL: requirement-changed: compatible: requirement changed from required to optional
DEBUG: default-added: compatible: a default is now declared
LEGACY_MODE: key-removed: breaking: key is declared only in base
PORT: type-changed: compatible: type changed from int to string
REGION: key-added: breaking: key is declared only in head
REQUEST_TIMEOUT: type-changed: breaking: type changed from duration to int
TRACE: key-added: compatible: key is declared only in head
WORKERS: requirement-changed: breaking: requirement changed from optional to required
breaking: 4 of 9 change(s)
`

const additiveTranscript = `DATABASE_URL: default-added: compatible: a default is now declared
TRACE: key-added: compatible: key is declared only in head
compatible: 2 change(s)
`

const wrongNameTranscript = "refused: expected .env.example, *.contract.json or *.md for this option\n"

const realEnvTranscript = "error: env: refused: only a file named exactly .env.example may be read, never a real .env file\n"

const versionTranscript = "config-contract-docs 0.2.0 (report format 1)\n"

func TestRun(t *testing.T) {
	docs := golden(t, validDocs)

	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{"lint env", []string{"lint", "-env", validEnv}, 0, "ok: 4 key(s)\n", ""},
		{"lint schema", []string{"lint", "-schema", validSchema}, 0, "ok: 4 key(s)\n", ""},
		{"lint both", []string{"lint", "-env", validEnv, "-schema", validSchema}, 0, "ok: 4 key(s)\n", ""},
		{"lint broken", []string{"lint", "-env", brokenEnv}, 1, brokenTranscript, ""},
		{"generate from env", []string{"generate", "-env", validEnv}, 0, docs, ""},
		{"generate from schema", []string{"generate", "-schema", validSchema}, 0, docs, ""},
		{"generate broken writes no docs", []string{"generate", "-env", brokenEnv}, 1, "", brokenTranscript},
		{"verify", []string{"verify", "-env", validEnv, "-docs", validDocs}, 0, "ok: 4 key(s)\n", ""},
		{"verify stale", []string{"verify", "-env", validEnv, "-docs", staleDocs}, 1, staleTranscript, ""},
		{"verify drift", []string{"verify", "-env", validEnv, "-docs", driftDocs}, 1, driftTranscript, ""},
		{"verify drift against schema", []string{"verify", "-schema", validSchema, "-docs", driftDocs}, 1, driftTranscript, ""},
		{"explicit text format", []string{"lint", "-env", validEnv, "-format", "text"}, 0, "ok: 4 key(s)\n", ""},
		{"real env refused", []string{"lint", "-env", ".env"}, 2, "", realEnvTranscript},
		{"real env refused as json", []string{"lint", "-env", ".env", "-format", "json"}, 2, "", realEnvTranscript},
		{"compare breaking", []string{"compare", "-base", compareBase, "-head", compareHead}, 1, compareTranscript, ""},
		{"compare compatible", []string{"compare", "-base", compareBase, "-head", compareAdditive}, 0, additiveTranscript, ""},
		{"compare identical", []string{"compare", "-base", compareBase, "-head", compareBase, "-format", "text"}, 0, "identical: 8 key(s)\n", ""},
		{"compare real env refused", []string{"compare", "-base", ".env", "-head", compareHead}, 2, "", "error: base: " + realEnvTranscript[len("error: env: "):]},
		{"compare env example refused", []string{"compare", "-base", compareBase, "-head", validEnv}, 2, "", "error: head: " + wrongNameTranscript},
		{"compare docs refused", []string{"compare", "-base", validDocs, "-head", compareHead, "-format", "json"}, 2, "", "error: base: " + wrongNameTranscript},
		{"compare missing file", []string{"compare", "-base", compareBase, "-head", "../../testdata/compare/absent.contract.json"}, 2, "", "error: head: file does not exist or cannot be read\n"},
		{"compare without head", []string{"compare", "-base", compareBase}, 2, "", usage},
		{"compare without base", []string{"compare", "-head", compareHead}, 2, "", usage},
		{"compare with env flag", []string{"compare", "-base", compareBase, "-head", compareHead, "-env", validEnv}, 2, "", usage},
		{"compare unknown format", []string{"compare", "-base", compareBase, "-head", compareHead, "-format", "synthetic-canary"}, 2, "", usage},
		{"compare positional argument", []string{"compare", "-base", compareBase, "-head", compareHead, "synthetic-canary"}, 2, "", usage},
		{"version", []string{"version"}, 0, versionTranscript, ""},
		{"version flag", []string{"--version"}, 0, versionTranscript, ""},
		{"version with argument", []string{"version", "synthetic-canary"}, 2, "", usage},
		{"unknown format", []string{"lint", "-env", validEnv, "-format", "synthetic-canary"}, 2, "", usage},
		{"empty format", []string{"lint", "-env", validEnv, "-format", ""}, 2, "", usage},
		{"docs flag outside verify", []string{"lint", "-env", validEnv, "-docs", validDocs}, 2, "", usage},
		{"help", []string{"help"}, 0, usage, ""},
		{"no command", nil, 2, "", usage},
		{"unknown command", []string{"synthetic-canary"}, 2, "", usage},
		{"no input", []string{"lint"}, 2, "", usage},
		{"verify without docs", []string{"verify", "-env", validEnv}, 2, "", usage},
		{"positional argument", []string{"lint", "-env", validEnv, "synthetic-canary"}, 2, "", usage},
		{"unknown flag", []string{"lint", "-synthetic-canary"}, 2, "", usage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(tt.args, &stdout, &stderr)
			if code != tt.code || stdout.String() != tt.stdout || stderr.String() != tt.stderr {
				t.Fatalf("code %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tt.code, &stdout, &stderr)
			}
			if strings.Contains(strings.ToLower(stdout.String()+stderr.String()), "synthetic") {
				t.Fatal("output reveals fixture text")
			}
		})
	}
}

// TestRunJSON checks the report against the fixtures in testdata/reports, which
// freeze report format 1 for the command line. JSON goes to stdout for every
// outcome except a usage error or refused input.
func TestRunJSON(t *testing.T) {
	as := func(report, command string) string {
		return strings.Replace(report, `"command": "lint"`, `"command": "`+command+`"`, 1)
	}
	valid := golden(t, reports+"lint-valid.json")
	broken := golden(t, reports+"lint-broken.json")
	drift := golden(t, reports+"verify-drift.json")

	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
	}{
		{"lint env", []string{"lint", "-env", validEnv, "-format", "json"}, 0, valid},
		{"lint schema", []string{"lint", "-schema", validSchema, "-format=json"}, 0, valid},
		{"lint both", []string{"lint", "-format", "json", "-env", validEnv, "-schema", validSchema}, 0, valid},
		{"lint broken", []string{"lint", "-env", brokenEnv, "-format", "json"}, 1, broken},
		{"generate", []string{"generate", "-env", validEnv, "-format", "json"}, 0, as(valid, "generate")},
		{"generate broken", []string{"generate", "-env", brokenEnv, "-format", "json"}, 1, as(broken, "generate")},
		{"verify", []string{"verify", "-env", validEnv, "-docs", validDocs, "-format", "json"}, 0, as(valid, "verify")},
		{"verify broken contract", []string{"verify", "-env", brokenEnv, "-docs", validDocs, "-format", "json"}, 1, as(broken, "verify")},
		{"verify drift", []string{"verify", "-schema", validSchema, "-docs", driftDocs, "-format", "json"}, 1, drift},
		{"compare breaking", []string{"compare", "-base", compareBase, "-head", compareHead, "-format", "json"}, 1, golden(t, reports+"compare-breaking.json")},
		{"compare identical", []string{"compare", "-format=json", "-head", compareBase, "-base", compareBase}, 0, golden(t, reports+"compare-identical.json")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(tt.args, &stdout, &stderr)
			if code != tt.code || stdout.String() != tt.stdout || stderr.String() != "" {
				t.Fatalf("code %d, want %d\nstdout:\n%s\nwant:\n%s\nstderr:\n%s", code, tt.code, &stdout, tt.stdout, &stderr)
			}
			if strings.Contains(strings.ToLower(stdout.String()), "synthetic") {
				t.Fatal("output reveals fixture text")
			}
		})
	}
}

// failingWriter stands for a closed pipe.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

const writeFailureTranscript = "error: cannot write output\n"

// TestRunReportsWriteFailure gives every command that prints to stdout a
// writer that fails. The exit code is 2 in both formats, also where the
// command would otherwise exit 0 or 1.
func TestRunReportsWriteFailure(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"generate text", []string{"generate", "-env", validEnv, "-format", "text"}},
		{"generate json", []string{"generate", "-env", validEnv, "-format", "json"}},
		{"generate broken json", []string{"generate", "-env", brokenEnv, "-format", "json"}},
		{"lint text", []string{"lint", "-env", validEnv}},
		{"lint json", []string{"lint", "-env", validEnv, "-format", "json"}},
		{"lint broken text", []string{"lint", "-env", brokenEnv}},
		{"lint broken json", []string{"lint", "-env", brokenEnv, "-format", "json"}},
		{"verify text", []string{"verify", "-env", validEnv, "-docs", validDocs}},
		{"verify json", []string{"verify", "-env", validEnv, "-docs", validDocs, "-format", "json"}},
		{"verify stale text", []string{"verify", "-env", validEnv, "-docs", staleDocs}},
		{"compare breaking text", []string{"compare", "-base", compareBase, "-head", compareHead}},
		{"compare breaking json", []string{"compare", "-base", compareBase, "-head", compareHead, "-format", "json"}},
		{"compare compatible text", []string{"compare", "-base", compareBase, "-head", compareAdditive}},
		{"compare identical text", []string{"compare", "-base", compareBase, "-head", compareBase}},
		{"version", []string{"version"}},
		{"help", []string{"help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			code := run(tt.args, failingWriter{}, &stderr)
			if code != 2 || stderr.String() != writeFailureTranscript {
				t.Fatalf("code %d, want 2\nstderr:\n%s", code, &stderr)
			}
		})
	}
}

// TestRunWithoutStdoutOutput covers outcomes that print nothing to stdout: a
// stdout that cannot be written is not a failure until it is written to.
func TestRunWithoutStdoutOutput(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"generate broken", []string{"generate", "-env", brokenEnv}, 1, brokenTranscript},
		{"real env refused", []string{"lint", "-env", ".env"}, 2, realEnvTranscript},
		{"no command", nil, 2, usage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			code := run(tt.args, failingWriter{}, &stderr)
			if code != tt.code || stderr.String() != tt.stderr {
				t.Fatalf("code %d, want %d\nstderr:\n%s", code, tt.code, &stderr)
			}
		})
	}
}

// limitedWriter accepts a number of writes and then fails, like a pipe that is
// closed while the output is being written. It counts every call.
type limitedWriter struct {
	accepted strings.Builder
	left     int
	calls    int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.left == 0 {
		return 0, os.ErrClosed
	}
	w.left--
	return w.accepted.Write(p)
}

// TestRunStopsAfterWriteFailure checks output that fails part of the way
// through: the findings that were printed stay, nothing is written after the
// failure, and the exit code is 2 and not the 1 of the findings.
func TestRunStopsAfterWriteFailure(t *testing.T) {
	firstLine := brokenTranscript[:strings.Index(brokenTranscript, "\n")+1]
	stdout := limitedWriter{left: 1}
	var stderr strings.Builder
	code := run([]string{"lint", "-env", brokenEnv}, &stdout, &stderr)
	if code != 2 || stderr.String() != writeFailureTranscript {
		t.Fatalf("code %d, want 2\nstderr:\n%s", code, &stderr)
	}
	if stdout.accepted.String() != firstLine || stdout.calls != 2 {
		t.Fatalf("%d write(s), want 2\nstdout:\n%s", stdout.calls, &stdout.accepted)
	}
}

// shortWriter reports fewer bytes than it was given and no error.
type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

func TestRunReportsShortWrite(t *testing.T) {
	var stderr strings.Builder
	code := run([]string{"lint", "-env", validEnv}, shortWriter{}, &stderr)
	if code != 2 || stderr.String() != writeFailureTranscript {
		t.Fatalf("code %d, want 2\nstderr:\n%s", code, &stderr)
	}
}

// TestRunCompareFindings covers schemas that lint would reject: they are
// reported by side and line, and nothing is compared.
func TestRunCompareFindings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "draft.contract.json")
	const draft = `{
  "version": 1,
  "keys": [
    { "name": "API_TOKEN", "required": true, "type": "synthetic-canary" },
    { "name": "DEBUG", "required": false, "type": "bool", "default": "synthetic-canary" }
  ]
}
`
	if err := os.WriteFile(path, []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}

	const text = `head:4: unknown-type: API_TOKEN: declared type is not supported
head:5: schema-field: schema field is unknown or repeated
failed: 2 finding(s)
`
	var stdout, stderr strings.Builder
	code := run([]string{"compare", "-base", compareBase, "-head", path}, &stdout, &stderr)
	if code != 1 || stdout.String() != text || stderr.String() != "" {
		t.Fatalf("code %d\nstdout:\n%s\nstderr:\n%s", code, &stdout, &stderr)
	}

	stdout.Reset()
	code = run([]string{"compare", "-base", path, "-head", compareBase, "-format", "json"}, &stdout, &stderr)
	got := stdout.String()
	for _, want := range []string{
		`"compatibility": "unknown"`, `"change_count": 0`, `"changes": []`, `"finding_count": 2`,
		`"source": "base"`, `"line": 4`, `"code": "unknown-type"`, `"key": "API_TOKEN"`, `"code": "schema-field"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("comparison lacks %s", want)
		}
	}
	if code != 1 || stderr.String() != "" || strings.Contains(got, "synthetic") {
		t.Fatalf("code %d\nstdout:\n%s\nstderr:\n%s", code, got, &stderr)
	}
}

func TestRunDoesNotReadProcessEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", "synthetic-canary")
	path := filepath.Join(t.TempDir(), ".env.example")
	if err := os.WriteFile(path, []byte("# @required @type=url\nDATABASE_URL=$DATABASE_URL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if code := run([]string{"generate", "-env", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d: %s", code, &stderr)
	}
	if strings.Contains(stdout.String(), "synthetic-canary") {
		t.Fatal("output contains an environment value")
	}
}
