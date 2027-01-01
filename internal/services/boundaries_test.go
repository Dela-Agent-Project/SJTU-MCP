package services_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

// Existing dependencies between services must stay explicit. The root package
// assembles clients. Production services must never import it or test helpers.
var serviceImports = map[string][]string{
	"teaching":  {"jwc"},
	"bus":       {"campuslife"},
	"dining":    {"campuslife"},
	"gates":     {"campuslife"},
	"sports":    {"campuslife"},
	"notices":   {"graduate", "jwc", "logistics", "news"},
	"templates": {"graduate", "jwc"},
	"lectures":  {"news"},
}

func TestServiceBoundaries(t *testing.T) {
	public := map[string]bool{"shared": true, "account": false, "campuslife": true}
	for _, service := range append(services.PublicServices(), services.DirectoryService()) {
		public[string(service.ID)] = true
	}
	for _, service := range services.AccountServices() {
		public[string(service.ID)] = false
	}

	// Parse all platforms' production files. A dependency in a Windows-only file
	// should also be checked by the Linux job.
	fset := token.NewFileSet()
	seen := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		// Test cases and servicetest intentionally use fake keyrings and clients
		// from multiple services. No production file may import those helpers.
		dir := filepath.Dir(path)
		if entry.IsDir() || dir == "servicetest" || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		isPublic, known := public[dir]
		if dir != "." && !known {
			t.Errorf("%s: unknown service package, check service catalog", path)
			return nil
		}
		seen[dir] = true
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		checkImports(t, fset, file, dir, isPublic)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir := range public {
		if !seen[dir] {
			t.Errorf("missing implementation in internal/services/%s", dir)
		}
	}
}

func checkImports(t *testing.T, fset *token.FileSet, file *ast.File, dir string, public bool) {
	const internal = "github.com/Dela-Agent-Project/sjtu-mcp/internal/"
	for _, imp := range file.Imports {
		dep, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(dep, internal) {
			continue
		}
		if dir == "." {
			// The root assembles all services and manages their logins.
			if dep == internal+"services/servicetest" {
				t.Errorf("%s: servicetest is only for tests", fset.Position(imp.Pos()))
			}
			continue
		}
		if dep == internal+"core" {
			name := "core"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "." || name == "_" {
				t.Errorf("%s: import core by name", fset.Position(imp.Pos()))
			}
			checkCoreReferences(t, fset, file, name, dir, public)
			continue
		}
		target, ok := strings.CutPrefix(dep, internal+"services/")
		if ok && (target == "shared" || !public && target == "account" || slices.Contains(serviceImports[dir], target)) {
			continue
		}
		t.Errorf("%s: %s cannot depend on %s", fset.Position(imp.Pos()), dir, dep)
	}
}

// Check the actual credential entry points without cataloging every core helper.
// This catches accidental cross-service access, not malicious in-process code.
func checkCoreReferences(t *testing.T, fset *token.FileSet, file *ast.File, alias, dir string, public bool) {
	coreName := func(expr ast.Expr) string {
		if sel, ok := expr.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == alias {
				return sel.Sel.Name
			}
		}
		return ""
	}
	for n := range ast.Preorder(file) {
		switch node := n.(type) {
		case *ast.SelectorExpr:
			name := coreName(node)
			if name == "DefaultStore" || name == "Store" && dir != "account" || name == "WithTeachingSession" && dir != "teaching" {
				t.Errorf("%s: %s cannot use core.%s", fset.Position(node.Pos()), dir, name)
			}
		case *ast.CallExpr:
			if coreName(node.Fun) == "WithCredential" && (public || len(node.Args) < 3 || !strings.EqualFold(coreName(node.Args[2]), "Service"+dir)) {
				t.Errorf("%s: %s cannot read this credential", fset.Position(node.Pos()), dir)
			}
		}
	}
}
