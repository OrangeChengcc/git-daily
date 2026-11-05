package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Check source files rather than package imports: each business package contains
// both application code and its adapters, but their responsibilities stay distinct.
func TestLayerBoundaries(t *testing.T) {
	modules := []string{"auth", "favorites", "projects", "readme", "search", "site", "stars", "statistics"}
	for _, module := range modules {
		entries, err := os.ReadDir(filepath.Join("..", module))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join("..", module, name)
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			handler := name == "handler.go" || strings.HasSuffix(name, "_handler.go")
			application := name == "service.go" || strings.HasSuffix(name, "_service.go") || name == "scheduler.go" || strings.HasSuffix(name, "_scheduler.go")
			model := name == "model.go" || strings.HasSuffix(name, "_model.go") || name == "interfaces.go" || strings.HasSuffix(name, "_interfaces.go")
			for _, imp := range f.Imports {
				dependency, _ := strconv.Unquote(imp.Path.Value)
				storage := strings.HasPrefix(dependency, "github.com/jackc/pgx/") || strings.HasPrefix(dependency, "github.com/redis/") || dependency == "database/sql" || strings.Contains(dependency, "/platform/")
				if (handler || application || model) && storage {
					t.Errorf("%s imports storage implementation %s; use a repository/cache port", path, dependency)
				}
				if application && (dependency == "net/http" || strings.Contains(dependency, "go-chi/chi")) {
					t.Errorf("%s imports HTTP transport %s; put transport in a handler", path, dependency)
				}
			}
			if !handler && !application {
				continue
			}
			ast.Inspect(f, func(node ast.Node) bool {
				field, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if field.Sel.Name == "queries" || field.Sel.Name == "pool" {
					t.Errorf("%s accesses %s directly; use a repository port", path, field.Sel.Name)
				}
				if handler {
					if id, ok := field.X.(*ast.Ident); ok && id.Name == "h" && (field.Sel.Name == "store" || field.Sel.Name == "repository") {
						t.Errorf("%s bypasses its service via h.%s", path, field.Sel.Name)
					}
				}
				return true
			})
		}
	}
}

func TestRouterDependsOnHandlers(t *testing.T) {
	path := filepath.Join("..", "server", "router.go")
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(node ast.Node) bool {
		typ, ok := node.(*ast.TypeSpec)
		if !ok || typ.Name.Name != "Handlers" {
			return true
		}
		fields := typ.Type.(*ast.StructType).Fields.List
		for _, field := range fields {
			pointer, ok := field.Type.(*ast.StarExpr)
			if !ok {
				t.Errorf("router dependency must be a handler: %v", field.Names)
				continue
			}
			selector, ok := pointer.X.(*ast.SelectorExpr)
			if !ok || !strings.HasSuffix(selector.Sel.Name, "Handler") {
				t.Errorf("router dependency must be a handler: %v", field.Names)
			}
		}
		return false
	})
}
