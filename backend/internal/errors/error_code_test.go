package errors

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestCatalogIntegrity keeps the catalog internally consistent.
func TestCatalogIntegrity(t *testing.T) {
	names := make(map[string]int, len(catalog))
	validRetryability := map[string]bool{"never": true, "safe": true, "contextual": true}
	for code, entry := range catalog {
		if entry.Code != code {
			t.Errorf("catalog[%d].Code = %d, want %d", code, entry.Code, code)
		}
		if entry.Name == "" || entry.Message == "" || entry.Domain == "" {
			t.Errorf("catalog[%d] has an empty field: %+v", code, entry)
		}
		if !validRetryability[entry.Retryability] {
			t.Errorf("catalog[%d].Retryability = %q, want never|safe|contextual", code, entry.Retryability)
		}
		if prev, dup := names[entry.Name]; dup {
			t.Errorf("duplicate name %q for codes %d and %d", entry.Name, prev, code)
		}
		names[entry.Name] = code
	}
}

// TestCatalogCoversDeclaredConstants ensures every declared code constant has a
// catalog entry: adding a constant without its entry fails here instead of at runtime.
func TestCatalogCoversDeclaredConstants(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "error_code.go", nil, 0)
	if err != nil {
		t.Fatalf("parse error_code.go: %v", err)
	}
	constCount := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if !strings.HasPrefix(name.Name, "Code") || i >= len(value.Values) {
					continue
				}
				lit, ok := value.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.INT {
					continue
				}
				code, err := strconv.Atoi(lit.Value)
				if err != nil {
					continue
				}
				constCount++
				if _, exists := catalog[code]; !exists {
					t.Errorf("%s = %d has no catalog entry", name.Name, code)
				}
			}
		}
	}
	if constCount == 0 {
		t.Fatal("no code constants found in error_code.go")
	}
}

var codeConstPattern = regexp.MustCompile(`^Code[A-Z]`)

// TestNoNumericErrorCodesOutsideCatalog forbids declaring numeric error codes
// outside this package: codes must stay in one segment-owned catalog.
func TestNoNumericErrorCodesOutsideCatalog(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve backend root: %v", err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", "vendor", ".git", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(path), "/internal/errors/") {
			return nil
		}
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", path, parseErr)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.ValueSpec:
				for i, name := range n.Names {
					lit, ok := intLiteral(n, i)
					if ok && codeConstPattern.MatchString(name.Name) {
						t.Errorf("%s: numeric error code %s = %s must live in internal/errors", path, name.Name, lit.Value)
					}
				}
			case *ast.KeyValueExpr:
				key, ok := n.Key.(*ast.Ident)
				if !ok || key.Name != "Code" {
					return true
				}
				lit, ok := n.Value.(*ast.BasicLit)
				if !ok || lit.Kind != token.INT {
					return true
				}
				code, convErr := strconv.Atoi(lit.Value)
				if convErr == nil && code >= 1000 && code < 8000 {
					t.Errorf("%s: literal business error code %s must use internal/errors constants", path, lit.Value)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk backend: %v", err)
	}
}

func intLiteral(spec *ast.ValueSpec, index int) (*ast.BasicLit, bool) {
	if index >= len(spec.Values) {
		return nil, false
	}
	lit, ok := spec.Values[index].(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return nil, false
	}
	return lit, true
}
