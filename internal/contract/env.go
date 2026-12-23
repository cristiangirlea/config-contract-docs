package contract

import "strings"

// annotations collects the metadata comments directly above a key.
type annotations struct {
	line        int // first annotation line, 0 when there is none
	requirement Requirement
	typ         Type
}

// add reads one comment line and reports whether it is acceptable. Comments
// that do not start with "@" are prose and are ignored.
func (a *annotations) add(comment string, line int) bool {
	body := strings.TrimSpace(strings.TrimLeft(comment, "#"))
	if !strings.HasPrefix(body, "@") {
		return true
	}
	if a.line == 0 {
		a.line = line
	}
	for _, field := range strings.Fields(body) {
		typ, isType := strings.CutPrefix(field, "@type=")
		switch {
		case field == "@required" && a.requirement == "":
			a.requirement = Required
		case field == "@optional" && a.requirement == "":
			a.requirement = Optional
		case isType && a.typ == "":
			a.typ = parseType(typ)
		default:
			return false
		}
	}
	return true
}

type valueState int

const (
	valueAbsent valueState = iota
	valuePresent
	valueMalformed
)

// classifyValue reduces the text after "=" to a state. It is the only function
// that inspects a value, and it returns no part of it.
func classifyValue(raw string) valueState {
	v := strings.TrimSpace(raw)
	if v == "" || (v[0] == '#' && raw[0] != '#') {
		return valueAbsent
	}
	quote := v[0]
	if quote != '"' && quote != '\'' && quote != '`' {
		if strings.HasSuffix(v, `\`) {
			return valueMalformed // line continuation
		}
		return valuePresent
	}
	for i := 1; i < len(v); i++ {
		if v[i] == '\\' && quote == '"' {
			i++
			continue
		}
		if v[i] != quote {
			continue
		}
		rest := strings.TrimSpace(v[i+1:])
		if rest != "" && rest[0] != '#' {
			return valueMalformed
		}
		if i == 1 {
			return valueAbsent
		}
		return valuePresent
	}
	return valueMalformed
}

// ParseEnvExample reads the names and annotations of a .env.example file.
//
// It stops at the first line that is not KEY=value or whose value is
// unterminated: past that point, value text could be mistaken for a key name.
func ParseEnvExample(data []byte) (Contract, []Diagnostic) {
	var c Contract
	var diags []Diagnostic
	report := func(line int, code Code, name Name) {
		diags = append(diags, Diagnostic{Source: SourceEnv, Line: line, Code: code, Key: name})
	}

	text, ok := decodeText(data)
	if !ok {
		report(0, CodeInvalidEncoding, Name{})
		return Contract{Truncated: true}, diags
	}

	seen := make(map[Name]bool)
	var pending annotations
	for i, line := range strings.Split(text, "\n") {
		number := i + 1
		line = strings.TrimSpace(line)
		if line == "" {
			if pending.line > 0 {
				report(pending.line, CodeOrphanAnnotation, Name{})
			}
			pending = annotations{}
			continue
		}
		if line[0] == '#' {
			if !pending.add(line, number) {
				report(number, CodeInvalidAnnotation, Name{})
			}
			continue
		}

		meta := pending
		pending = annotations{}

		rawName, rawValue, found := strings.Cut(line, "=")
		if !found {
			report(number, CodeMalformedLine, Name{})
			c.Truncated = true
			return c, diags
		}
		name, valid := ParseName(strings.TrimSpace(rawName))
		if !valid {
			report(number, CodeInvalidName, Name{})
		}
		state := classifyValue(rawValue)
		if state == valueMalformed {
			report(number, CodeUnterminatedValue, name)
			c.Truncated = true
			return c, diags
		}
		if !valid {
			continue
		}
		if seen[name] {
			report(number, CodeDuplicateKey, name)
			continue
		}
		seen[name] = true
		c.Keys = append(c.Keys, Key{
			Name:        name,
			Requirement: meta.requirement,
			Type:        meta.typ,
			HasDefault:  state == valuePresent,
			Line:        number,
		})
	}
	if pending.line > 0 {
		report(pending.line, CodeOrphanAnnotation, Name{})
	}
	return c, diags
}
