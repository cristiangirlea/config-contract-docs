// Command config-contract-docs lints, documents and compares key-only
// configuration contracts. It reads explicitly named files, writes only to stdout and stderr,
// and never prints a configuration value.
//
// Commands write to stdout without checking each write. run wraps stdout and
// turns any failed write into exit code 2.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/cristiangirlea/config-contract-docs/internal/contract"
	"github.com/cristiangirlea/config-contract-docs/internal/source"
)

// version is the release this source belongs to. See CHANGELOG.md.
const version = "0.2.0"

const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
)

const (
	formatText = "text"
	formatJSON = "json"
)

const usage = `Usage:
  config-contract-docs lint     [-env FILE] [-schema FILE] [-format text|json]
  config-contract-docs generate [-env FILE] [-schema FILE] [-format text|json]
  config-contract-docs verify   [-env FILE] [-schema FILE] -docs FILE [-format text|json]
  config-contract-docs compare  -base FILE -head FILE [-format text|json]
  config-contract-docs version

At least one of -env and -schema is required.
  -env     a file named exactly .env.example
  -schema  a file named *.contract.json
  -docs    a generated file named *.md
  -base    the earlier schema, a file named *.contract.json
  -head    the later schema, a file named *.contract.json
  -format  text (default) or json, a versioned report on stdout

Exit codes: 0 success, 1 contract findings or a breaking change, 2 usage error,
refused input or output that cannot be written.
`

