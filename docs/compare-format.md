# JSON comparison format, version 1

`compare` writes this document to stdout when run with `-format json`. It
describes how the declared metadata of two key-only schemas differs and whether
the change is compatible. It holds key names and declared metadata only, never
a configuration value.

```sh
config-contract-docs compare -base old.contract.json -head new.contract.json -format json
```

Both files are schemas as described under "Schema" in the README. No
`.env.example` file, real environment file or environment variable is read.

## When a document is written

| Exit code | Meaning | stdout | stderr |
| --- | --- | --- | --- |
| `0` | `identical` or `compatible` | A document | Empty |
| `1` | `breaking`, or a schema has findings (`unknown`) | A document | Empty |
| `2` | Usage error, refused input, or output that cannot be written | Empty, or incomplete output | Plain text |

Exit code `2` means there is no complete JSON result; a write failure can leave partial output. Always check the exit code before parsing stdout.
The document is one JSON object, indented with two spaces and ending in a line
feed.

## Example

```json
{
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
```

Complete documents for the fixtures in
[`testdata/compare`](../testdata/compare) are in
[`testdata/reports`](../testdata/reports).

## Fields

Every field is always present, in the order shown.

| Field | Type | Content |
| --- | --- | --- |
| `format_version` | number | `1` |
| `command` | string | `compare` |
| `compatibility` | string | `identical`, `compatible`, `breaking` or `unknown`. See "Compatibility rules" |
| `base_key_count` | number | Keys declared in the base schema. `0` when there are findings |
| `head_key_count` | number | Keys declared in the head schema. `0` when there are findings |
| `change_count` | number | Length of `changes` |
| `breaking_count` | number | Elements of `changes` that are `breaking` |
| `changes` | array | Changes in the order given below. Empty when there are findings |
| `finding_count` | number | Length of `findings` |
| `findings` | array | Findings in either schema |

Each element of `changes` is one difference in one key. A key whose requirement
and type both changed has two elements.

| Field | Type | Content |
| --- | --- | --- |
| `key` | string | Key name matching `[A-Z][A-Z0-9_]*` |
| `code` | string | One of the change codes below |
| `compatibility` | string | `compatible` or `breaking` |
| `base` | object or null | The key's metadata in the base schema, or `null` if it is not declared there |
| `head` | object or null | The same for the head schema |
| `message` | string | Fixed English text for the code |

`base` and `head` have the fields `requirement`, `type` and `has_default`, with
the content given for `keys` in the [report format](report-format.md#fields).

Each element of `findings` has the fields of a finding in the
[report format](report-format.md#fields), with the same codes. Its `source` is
`base` or `head`.

## Compatibility rules

The question is whether a configuration that satisfies the base contract also
satisfies the head contract. A key *demands a value* when it is required and has
no declared default.

| Code | Meaning | Breaking when |
| --- | --- | --- |
| `default-added` | Head declares a default and base did not | Never |
| `default-removed` | Base declared a default and head does not | Head demands a value and base did not |
| `key-added` | The key is declared only in head | Head demands a value |
| `key-removed` | The key is declared only in base | Always |
| `requirement-changed` | Required became optional, or the reverse | Head demands a value and base did not |
| `type-changed` | The declared type differs | The new type is not `string` |

`string` accepts every value that another type accepts, so a change to `string`
is compatible. A renamed key is a `key-removed` and a `key-added`.

The top-level `compatibility` is:

- `identical` when `changes` is empty. Declaration order is not a change.
- `compatible` when there are changes and none is breaking.
- `breaking` when at least one change is breaking.
- `unknown` when either schema has findings. A schema with findings is not
  authoritative, so nothing is compared. Fix what `lint -schema` reports first.

The rules judge declared metadata only. They cannot tell whether a program
still reads a key or whether a default changed its value, because the tool
never sees values.

## Order

- `changes` is sorted by `key`, byte by byte, then by `code`.
- `findings` is sorted by `source` (`base`, then `head`), then by `line`
  ascending with `0` first, then by `code`, then by `key`.

The same two inputs always give the same bytes, whatever order each schema
declares its keys in. The document contains no timestamp, path, host name or
tool version.

## Compatibility of this format

The rules of the [report format](report-format.md#compatibility) apply to this
format, with its own `format_version`:

- No field or change code is removed or renamed, and no order changes.
- A field or a code **may be added**. Ignore fields you do not know, and treat
  a change code you do not know as breaking.
- A change keeps its `compatibility` for the same pair of schemas. Reclassifying
  a change needs `format_version` 2.
- The text of `message` may be reworded. Match on `code`.

Both formats have a `command` field, which tells the documents apart.

The plain-text output is for people and is not covered by these rules.

## Redaction

The document is built from fixed strings, line numbers, validated key names and
metadata from fixed sets. A schema cannot carry a value: a field such as
`default` or `value` is a `schema-field` finding, and its content is never
copied. `TestComparisonFormatV1`, `TestCompareRefusesSchemasWithFindings`,
`TestTypesCannotHoldValues` and `TestChangeCodesAreStable` hold this in place.
