package contract

import (
	"fmt"
	"slices"
	"strings"
)

// ComparisonFormatVersion is the version of the JSON document written by
// EncodeComparison. It changes under the same rules as ReportFormatVersion.
// The format is specified in docs/compare-format.md.
const ComparisonFormatVersion = 1

// Compatibility says whether a configuration that satisfies the base contract
// also satisfies the head contract.
type Compatibility int

const (
	Identical Compatibility = iota
	Compatible
	Breaking
	// Uncompared means that a schema had findings, so nothing was compared.
	Uncompared
)

func (c Compatibility) String() string {
	switch c {
	case Identical:
		return "identical"
	case Compatible:
		return "compatible"
	case Breaking:
		return "breaking"
	default:
		return "unknown"
	}
}

// ChangeKind names one difference between two contracts. The constants are in
// the order of their codes, which is the order of one key's changes in every
// output.
type ChangeKind int

const (
	DefaultAdded ChangeKind = iota
	DefaultRemoved
	KeyAdded
	KeyRemoved
	RequirementChanged
	TypeChanged
)

// String returns the stable code of the change.
func (k ChangeKind) String() string {
	switch k {
	case DefaultAdded:
		return "default-added"
	case DefaultRemoved:
		return "default-removed"
	case KeyAdded:
		return "key-added"
	case KeyRemoved:
		return "key-removed"
	case RequirementChanged:
		return "requirement-changed"
	default:
		return "type-changed"
	}
}

func (k ChangeKind) message() string {
	switch k {
	case DefaultAdded:
		return "a default is now declared"
	case DefaultRemoved:
		return "a default is no longer declared"
	case KeyAdded:
		return "key is declared only in head"
	case KeyRemoved:
		return "key is declared only in base"
	case RequirementChanged:
		return "requirement changed"
	default:
		return "type changed"
	}
}

// Change is one difference in the declared metadata of one key. Like
// Diagnostic, it has no free-text field. Base or Head is the zero Key when the
// key is not declared on that side.
type Change struct {
	Key      Name
	Kind     ChangeKind
	Breaking bool
	Base     Key
	Head     Key
}

func (c Change) compatibility() Compatibility {
	if c.Breaking {
		return Breaking
	}
	return Compatible
}

func (c Change) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s: %s: %s", c.Key, c.Kind, c.compatibility(), c.Kind.message())
	switch c.Kind {
	case RequirementChanged:
		fmt.Fprintf(&b, " from %s to %s", c.Base.Requirement, c.Head.Requirement)
	case TypeChanged:
		fmt.Fprintf(&b, " from %s to %s", c.Base.Type, c.Head.Type)
	}
	return b.String()
}

// Comparison is the result of comparing two schemas. A schema with findings is
// not authoritative, so when Findings is not empty nothing was compared: the
// counts are zero and Changes is empty.
type Comparison struct {
	BaseKeys int
	HeadKeys int
	Changes  []Change
	Findings []Diagnostic
}

// Compatibility returns the verdict for the whole comparison.
func (c Comparison) Compatibility() Compatibility {
	switch {
	case len(c.Findings) > 0:
		return Uncompared
	case len(c.Changes) == 0:
		return Identical
	case c.BreakingCount() > 0:
		return Breaking
	default:
		return Compatible
	}
}

// BreakingCount returns the number of breaking changes.
func (c Comparison) BreakingCount() int {
	n := 0
	for _, change := range c.Changes {
		if change.Breaking {
			n++
		}
	}
	return n
}

// CompareSchemas parses two key-only schemas and compares their declared
// metadata. Changes are sorted by key name and then by code, and findings as
// by SortDiagnostics with SourceBase and SourceHead as their sources, so the
// result does not depend on the order in which either schema declares its keys.
func CompareSchemas(base, head []byte) Comparison {
	b, findings := parseSide(SourceBase, base)
	h, found := parseSide(SourceHead, head)
	findings = append(findings, found...)
	if len(findings) > 0 {
		SortDiagnostics(findings)
		return Comparison{Findings: findings}
	}
	return Comparison{BaseKeys: len(b.Keys), HeadKeys: len(h.Keys), Changes: compareKeys(b, h)}
}

// parseSide applies the checks that lint applies to a schema on its own.
func parseSide(side Source, data []byte) (Contract, []Diagnostic) {
	c, diags := ParseSchema(data)
	diags = append(diags, checkMetadata(c, SourceSchema)...)
	for i := range diags {
		diags[i].Source = side
	}
	return c, diags
}

