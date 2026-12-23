# JSON report format, version 1

`lint`, `generate` and `verify` write this report to stdout when run with
`-format json`. It is meant for CI jobs and other programs. It holds key names
and declared metadata only, never a configuration value.

```sh
config-contract-docs lint -env .env.example -format json
```

## When a report is written

| Exit code | Meaning | stdout | stderr |
| --- | --- | --- | --- |
| `0` | No findings | A report with `"status": "ok"` | Empty |
| `1` | Contract findings | A report with `"status": "findings"` | Empty |
| `2` | Usage error, refused input, or output that cannot be written | Empty, or incomplete output | Plain text |

Exit code `2` means there is no complete JSON result; a write failure can leave partial output. Always check the exit code before parsing stdout.
The report is one JSON object, indented with two spaces and ending in a line
feed.

## Example

```json
{
  "format_version": 1,
  "command": "verify",
  "status": "findings",
  "key_count": 0,
  "keys": [],
  "finding_count": 2,
  "findings": [
    {
      "source": "docs",
      "line": 6,
      "code": "docs-drift",
      "key": "API_TOKEN",
      "message": "documented metadata differs from the contract"
    },
    {
      "source": "docs",
      "line": 9,
      "code": "duplicate-docs",
      "key": "DEBUG",
      "message": "key is documented more than once"
    }
  ]
}
```

A report without findings lists the keys instead:

```json
{
  "format_version": 1,
  "command": "lint",
  "status": "ok",
  "key_count": 1,
  "keys": [
    {
      "name": "DATABASE_URL",
      "requirement": "required",
      "type": "url",
      "has_default": true
    }
  ],
  "finding_count": 0,
  "findings": []
}
```

Complete reports for the fixtures are in
[`testdata/reports`](../testdata/reports).

## Fields

Every field is always present, in the order shown.

| Field | Type | Content |
| --- | --- | --- |
| `format_version` | number | `1` |
| `command` | string | `lint`, `generate` or `verify` |
| `status` | string | `ok` when `findings` is empty, otherwise `findings` |
| `key_count` | number | Length of `keys` |
| `keys` | array | The contract, sorted by `name`. Empty when there are findings, because a contract with findings is not authoritative |
| `finding_count` | number | Length of `findings` |
| `findings` | array | Findings in the order given below |

Each element of `keys`:

| Field | Type | Content |
| --- | --- | --- |
| `name` | string | Key name matching `[A-Z][A-Z0-9_]*` |
| `requirement` | string | `required` or `optional` |
| `type` | string | `bool`, `duration`, `float`, `int`, `json`, `list`, `path`, `string` or `url` |
| `has_default` | boolean | Whether a default is declared. See "Using both" in the README |

Each element of `findings`:

| Field | Type | Content |
| --- | --- | --- |
| `source` | string | The input the finding is about: `env`, `schema` or `docs` |
| `line` | number | 1-based line in that input, or `0` when no single line applies |
| `code` | string | One of the codes below |
| `key` | string | The key name, or `""` when no valid name applies |
| `message` | string | Fixed English text for the code |

`generate -format json` writes this report in place of the Markdown. Its `keys`
array is the machine-readable form of the generated table.

## Order

- `keys` is sorted by `name`, byte by byte.
- `findings` is sorted by `source` (`env`, then `schema`, then `docs`), then by
  `line` ascending with `0` first, then by `code`, then by `key`.

The same inputs always give the same bytes. The report contains no timestamp,
path, host name or tool version.

## Codes

| Code | Source | Meaning |
| --- | --- | --- |
| `docs-drift` | docs | A key's row has other metadata than the contract |
| `docs-not-generated` | docs | The file does not start with the generated header |
| `docs-outdated` | docs | The file differs from the generated output in some other way. `line` is the first line that differs |
| `duplicate-docs` | docs | A key has more than one row |
| `duplicate-key` | env, schema | A key is declared more than once |
| `internal-error` | any | A bug in the tool. Please report it |
| `invalid-annotation` | env | An annotation is unknown, repeated or conflicting |
| `invalid-encoding` | any | The file is not valid UTF-8 text |
| `invalid-name` | env, schema | A name does not match `[A-Z][A-Z0-9_]*` or is longer than 128 bytes |
| `malformed-line` | env | A line is not `KEY=`, a comment or blank. Parsing stopped |
| `metadata-mismatch` | env | Annotations disagree with the schema |
| `missing-docs` | docs | A key has no row |
| `missing-key` | env | A required schema key is absent from `.env.example` |
| `missing-requirement` | env, schema | A key declares neither required nor optional |
| `missing-type` | env, schema | A key declares no type |
| `no-keys` | env, schema | No valid key is declared |
| `orphan-annotation` | env | An annotation is not directly above a key |
| `schema-field` | schema | A field is unknown or repeated |
| `schema-shape` | schema | The schema does not have the documented structure. Parsing stopped |
| `schema-syntax` | schema | The schema is not valid JSON |
| `stale-docs` | docs | A documented key is no longer declared |
| `undeclared-key` | env | A key is not declared in the schema |
| `undocumented-key` | env, schema | A key has no declared metadata |
| `unknown-type` | env, schema | The declared type is not supported |
| `unterminated-value` | env | A value is malformed or spans lines. Parsing stopped |

## Compatibility

Within `format_version` 1:

- No field is removed or renamed, and no field changes its type or meaning.
- No code is removed or renamed.
- The order of fields, keys and findings does not change.
- A field or a code **may be added**. Ignore fields you do not know, and treat
  a code you do not know as a finding.
- The text of `message` may be reworded. Match on `code`, not on `message`.
- A new check can make a contract that passed before produce findings. The
  [changelog](../CHANGELOG.md) lists each new check.

Any other change needs `format_version` 2. Consumers should fail on a
`format_version` they do not know.

`config-contract-docs version` prints the tool version and the report format it
writes.

The plain-text output is for people and is not covered by these rules.

## Redaction

A report is built from fixed strings, line numbers and validated key names.
Values, comments, invalid names, unknown type names and parser error messages
are never copied into it. Key names are treated as public. See "Architecture"
in the README, and `TestReportNeverContainsInputText`,
`TestTypesCannotHoldValues` and `TestCodesAreStable` for the tests that hold
this in place.
