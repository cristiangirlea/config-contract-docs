# Contributing

Thank you for helping. This is a small tool with one strict rule: it must never
print a configuration value. Most of the conventions below exist to keep that
true.

## Setup

You need Go and nothing else. There are no dependencies to download. `go.mod`
declares Go 1.21 as the minimum. The toolchains that have actually run the
checks are listed under "What has been run" in `README.md`.

```sh
go build -o config-contract-docs ./cmd/config-contract-docs
```

## Checks

Run all three from the repository root before you open a pull request. CI runs
them as separate jobs, plus an acceptance check of the built binary.

| Gate | Command | Passes when |
| --- | --- | --- |
| Format | `gofmt -l .` | Nothing is printed. Fix with `gofmt -w .` |
| Lint | `go vet ./...` | Nothing is printed |
| Test | `go test -count=1 ./...` | All three packages print `ok` |

Say in the pull request which of them you ran, and on which operating system.

## Safety rules

- **Never use real configuration.** Do not add, read or paste a real `.env`
  file, a production configuration or a credential, in code, tests, fixtures or
  issues. Fixtures are synthetic and live in `testdata`.
- **Use canary values.** Give fixture values that are obviously fake and
  contain `synthetic-canary`, so that a test can detect a leak. Assert that the
  output does not contain it.
- **Open files only in `internal/source`.** Keep `internal/contract` free of
  I/O.
- **Add no value or free-text field** to `Key`, `Diagnostic`, `Change` or the
  report and comparison types. `TestTypesCannotHoldValues` fails if a field is added, and has to be
  changed deliberately.
- **Never print an error** from a parser, the `flag` package or the operating
  system. These can quote input. Use a fixed message.
- **Use the standard library only.** A new import or `os` function must be
  added to `TestCapabilityBoundary` deliberately, with the reason in the pull
  request.

## Code style

- Code is `gofmt`-formatted and passes `go vet`.
- Comments say why, in full sentences. Exported names have a doc comment.
- Tests are table-driven where there is more than one case, and compare
  complete output where the output is a contract.
- Prefer a fixed set of constants to a string that could hold input text.
- Documentation is plain Markdown in sentence case, with one topic per section.

## Adding a diagnostic code

1. Add the constant and its message to `internal/contract/diagnostic.go`, in
   alphabetical order. The message is fixed text and must not include input.
2. Add the code to `TestCodesAreStable` and to the table in
   `docs/report-format.md`.
3. Add a test case that produces it from input containing `synthetic-canary`.
4. Add it to `CHANGELOG.md`. A new code is compatible within report format 1. A
   check that makes existing contracts fail must be called out there.

Never remove or rename a code, and never change the order or the names of the
report fields. Those changes need report format 2. See
[docs/report-format.md](docs/report-format.md#compatibility).

## Changing the comparison

A change code is a `ChangeKind` in `internal/contract/compare.go`, declared in
the alphabetical order of its code. To add one, add the constant, its code and
its message, a case in `TestCompareSchemas` and `TestChangeCodesAreStable`, and
a row in `docs/compare-format.md` and `README.md`. Never reclassify an existing
change as compatible or breaking: that needs comparison format 2.

## Changing output

- Write to stdout without checking each write. `run` wraps stdout and turns a
  failed write into exit code 2 for every command. Give a command that prints
  something new a case in `TestRunReportsWriteFailure`.
- The JSON fixtures in `testdata/reports` and the two constants in
  `internal/contract/report_test.go` freeze report format 1. A change that
  needs them edited, other than adding a field, is incompatible.
- The `compare-*.json` fixtures and the two constants in
  `internal/contract/compare_test.go` freeze comparison format 1 in the same
  way.
- The transcripts in `cmd/config-contract-docs/main_test.go` are repeated in
  `README.md`. Change both together.
- After a change to the Markdown layout, regenerate `testdata/valid/CONFIG.md`
  and note in the changelog that users must run `generate` again.

## Pull requests

- Group related changes into one pull request for one feature, with its tests
  and documentation. Avoid a series of small pull requests that each start CI.
- Add an entry to `CHANGELOG.md` under the unreleased version.
- Explain what you changed and why, and how you checked it.

## Releases

1. Run the three checks and confirm that CI is green.
2. Set `version` in `cmd/config-contract-docs/main.go`, update the transcript
   in `main_test.go` and `README.md`, and date the entry in `CHANGELOG.md`.
3. Tag `vX.Y.Z`. `go install ...@latest` then serves that version.

## Reporting a security problem

If the tool prints a value, or reads a file its path policy should refuse,
please report it privately to the maintainer and do not open a public issue
that includes the value. Describe the input with synthetic values.

## License

By contributing, you agree that your contribution is licensed under the
[MIT license](LICENSE).