// demandsValue reports whether a configuration must set the key itself: the
// key is required and no default stands in for a missing value.
func demandsValue(k Key) bool {
	return k.Requirement == Required && !k.HasDefault
}

// compareKeys lists the differences between two contracts without findings.
//
// A change is breaking when a configuration that satisfies base can fail to
// satisfy head: a key it may set is no longer declared, head demands a value
// that base did not, or a type changed to anything but string, the one type
// that accepts every value of the others.
func compareKeys(base, head Contract) []Change {
	var changes []Change
	inBase, inHead := base.index(), head.index()
	for _, was := range base.Keys {
		now, ok := inHead[was.Name]
		add := func(kind ChangeKind, breaking bool) {
			changes = append(changes, Change{Key: was.Name, Kind: kind, Breaking: breaking, Base: was, Head: now})
		}
		if !ok {
			add(KeyRemoved, true)
			continue
		}
		newDemand := !demandsValue(was) && demandsValue(now)
		switch {
		case !was.HasDefault && now.HasDefault:
			add(DefaultAdded, false)
		case was.HasDefault && !now.HasDefault:
			add(DefaultRemoved, newDemand)
		}
		if was.Requirement != now.Requirement {
			add(RequirementChanged, newDemand)
		}
		if was.Type != now.Type {
			add(TypeChanged, now.Type != "string")
		}
	}
	for _, now := range head.Keys {
		if _, ok := inBase[now.Name]; !ok {
			changes = append(changes, Change{Key: now.Name, Kind: KeyAdded, Breaking: demandsValue(now), Head: now})
		}
	}
	slices.SortFunc(changes, func(a, b Change) int {
		if c := strings.Compare(a.Key.text, b.Key.text); c != 0 {
			return c
		}
		return int(a.Kind) - int(b.Kind)
	})
	return changes
}

// The comparison types follow the rules of the report types: no field can hold
// a configuration value, and field order here is the order in the output.
type comparison struct {
	FormatVersion int                `json:"format_version"`
	Command       string             `json:"command"`
	Compatibility string             `json:"compatibility"`
	BaseKeyCount  int                `json:"base_key_count"`
	HeadKeyCount  int                `json:"head_key_count"`
	ChangeCount   int                `json:"change_count"`
	BreakingCount int                `json:"breaking_count"`
	Changes       []comparisonChange `json:"changes"`
	FindingCount  int                `json:"finding_count"`
	Findings      []reportFinding    `json:"findings"`
}

type comparisonChange struct {
	Key           string         `json:"key"`
	Code          string         `json:"code"`
	Compatibility string         `json:"compatibility"`
	Base          *comparisonKey `json:"base"`
	Head          *comparisonKey `json:"head"`
	Message       string         `json:"message"`
}

type comparisonKey struct {
	Requirement string `json:"requirement"`
	Type        string `json:"type"`
	HasDefault  bool   `json:"has_default"`
}

// comparisonKeyOf returns nil, encoded as null, for a key that is not declared.
func comparisonKeyOf(k Key) *comparisonKey {
	if k.Name == (Name{}) {
		return nil
	}
	return &comparisonKey{Requirement: string(k.Requirement), Type: string(k.Type), HasDefault: k.HasDefault}
}

// EncodeComparison returns the JSON document for one comparison, ending in a
// line feed. The argument is not modified.
func EncodeComparison(c Comparison) ([]byte, error) {
	sorted := slices.Clone(c.Findings)
	SortDiagnostics(sorted)

	doc := comparison{
		FormatVersion: ComparisonFormatVersion,
		Command:       "compare",
		Compatibility: c.Compatibility().String(),
		Changes:       []comparisonChange{},
		Findings:      findingsOf(sorted),
	}
	// As in Comparison, findings leave nothing that may be listed as compared.
	if len(sorted) == 0 {
		doc.BaseKeyCount, doc.HeadKeyCount = c.BaseKeys, c.HeadKeys
		doc.BreakingCount = c.BreakingCount()
		for _, change := range c.Changes {
			doc.Changes = append(doc.Changes, comparisonChange{
				Key:           change.Key.text,
				Code:          change.Kind.String(),
				Compatibility: change.compatibility().String(),
				Base:          comparisonKeyOf(change.Base),
				Head:          comparisonKeyOf(change.Head),
				Message:       change.Kind.message(),
			})
		}
	}
	doc.ChangeCount = len(doc.Changes)
	doc.FindingCount = len(doc.Findings)
	return encodeJSON(doc)
}
