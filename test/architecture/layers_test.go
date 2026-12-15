// Package architecture enforces the layer dependency rules described in
// docs/architecture.md. A violation fails `go test ./...` in CI.
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "ape-control-plane/"

// rule describes what packages under a path prefix may import from this module.
type rule struct {
	layer   string   // module-relative path prefix, e.g. internal/domain
	allowed []string // module-relative prefixes it may import
	// thirdParty lists external import prefixes allowed for the layer; nil means any.
	thirdParty []string
}

var rules = []rule{
	{
		layer:      "internal/domain",
		allowed:    []string{"internal/domain"},
		thirdParty: []string{"github.com/google/uuid"},
	},
	{
		layer:      "internal/application",
		allowed:    []string{"internal/domain", "internal/application"},
		thirdParty: []string{"github.com/google/uuid"},
	},
	{
		layer:   "internal/infrastructure",
		allowed: []string{"internal/domain", "internal/application/port", "internal/infrastructure", "migrations"},
	},
	{
		layer: "internal/interfaces",
		allowed: []string{
			"internal/domain", "internal/application", "internal/interfaces", "api/openapi",
			// Message contracts (topic names and payload types) are shared with the publisher.
			"internal/infrastructure/messaging/kafka",
		},
	},
}

func TestLayerDependencies(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	err = filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		pkg := filepath.ToSlash(filepath.Dir(rel))
		r, ok := ruleFor(pkg)
		if !ok {
			return nil // bootstrap is the composition root and may import anything
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, spec := range f.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if msg := r.violation(imp); msg != "" {
				t.Errorf("%s imports %q: %s", rel, imp, msg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no source files checked")
	}
}

func ruleFor(pkg string) (rule, bool) {
	for _, r := range rules {
		if pkg == r.layer || strings.HasPrefix(pkg, r.layer+"/") {
			return r, true
		}
	}
	return rule{}, false
}

func (r rule) violation(imp string) string {
	if local, ok := strings.CutPrefix(imp, module); ok {
		if !hasPrefix(local, r.allowed) {
			return r.layer + " may only import " + strings.Join(r.allowed, ", ")
		}
		return ""
	}
	isStdlib := !strings.Contains(strings.Split(imp, "/")[0], ".")
	if isStdlib || r.thirdParty == nil || hasPrefix(imp, r.thirdParty) {
		return ""
	}
	return r.layer + " must not depend on third-party package (allowed: " + strings.Join(r.thirdParty, ", ") + ")"
}

func hasPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}
