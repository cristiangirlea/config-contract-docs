package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestCapabilityBoundary keeps network, process and environment access out of
// the shipped code: new imports and new uses of package os need a review here.
func TestCapabilityBoundary(t *testing.T) {
	allowedImports := []string{
		"bytes",
		"encoding/json",
		"errors",
		"flag",
		"fmt",
		"github.com/cristiangirlea/config-contract-docs/internal/contract",
		"github.com/cristiangirlea/config-contract-docs/internal/source",
		"io",
		"os",
		"slices",
		"strings",
		"unicode/utf8",
	}
	allowedOS := []string{"Args", "Exit", "Lstat", "Open", "SameFile", "Stderr", "Stdout"}

	var files []string
	for _, pattern := range []string{"*.go", "../../internal/*/*.go"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range matches {
			if !strings.HasSuffix(file, "_test.go") {
				files = append(files, file)
			}
		}
	}
	// One command file, eight in internal/contract, one in internal/source.
	if len(files) != 10 {
		t.Fatalf("found %d source files, want 10: %v", len(files), files)
	}

	for _, file := range files {
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range tree.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil || spec.Name != nil || !slices.Contains(allowedImports, path) {
				t.Errorf("%s: import %s is not allowed", file, spec.Path.Value)
			}
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if ok && pkg.Name == "os" && !slices.Contains(allowedOS, sel.Sel.Name) {
				t.Errorf("%s: os.%s is not allowed", file, sel.Sel.Name)
			}
			return true
		})
	}
}
