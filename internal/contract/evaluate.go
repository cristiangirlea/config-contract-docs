package contract

// Evaluate checks the parsed inputs and returns the authoritative contract.
// At least one input must be non-nil. The schema wins when both are given.
func Evaluate(env, schema *Contract) (Contract, []Diagnostic) {
	primary, source := env, SourceEnv
	if schema != nil {
		primary, source = schema, SourceSchema
	}
	diags := checkMetadata(*primary, source)
	if env != nil && schema != nil && !env.Truncated && !schema.Truncated {
		diags = append(diags, compare(*env, *schema)...)
	}
	return *primary, diags
}

func checkMetadata(c Contract, source Source) []Diagnostic {
	var diags []Diagnostic
	if len(c.Keys) == 0 && !c.Truncated {
		diags = append(diags, Diagnostic{Source: source, Code: CodeNoKeys})
	}
	for _, k := range c.Keys {
		report := func(code Code) {
			diags = append(diags, Diagnostic{Source: source, Line: k.Line, Code: code, Key: k.Name})
		}
		if k.Requirement == "" && k.Type == "" {
			report(CodeUndocumentedKey)
			continue
		}
		if k.Requirement == "" {
			report(CodeMissingRequirement)
		}
		switch k.Type {
		case "":
			report(CodeMissingType)
		case TypeUnknown:
			report(CodeUnknownType)
		}
	}
	return diags
}

// compare checks a .env.example against the schema. Optional schema keys may be
// left out of .env.example, and annotations there may be omitted.
func compare(env, schema Contract) []Diagnostic {
	var diags []Diagnostic
	declared := schema.index()
	for _, k := range env.Keys {
		report := func(code Code) {
			diags = append(diags, Diagnostic{Source: SourceEnv, Line: k.Line, Code: code, Key: k.Name})
		}
		want, ok := declared[k.Name]
		if !ok {
			report(CodeUndeclaredKey)
			continue
		}
		if k.Type == TypeUnknown {
			report(CodeUnknownType)
			continue
		}
		if (k.Requirement != "" && k.Requirement != want.Requirement) ||
			(k.Type != "" && k.Type != want.Type) {
			report(CodeMetadataMismatch)
		}
	}
	present := env.index()
	for _, k := range schema.Keys {
		if _, ok := present[k.Name]; !ok && k.Requirement == Required {
			diags = append(diags, Diagnostic{Source: SourceEnv, Code: CodeMissingKey, Key: k.Name})
		}
	}
	return diags
}
