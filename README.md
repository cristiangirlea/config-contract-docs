# config-contract-docs

An offline linter and documentation generator for configuration contracts. It
reads key names and declared metadata from a `.env.example` file or a key-only
JSON schema, and never prints a configuration value. It can also compare two
schemas and say whether the change is compatible.

Status: v0.2.0, not yet released or tagged. Standard library only. `go.mod`
declares Go 1.21 as the minimum, but the only toolchain the code has been
tested with is Go 1.26.4 on windows/amd64: see
[what has been run](#what-has-been-run). See the [changelog](CHANGELOG.md) for
what changed and what is planned.

## Quickstart

Install with Go. This works once the repository is published and tagged:

```sh
go install github.com/cristiangirlea/config-contract-docs/cmd/config-contract-docs@latest
```

Until then, or to work on the tool, build it from a checkout:

```sh
go build -o config-contract-docs ./cmd/config-contract-docs   # use config-contract-docs.exe on Windows
```

Then, in your own project:

1. Annotate each key in `.env.example`:

   ```sh
   # @required @type=url
   DATABASE_URL=
   # @optional @type=int
   WORKERS=4
   ```

2. Check the contract, generate the documentation, and commit it:

   ```sh
   config-contract-docs lint -env .env.example
   config-contract-docs generate -env .env.example > CONFIG.md
   ```

3. In CI, fail the build when the documentation drifts from the contract:

   ```sh
   config-contract-docs verify -env .env.example -docs CONFIG.md
   ```

Windows PowerShell 5.1 redirects as UTF-16, which `verify` rejects. There, use
`config-contract-docs generate -env .env.example | Out-File -Encoding ascii CONFIG.md`.

## Usage

| Command | Purpose |
| --- | --- |
| `lint [-env FILE] [-schema FILE]` | Check the contract |
| `generate [-env FILE] [-schema FILE]` | Print Markdown documentation to stdout |
| `verify [-env FILE] [-schema FILE] -docs FILE` | Check that the documentation matches the contract |
| `compare -base FILE -head FILE` | Compare two schemas and classify each change as compatible or breaking |
| `version` | Print the tool version and the JSON report format version |

At least one of `-env` and `-schema` is required for `lint`, `generate` and
`verify`. The tool never writes files.

Exit codes: `0` success, `1` contract findings or a breaking change, `2` usage
error, refused input or output that cannot be written. Findings go to stdout
for `lint`, `verify` and `compare`, and to stderr for `generate`, which prints
no documentation when the contract has findings.

When a write to stdout fails, in either format and for every command, the tool
stops writing, prints `error: cannot write output` to stderr and exits with
code `2`, whatever it found. Output written before the failure is incomplete. On Unix a closed pipe may terminate the process with SIGPIPE before an exit code can be chosen; the exit-code-2 behavior applies to write errors returned to the program.

### JSON output for CI

Add `-format json` to `lint`, `generate` or `verify` to get a versioned report
on stdout in place of the text:

```sh
config-contract-docs verify -env .env.example -docs CONFIG.md -format json
```

```json
{
  "format_version": 1,
  "command": "verify",
  "status": "findings",
  "key_count": 0,
  "keys": [],
  "finding_count": 1,
  "findings": [
    {
      "source": "docs",
      "line": 6,
      "code": "docs-drift",
      "key": "API_TOKEN",
      "message": "documented metadata differs from the contract"
    }
  ]
}
```

The report holds key names and declared metadata only. Its fields, ordering,
codes and compatibility rules are specified in
[docs/report-format.md](docs/report-format.md). Exit code `2` means stdout is empty or incomplete, not a valid JSON result;
the diagnostic is plain text on stderr.

### Annotating `.env.example`

Put annotations in the comment lines directly above the key, with no blank line
in between:

```sh
# Ordinary comments are ignored and never copied to the documentation.
# @required @type=url
DATABASE_URL=
```

- `@required` or `@optional`
- `@type=` one of `bool`, `duration`, `float`, `int`, `json`, `list`, `path`, `string`, `url`

Names must match `[A-Z][A-Z0-9_]*`. The `export` prefix, line continuations and
multi-line values are not supported.

### Schema

The file name must end in `.contract.json`:

```json
{
  "version": 1,
  "keys": [
    { "name": "DATABASE_URL", "required": true, "type": "url", "has_default": false }
  ]
}
```

`has_default` is optional and defaults to `false`. Any other field, such as
`default` or `value`, is a finding.

### Using both

The schema is authoritative. Every required schema key must appear in
`.env.example`, optional keys may be left out, and keys the schema does not
declare are findings. Annotations may be omitted, but must agree with the schema
if present. `has_default` is not compared, because example values are often
placeholders.

"Default present" in the documentation means `has_default` when a schema is
given, and otherwise that the example has a non-empty value.

### Drift

Drift between `.env.example` and the schema is reported by `lint`:

| Code | Meaning |
| --- | --- |
| `missing-key` | A required schema key is absent from `.env.example` |
| `undeclared-key` | `.env.example` has a key the schema does not declare |
| `metadata-mismatch` | An annotation disagrees with the schema |

Drift between the contract and the documentation is reported by `verify`, per
key where possible:

| Code | Meaning |
| --- | --- |
| `missing-docs` | A key has no row |
| `stale-docs` | A documented key is no longer declared |
| `docs-drift` | A key's row has other metadata than the contract |
| `duplicate-docs` | A key has more than one row |
| `docs-outdated` | Any other difference from the generated output, at the first differing line |
| `docs-not-generated` | The file does not start with the generated header |

`verify` checks the documentation only against a contract that has no findings
of its own. Every code is listed in
[docs/report-format.md](docs/report-format.md#codes).

### Comparing two schemas

`compare` reads two schemas, for example the committed one and the one in a
pull request, and reports how the declared metadata differs:

```sh
config-contract-docs compare -base old.contract.json -head new.contract.json
```

It asks one question: does a configuration that satisfies the base contract
also satisfy the head contract? A key *demands a value* when it is required and
has no declared default.

| Code | Meaning | Breaking when |
| --- | --- | --- |
| `key-added` | The key is declared only in head | Head demands a value |
| `key-removed` | The key is declared only in base | Always |
| `requirement-changed` | Required became optional, or the reverse | Head demands a value and base did not |
| `type-changed` | The declared type differs | The new type is not `string` |
| `default-added` | Head declares a default and base did not | Never |
| `default-removed` | Base declared a default and head does not | Head demands a value and base did not |

The last line is the verdict: `identical`, `compatible` or `breaking`. Only
`breaking` exits with code `1`, so the command can gate a pull request.
Declaration order is not a change. Both schemas must pass `lint -schema` on
their own: if either has findings, they are printed with `base` or `head` as
the source, nothing is compared, and the exit code is `1`.

Only the two named `*.contract.json` files are read. A schema has no field for
a value, so the comparison is about names, requiredness, types and whether a
default is declared, and cannot see what a default is.

With `-format json` the result is a versioned document, specified in
[docs/compare-format.md](docs/compare-format.md).

## What it refuses

Paths are checked before any file is opened:

- For `-env`, any file not named exactly `.env.example`. Real environment files
  such as `.env`, `.env.local` and `app.env` are refused for every option.
- For `-schema`, `-base` and `-head`, any file not named `*.contract.json`.
- Glob characters, extra positional arguments and network (`//host`, `\\host`) paths.
- Paths containing the word `prod`, `production`, `secret(s)` or `credential(s)`.
- Files that are symbolic links or not regular files, and files over 1 MiB.

This is a policy on names, not secret detection. The tool cannot tell whether a
file named `.env.example` contains real credentials. It also does not resolve
symbolic links in parent directories or recognize mapped network drives.

## Architecture

```text
cmd/config-contract-docs   arguments, output, exit codes
internal/source            path policy; the only code that opens files
internal/contract          parse -> evaluate -> render, verify, compare or report; no file access
testdata                   synthetic fixtures and expected reports
docs                       JSON report and comparison formats
```

- **Redaction by construction.** A value exists only in the input buffer while a
  file is parsed. `classifyValue` reduces it to present, absent or malformed. The
  `Key` type has no value field and `Diagnostic` has no free-text field: it holds
  a source, a line, a fixed code and a validated name. The JSON report is built
  from those two types alone, and a comparison from those and `Change`, which
  adds a fixed change kind and a flag. JSON, flag and operating system errors can quote
  input, so fixed messages replace them. `TestTypesCannotHoldValues` pins the
  fields of every type that reaches an output.
- **Fail closed.** `.env.example` parsing stops at a line that is not `KEY=` or a
  value that does not end on its line. Later text could be part of a value and
  must not be reported as a key name.
- **Key names are public.** Valid names are printed. Invalid names are reported
  by line number only.
- **Deterministic.** Documentation and report keys are sorted by name; findings
  are sorted by source, line, code and key; changes by key and code. There are no timestamps, paths or
  locale effects.
- **No other capabilities.** `TestCapabilityBoundary` allows only listed imports
  and `os` functions, which leaves out network, subprocess, file-writing and
  environment-variable access.

## Verification

Run from the repository root. There are no dependencies to download.

```sh
gofmt -l .
go vet ./...
go test -count=1 ./...
```

Expected: `gofmt` and `go vet` print nothing, and the tests print the following,
with varying times:

```text
ok  	github.com/cristiangirlea/config-contract-docs/cmd/config-contract-docs	0.0s
ok  	github.com/cristiangirlea/config-contract-docs/internal/contract	0.0s
ok  	github.com/cristiangirlea/config-contract-docs/internal/source	0.0s
```

The symbolic link test skips itself where links cannot be created, such as on
Windows without Developer Mode. Add `-v` to see whether it ran. On Linux it
fails instead of skipping, so a Linux run that passes has checked the refusal.

### What has been run

Go 1.26.4 on windows/amd64 is the only toolchain and platform tested locally.
Go 1.21 to 1.25, Linux and macOS are untested.

- **Write-failure change, 2026-12-23:** Go 1.26.4 windows/amd64; `gofmt -l` reported no files, `go vet -p 1 ./...` and `go test -p 1 -count=1 ./...` exited 0 in all three packages with downloads disabled. Linux CI and the Windows-skipped symbolic link case remain unverified.
- **v0.2.0 (including `compare`), before that change**: verified 2026-12-23 on Go 1.26.4
  windows/amd64 with module/toolchain downloads disabled. `gofmt -l .` was
  empty, `go vet -p 1 ./...` and `go test -p 1 -count=1 ./...` exited 0 for
  all three packages. `go build` to a temporary binary exited 0.
- Seven CLI fixture checks matched the expected output (fixture line endings
  normalized to LF) and exit codes: both `generate` paths, valid and broken
  lint, verify drift, breaking compare and identical compare. `version`
  printed `config-contract-docs 0.2.0 (report format 1)`.
- `TestReadRefusesSymlinkToRealEnv` was individually rechecked and skipped
  because Windows symbolic links were unavailable. Refusal of a symbolic link
  has therefore never been checked by a run. Linux CI must verify it.
- No real configuration file or environment variable was read. GitHub Actions
  has not run, and the release is not published.

### Command output

The fixtures give the output below. `TestRun` and `TestRunJSON` assert the same
text and exit codes in process, and the CI `acceptance` job compares the output
of the built binary with the same files.

```console
$ config-contract-docs lint -env testdata/valid/.env.example -schema testdata/valid/app.contract.json
ok: 4 key(s)
```

Exit code 0.

```console
$ config-contract-docs lint -env testdata/broken/.env.example
env:7: duplicate-key: DATABASE_URL: key is declared more than once
env:10: unknown-type: CACHE_SIZE: declared type is not supported
env:12: undocumented-key: UNDOCUMENTED: key has no declared metadata
env:15: invalid-name: name must match [A-Z][A-Z0-9_]* and be at most 128 bytes
env:18: unterminated-value: UNTERMINATED: value is malformed or spans lines; parsing stopped
failed: 5 finding(s)
```

Exit code 1. With `-format json`, the same findings are printed as
[`testdata/reports/lint-broken.json`](testdata/reports/lint-broken.json).

```console
$ config-contract-docs verify -env testdata/valid/.env.example -docs testdata/broken/stale.md
docs: missing-docs: REQUEST_TIMEOUT: key is not covered by the documentation
docs:9: stale-docs: OLD_SETTING: documented key is no longer declared
failed: 2 finding(s)
```

Exit code 1.

```console
$ config-contract-docs verify -env testdata/valid/.env.example -docs testdata/broken/drift.md
docs:6: docs-drift: API_TOKEN: documented metadata differs from the contract
docs:9: duplicate-docs: DEBUG: key is documented more than once
failed: 2 finding(s)
```

Exit code 1. With `-format json`, this is
[`testdata/reports/verify-drift.json`](testdata/reports/verify-drift.json).

```console
$ config-contract-docs compare -base testdata/compare/base.contract.json -head testdata/compare/head.contract.json
CACHE_TTL: default-removed: compatible: a default is no longer declared
DATABASE_URL: requirement-changed: compatible: requirement changed from required to optional
DEBUG: default-added: compatible: a default is now declared
LEGACY_MODE: key-removed: breaking: key is declared only in base
PORT: type-changed: compatible: type changed from int to string
REGION: key-added: breaking: key is declared only in head
REQUEST_TIMEOUT: type-changed: breaking: type changed from duration to int
TRACE: key-added: compatible: key is declared only in head
WORKERS: requirement-changed: breaking: requirement changed from optional to required
breaking: 4 of 9 change(s)
```

Exit code 1. With `-format json`, this is
[`testdata/reports/compare-breaking.json`](testdata/reports/compare-breaking.json).

```console
$ config-contract-docs compare -base testdata/compare/base.contract.json -head testdata/compare/additive.contract.json
DATABASE_URL: default-added: compatible: a default is now declared
TRACE: key-added: compatible: key is declared only in head
compatible: 2 change(s)
```

Exit code 0. Comparing a schema with itself prints `identical: 8 key(s)`.

```console
$ config-contract-docs lint -env .env
error: env: refused: only a file named exactly .env.example may be read, never a real .env file
```

Exit code 2.

```console
$ config-contract-docs version
config-contract-docs 0.2.0 (report format 1)
```

`generate -env testdata/valid/.env.example` prints exactly
[`testdata/valid/CONFIG.md`](testdata/valid/CONFIG.md), and
`lint -env testdata/valid/.env.example -format json` prints exactly
[`testdata/reports/lint-valid.json`](testdata/reports/lint-valid.json).

## Stability

- The JSON report follows the compatibility rules in
  [docs/report-format.md](docs/report-format.md#compatibility). Its
  `format_version` changes only for an incompatible change.
- The JSON comparison has its own `format_version` and the same rules, in
  [docs/compare-format.md](docs/compare-format.md#compatibility-of-this-format).
  Reclassifying a change as compatible or breaking is an incompatible change.
- The schema file has its own `version`. An incompatible schema change needs a
  new one.
- Exit codes `0`, `1` and `2` keep their meaning.
- The plain-text output and the Markdown layout may change between minor
  versions before v1.0. After a Markdown change, run `generate` again.

Each invocation is one pass: check paths, read each input once, evaluate, print,
exit. There is no cache, saved state, background process or cleanup.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for the code style, the checks to run and
how to add a diagnostic code.

## License

[MIT](LICENSE).