var commands = map[string]contract.Command{
	"lint":     contract.CommandLint,
	"generate": contract.CommandGenerate,
	"verify":   contract.CommandVerify,
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// outputWriter remembers the first failed write to stdout and drops whatever
// follows, so that run can report truncated output instead of success.
type outputWriter struct {
	w   io.Writer
	err error
}

func (o *outputWriter) Write(p []byte) (int, error) {
	if o.err != nil {
		return 0, o.err
	}
	n, err := o.w.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	o.err = err
	return n, err
}

// run executes one command. Output that cannot be written is the same failure
// for every command and format: a fixed message on stderr and exit code 2,
// whatever the command would otherwise have returned.
func run(args []string, stdout, stderr io.Writer) int {
	out := &outputWriter{w: stdout}
	code := execute(args, out, stderr)
	if out.err != nil {
		// The operating system error can quote a path, so it is not printed.
		fmt.Fprintln(stderr, "error: cannot write output")
		return exitUsage
	}
	return code
}

func execute(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	name := args[0]
	switch name {
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "version", "-version", "--version":
		if len(args) > 1 {
			fmt.Fprint(stderr, usage)
			return exitUsage
		}
		fmt.Fprintf(stdout, "config-contract-docs %s (report format %d)\n", version, contract.ReportFormatVersion)
		return exitOK
	case "compare":
		return runCompare(args[1:], stdout, stderr)
	}
	command, known := commands[name]
	if !known {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	// Flag errors quote the arguments, so they are replaced by the usage text.
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envPath := flags.String("env", "", "")
	schemaPath := flags.String("schema", "", "")
	format := flags.String("format", formatText, "")
	docsPath := ""
	if command == contract.CommandVerify {
		flags.StringVar(&docsPath, "docs", "", "")
	}
	err := flags.Parse(args[1:])
	if err != nil || flags.NArg() > 0 ||
		(*envPath == "" && *schemaPath == "") ||
		(*format != formatText && *format != formatJSON) ||
		(command == contract.CommandVerify && docsPath == "") {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	c, diags, err := load(*envPath, *schemaPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}

	// Coverage is only meaningful against a contract that is itself valid.
	if command == contract.CommandVerify && len(diags) == 0 {
		data, err := source.Read(source.Docs, docsPath)
		if err != nil {
			fmt.Fprintf(stderr, "error: docs: %v\n", err)
			return exitUsage
		}
		diags = contract.VerifyDocs(c, data)
	}

	if *format == formatJSON {
		return printReport(stdout, stderr, command, c, diags)
	}

	if command == contract.CommandGenerate {
		if len(diags) > 0 {
			return printFindings(stderr, diags)
		}
		io.WriteString(stdout, contract.Render(c))
		return exitOK
	}

	if len(diags) > 0 {
		return printFindings(stdout, diags)
	}
	fmt.Fprintf(stdout, "ok: %d key(s)\n", len(c.Keys))
	return exitOK
}

func load(envPath, schemaPath string) (contract.Contract, []contract.Diagnostic, error) {
	var env, schema *contract.Contract
	var diags []contract.Diagnostic
	if envPath != "" {
		data, err := source.Read(source.EnvExample, envPath)
		if err != nil {
			return contract.Contract{}, nil, fmt.Errorf("env: %w", err)
		}
		parsed, found := contract.ParseEnvExample(data)
		env, diags = &parsed, append(diags, found...)
	}
	if schemaPath != "" {
		data, err := source.Read(source.Schema, schemaPath)
		if err != nil {
			return contract.Contract{}, nil, fmt.Errorf("schema: %w", err)
		}
		parsed, found := contract.ParseSchema(data)
		schema, diags = &parsed, append(diags, found...)
	}
	c, found := contract.Evaluate(env, schema)
	return c, append(diags, found...), nil
}

// runCompare compares two schemas. It exits 1 for whatever should stop a CI
// job: findings in either schema, which leave nothing to compare, or a
// breaking change.
func runCompare(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	basePath := flags.String("base", "", "")
	headPath := flags.String("head", "", "")
	format := flags.String("format", formatText, "")
	err := flags.Parse(args)
	if err != nil || flags.NArg() > 0 || *basePath == "" || *headPath == "" ||
		(*format != formatText && *format != formatJSON) {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	base, err := source.Read(source.Schema, *basePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: base: %v\n", err)
		return exitUsage
	}
	head, err := source.Read(source.Schema, *headPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: head: %v\n", err)
		return exitUsage
	}

	c := contract.CompareSchemas(base, head)
	verdict := c.Compatibility()
	code := exitOK
	if verdict == contract.Uncompared || verdict == contract.Breaking {
		code = exitFindings
	}

	if *format == formatJSON {
		data, err := contract.EncodeComparison(c)
		if err != nil {
			fmt.Fprintln(stderr, "error: cannot write output")
			return exitUsage
		}
		stdout.Write(data)
		return code
	}

	if verdict == contract.Uncompared {
		return printFindings(stdout, c.Findings)
	}
	for _, change := range c.Changes {
		fmt.Fprintln(stdout, change)
	}
	switch verdict {
	case contract.Identical:
		fmt.Fprintf(stdout, "identical: %d key(s)\n", c.BaseKeys)
	case contract.Breaking:
		fmt.Fprintf(stdout, "breaking: %d of %d change(s)\n", c.BreakingCount(), len(c.Changes))
	default:
		fmt.Fprintf(stdout, "compatible: %d change(s)\n", len(c.Changes))
	}
	return code
}

func printFindings(w io.Writer, diags []contract.Diagnostic) int {
	contract.SortDiagnostics(diags)
	for _, d := range diags {
		fmt.Fprintln(w, d)
	}
	fmt.Fprintf(w, "failed: %d finding(s)\n", len(diags))
	return exitFindings
}

// printReport writes the JSON report to stdout whatever the outcome, so that a
// consumer reads one stream. Usage errors and refused inputs never get here:
// they stay plain text on stderr with exit code 2. A failed write is left to
// run, like every other write to stdout.
func printReport(stdout, stderr io.Writer, command contract.Command, c contract.Contract, diags []contract.Diagnostic) int {
	data, err := contract.EncodeReport(command, c, diags)
	if err != nil {
		fmt.Fprintln(stderr, "error: cannot write output")
		return exitUsage
	}
	stdout.Write(data)
	if len(diags) > 0 {
		return exitFindings
	}
	return exitOK
}
