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
	modules := []string{"auth", "favorites", "projects", "readme", "search", "site", "stars", "statistics", "daily", "trending", "top100", "description", "projecttasks"}
	for _, module := range modules {
		entries, err := os.ReadDir(filepath.Join("..", module))
		if err != nil {
			t.Fatal(err)
		}
		privateTypes := persistenceTypes(t, filepath.Join("..", module))
		httpTypes := fileTypes(t, filepath.Join("..", module), func(name string) bool {
			return name == "handler.go" || strings.HasSuffix(name, "_handler.go")
		})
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
			persistence := name == "persistence_model.go" || strings.HasSuffix(name, "_persistence_model.go")
			model := !persistence && (name == "model.go" || strings.HasSuffix(name, "_model.go") || name == "interfaces.go" || strings.HasSuffix(name, "_interfaces.go"))
			for _, imp := range f.Imports {
				dependency, _ := strconv.Unquote(imp.Path.Value)
				storage := strings.HasPrefix(dependency, "github.com/jackc/pgx/") || strings.HasPrefix(dependency, "github.com/redis/") || strings.HasPrefix(dependency, "gorm.io/") || dependency == "github.com/lib/pq" || dependency == "database/sql" || strings.Contains(dependency, "/platform/")
				if (handler || application || model) && storage {
					t.Errorf("%s imports storage implementation %s; use a repository/cache port", path, dependency)
				}
				if application && (dependency == "net/http" || strings.Contains(dependency, "gin-gonic/gin") || dependency == "gitdaily/api/internal/httpx") {
					t.Errorf("%s imports HTTP transport %s; put transport in a handler", path, dependency)
				}
			}
			ast.Inspect(f, func(node ast.Node) bool {
				if field, ok := node.(*ast.Field); ok && field.Tag != nil {
					tag, _ := strconv.Unquote(field.Tag.Value)
					if strings.Contains(tag, "gorm:") && !persistence {
						t.Errorf("%s contains a GORM mapping outside persistence_model.go", path)
					}
					if (model || application) && strings.Contains(tag, "json:") {
						t.Errorf("%s contains JSON wire fields; move them to an HTTP DTO, cache record or client payload", path)
					}
				}
				if handler || application || model {
					if id, ok := node.(*ast.Ident); ok && privateTypes[id.Name] {
						t.Errorf("%s uses private persistence type %s; convert it in Repository", path, id.Name)
					}
				}
				if !handler {
					if id, ok := node.(*ast.Ident); ok && httpTypes[id.Name] {
						t.Errorf("%s depends on HTTP DTO %s; use business data and convert at the handler boundary", path, id.Name)
					}
				}
				return true
			})
			if !handler && !application {
				continue
			}
			ast.Inspect(f, func(node ast.Node) bool {
				field, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if field.Sel.Name == "queries" || field.Sel.Name == "pool" || field.Sel.Name == "database" {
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

// Projects contains independent business subpackages. Keep their transport
// and application layers subject to the same boundaries as top-level modules.
func TestProjectBusinessSubpackages(t *testing.T) {
	subpackages := []string{"daily", "top100", "trending"}
	for _, subpackage := range subpackages {
		directory := filepath.Join("..", subpackage)
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]bool{}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
				files[entry.Name()] = true
			}
		}
		for _, required := range []string{"handler.go", "service.go", "model.go", "interfaces.go"} {
			if !files[required] {
				t.Errorf("internal/%s must expose %s as its reading entry", subpackage, required)
			}
		}
		for name := range files {
			path := filepath.Join(directory, name)
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			handler := name == "handler.go" || strings.HasSuffix(name, "_handler.go")
			application := name == "service.go" || strings.HasSuffix(name, "_service.go") || name == "scheduler.go" || strings.HasSuffix(name, "_scheduler.go")
			for _, imp := range f.Imports {
				dependency, _ := strconv.Unquote(imp.Path.Value)
				storage := strings.HasPrefix(dependency, "github.com/jackc/pgx/") || strings.HasPrefix(dependency, "github.com/redis/") || strings.HasPrefix(dependency, "gorm.io/") || dependency == "database/sql"
				if (handler || application) && storage {
					t.Errorf("%s imports storage implementation %s; use the projects Catalog port", path, dependency)
				}
				if application && (dependency == "net/http" || strings.Contains(dependency, "gin-gonic/gin")) {
					t.Errorf("%s imports HTTP transport %s; keep transport in handler.go", path, dependency)
				}
			}
		}
	}
}

func fileTypes(t *testing.T, directory string, include func(string) bool) map[string]bool {
	t.Helper()
	types := map[string]bool{}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !include(entry.Name()) {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range f.Decls {
			if general, ok := declaration.(*ast.GenDecl); ok {
				for _, spec := range general.Specs {
					if typ, ok := spec.(*ast.TypeSpec); ok {
						types[typ.Name.Name] = true
					}
				}
			}
		}
	}
	return types
}

func TestHTTPModulesSeparateTransportAndBusinessData(t *testing.T) {
	modules := []string{"auth", "favorites", "projects", "readme", "search", "site", "statistics"}
	businessTypes := map[string]bool{}
	for _, module := range modules {
		for name := range fileTypes(t, filepath.Join("..", module), func(name string) bool {
			return !strings.Contains(name, "persistence") && (name == "model.go" || strings.HasSuffix(name, "_model.go"))
		}) {
			businessTypes[name] = true
		}
	}
	for _, module := range modules {
		if _, err := os.Stat(filepath.Join("..", module, "handler.go")); err != nil {
			t.Errorf("HTTP module %s needs a handler.go reading entry: %v", module, err)
		}
		files, err := filepath.Glob(filepath.Join("..", module, "*handler.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(node ast.Node) bool {
				if structure, ok := node.(*ast.StructType); ok {
					for _, field := range structure.Fields.List {
						ast.Inspect(field.Type, func(node ast.Node) bool {
							if id, ok := node.(*ast.Ident); ok && businessTypes[id.Name] {
								t.Errorf("%s embeds business type %s in an HTTP DTO; define an explicit response representation", path, id.Name)
							}
							return true
						})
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

// Private table and query types cannot become cross-module API contracts.
func persistenceTypes(t *testing.T, directory string) map[string]bool {
	t.Helper()
	result := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(directory, "*persistence_model.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			if typ, ok := node.(*ast.TypeSpec); ok {
				result[typ.Name.Name] = true
				if typ.Name.IsExported() {
					t.Errorf("%s exports persistence type %s", path, typ.Name.Name)
				}
			}
			return true
		})
	}
	return result
}

func TestPlatformContainsOnlyInfrastructure(t *testing.T) {
	modules := []string{"auth", "favorites", "projects", "readme", "search", "site", "stars", "statistics"}
	err := filepath.WalkDir(filepath.Join("..", "platform"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			dependency, _ := strconv.Unquote(imp.Path.Value)
			for _, module := range modules {
				if dependency == "gitdaily/api/internal/"+module || strings.HasPrefix(dependency, "gitdaily/api/internal/"+module+"/") {
					t.Errorf("%s depends on business module %s", path, module)
				}
			}
		}
		ast.Inspect(f, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && field.Tag != nil {
				tag, _ := strconv.Unquote(field.Tag.Value)
				if strings.Contains(tag, "gorm:") {
					t.Errorf("%s contains a business table mapping; move it into its module", path)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("..", "platform", "postgres", "queries")); !os.IsNotExist(err) {
		t.Fatal("business queries must live with their owning modules")
	}
}
