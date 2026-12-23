package contract

import (
	"bytes"
	"encoding/json"
	"slices"
)

// ReportFormatVersion is the version of the JSON report written by
// EncodeReport. It changes only when a field is removed, renamed or given a
// different meaning. Adding a field or a diagnostic code does not change it.
// The format is specified in docs/report-format.md.
const ReportFormatVersion = 1

// Command names the operation a report describes.
type Command int

const (
	CommandLint Command = iota
	CommandGenerate
	CommandVerify
)

func (c Command) String() string {
	switch c {
	case CommandLint:
		return "lint"
	case CommandGenerate:
		return "generate"
	default:
		return "verify"
	}
}

const (
	statusOK       = "ok"
	statusFindings = "findings"
)

// The report types mirror Key and Diagnostic: like them, they have no field
// that could hold a configuration value. Field order here is the order of the
// fields in the output.
type report struct {
	FormatVersion int             `json:"format_version"`
	Command       string          `json:"command"`
	Status        string          `json:"status"`
	KeyCount      int             `json:"key_count"`
	Keys          []reportKey     `json:"keys"`
	FindingCount  int             `json:"finding_count"`
	Findings      []reportFinding `json:"findings"`
}

type reportKey struct {
	Name        string `json:"name"`
	Requirement string `json:"requirement"`
	Type        string `json:"type"`
	HasDefault  bool   `json:"has_default"`
}

type reportFinding struct {
	Source  string `json:"source"`
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Key     string `json:"key"`
	Message string `json:"message"`
}

// EncodeReport returns the JSON report for one command run, ending in a line
// feed. Findings are sorted as by SortDiagnostics and keys by name, so the
// result does not depend on the order of the arguments' elements. Keys are
// listed only when there are no findings, because a contract with findings is
// not authoritative. The arguments are not modified.
func EncodeReport(command Command, c Contract, diags []Diagnostic) ([]byte, error) {
	sorted := slices.Clone(diags)
	SortDiagnostics(sorted)

	r := report{
		FormatVersion: ReportFormatVersion,
		Command:       command.String(),
		Status:        statusOK,
		Keys:          []reportKey{},
	}
	if len(sorted) > 0 {
		r.Status = statusFindings
	} else {
		for _, k := range c.sortedKeys() {
			r.Keys = append(r.Keys, reportKey{
				Name:        k.Name.text,
				Requirement: string(k.Requirement),
				Type:        string(k.Type),
				HasDefault:  k.HasDefault,
			})
		}
	}
	r.Findings = findingsOf(sorted)
	r.KeyCount = len(r.Keys)
	r.FindingCount = len(r.Findings)
	return encodeJSON(r)
}

// findingsOf converts sorted diagnostics. The result is never nil, so that it
// is encoded as an array.
func findingsOf(sorted []Diagnostic) []reportFinding {
	findings := []reportFinding{}
	for _, d := range sorted {
		code := d.Code.registered()
		findings = append(findings, reportFinding{
			Source:  d.Source.String(),
			Line:    d.Line,
			Code:    string(code),
			Key:     d.Key.text,
			Message: messages[code],
		})
	}
	return findings
}

// encodeJSON returns v indented with two spaces and ending in a line feed.
func encodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
