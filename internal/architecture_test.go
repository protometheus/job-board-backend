package internal_test

// Enforces the clean-architecture dependency rule (see CLAUDE.md):
//
//	domain   → (nothing internal)
//	usecase  → domain
//	adapter  → usecase, domain (never another adapter)
//	config   → (nothing internal)
//	cmd      → anything (composition root)
//
// It parses import statements, so it runs without building or network access.

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/protometheus/claude-poc-backend/"

// allowed maps a layer (path prefix under internal/) to the internal layers it may import.
var allowed = map[string][]string{
	"domain":  {},
	"usecase": {"internal/domain"},
	"adapter": {"internal/domain", "internal/usecase"},
	"config":  {},
}

// forbiddenStdlib keeps I/O out of the inner layers.
var forbiddenStdlib = map[string][]string{
	"domain":  {"net/http", "database/sql", "os", "io/fs", "encoding/xml"},
	"usecase": {"net/http", "database/sql", "os", "encoding/xml"},
}

func TestDependencyRule(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		layer := strings.Split(filepath.ToSlash(path), "/")[0]
		rules, known := allowed[layer]
		if !known {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		myPkg := filepath.ToSlash(filepath.Dir(path))
		for _, imp := range file.Imports {
			ip := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range forbiddenStdlib[layer] {
				if ip == bad {
					t.Errorf("%s: layer %q must not import %q (no I/O in inner layers)", path, layer, ip)
				}
			}
			if !strings.HasPrefix(ip, module) {
				continue
			}
			target := strings.TrimPrefix(ip, module)
			if strings.HasPrefix(target, "cmd/") {
				t.Errorf("%s: nothing may import the composition root %q", path, target)
				continue
			}
			if target == "internal/"+myPkg || isAllowed(target, rules) {
				continue
			}
			t.Errorf("%s: layer %q must not import %q", path, layer, target)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isAllowed(target string, rules []string) bool {
	for _, r := range rules {
		if target == r || strings.HasPrefix(target, r+"/") {
			return true
		}
	}
	return false
}
