package contract

import (
	"encoding/json"
	"errors"
	"strings"
)

// errShape aborts a schema walk. It carries no detail because encoding/json
// errors can quote the input.
var errShape = errors.New("schema shape")

type schemaParser struct {
	text  string
	dec   *json.Decoder
	seen  map[Name]bool
	keys  []Key
	diags []Diagnostic
}

// ParseSchema reads a key-only JSON schema. The walk is token based so that
// repeated, misspelled and value-bearing fields are rejected, which
// json.Unmarshal would partly accept.
func ParseSchema(data []byte) (Contract, []Diagnostic) {
	text, ok := decodeText(data)
	if !ok {
		return Contract{Truncated: true}, []Diagnostic{{Source: SourceSchema, Code: CodeInvalidEncoding}}
	}

	var document json.RawMessage
	if err := json.Unmarshal([]byte(text), &document); err != nil {
		line := 0
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			line = lineAt(text, syntax.Offset)
		}
		return Contract{Truncated: true}, []Diagnostic{{Source: SourceSchema, Line: line, Code: CodeSchemaSyntax}}
	}

	p := &schemaParser{
		text: text,
		dec:  json.NewDecoder(strings.NewReader(text)),
		seen: make(map[Name]bool),
	}
	p.dec.UseNumber()
	if err := p.document(); err != nil {
		p.report(CodeSchemaShape, Name{})
		return Contract{Keys: p.keys, Truncated: true}, p.diags
	}
	return Contract{Keys: p.keys}, p.diags
}

func lineAt(text string, offset int64) int {
	if offset > int64(len(text)) {
		offset = int64(len(text))
	}
	return 1 + strings.Count(text[:offset], "\n")
}

func (p *schemaParser) line() int { return lineAt(p.text, p.dec.InputOffset()) }

func (p *schemaParser) report(code Code, name Name) {
	p.diags = append(p.diags, Diagnostic{Source: SourceSchema, Line: p.line(), Code: code, Key: name})
}

func (p *schemaParser) delim(want json.Delim) error {
	if tok, err := p.dec.Token(); err != nil || tok != want {
		return errShape
	}
	return nil
}

// object walks one JSON object. handle returns false for an unknown field.
func (p *schemaParser) object(handle func(field string) (bool, error)) error {
	if err := p.delim('{'); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for p.dec.More() {
		tok, err := p.dec.Token()
		field, isString := tok.(string)
		if err != nil || !isString {
			return errShape
		}
		known := false
		if !seen[field] {
			if known, err = handle(field); err != nil {
				return err
			}
		}
		seen[field] = true
		if !known {
			p.report(CodeSchemaField, Name{})
			var skipped json.RawMessage
			if err := p.dec.Decode(&skipped); err != nil {
				return errShape
			}
		}
	}
	return p.delim('}')
}

func (p *schemaParser) document() error {
	hasVersion, hasKeys := false, false
	err := p.object(func(field string) (bool, error) {
		switch field {
		case "version":
			hasVersion = true
			if tok, err := p.dec.Token(); err != nil || tok != json.Number("1") {
				return true, errShape
			}
			return true, nil
		case "keys":
			hasKeys = true
			if err := p.delim('['); err != nil {
				return true, err
			}
			for p.dec.More() {
				if err := p.key(); err != nil {
					return true, err
				}
			}
			return true, p.delim(']')
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if !hasVersion || !hasKeys {
		return errShape
	}
	return nil
}

func (p *schemaParser) key() error {
	var key Key
	hasName, validName := false, false
	err := p.object(func(field string) (bool, error) {
		switch field {
		case "name", "type", "required", "has_default":
		default:
			return false, nil
		}
		tok, err := p.dec.Token()
		if err != nil {
			return true, errShape
		}
		text, isString := tok.(string)
		flag, isBool := tok.(bool)
		switch {
		case field == "name" && isString:
			hasName = true
			key.Line = p.line()
			key.Name, validName = ParseName(text)
			if !validName {
				p.report(CodeInvalidName, Name{})
			}
		case field == "type" && isString:
			key.Type = parseType(text)
		case field == "required" && isBool:
			key.Requirement = Optional
			if flag {
				key.Requirement = Required
			}
		case field == "has_default" && isBool:
			key.HasDefault = flag
		default:
			return true, errShape
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if !hasName {
		return errShape
	}
	if !validName {
		return nil
	}
	if p.seen[key.Name] {
		p.diags = append(p.diags, Diagnostic{
			Source: SourceSchema, Line: key.Line, Code: CodeDuplicateKey, Key: key.Name,
		})
		return nil
	}
	p.seen[key.Name] = true
	p.keys = append(p.keys, key)
	return nil
}
