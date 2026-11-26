package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const (
	internalPrefix = "gitdaily/api/internal/"
	taskModule     = "process/projecttasks"
	projectView    = "adapters/inbound/http/projectview"
)

func TestPackageBoundaries(t *testing.T) {
	walkProduction(t, func(pkg, file string, f *ast.File) {
		module, layer := businessLayer(pkg)
		if module != "" && layer == "" {
			t.Errorf("%s: production code belongs to api, application, domain, or a named adapter", file)
		}
		for _, imp := range f.Imports {
			dependency, _ := strconv.Unquote(imp.Path.Value)
			if !allowsImport(pkg, module, layer, dependency) {
				t.Errorf("%s: %s cannot import %s", file, pkg, dependency)
			}
		}
	})
}

func allowsImport(pkg, module, layer, imports string) bool {
	dep, local := strings.CutPrefix(imports, internalPrefix)
	if !local {
		first, _, _ := strings.Cut(dep, "/")
		stdlib := !strings.Contains(first, ".")
		switch layer {
		case "api", "domain":
			return stdlib && !transportOrStorage(dep)
		case "application":
			return (stdlib && !transportOrStorage(dep)) || under(dep, "golang.org/x/sync")
		case "adapters/http", "adapters/jobs":
			return !storage(dep)
		}
		if under(pkg, "contracts") || pkg == projectView {
			return stdlib && !transportOrStorage(dep)
		}
		return true
	}

	depModule, depLayer := businessLayer(dep)
	if under(pkg, "platform") {
		return under(dep, "platform")
	}
	if under(pkg, "contracts") {
		return under(dep, "contracts")
	}
	if pkg == "adapters/inbound/http" {
		return depLayer == "adapters/http" || under(dep, "platform/httpx") || dep == projectView
	}
	if pkg == projectView {
		return dep == "contexts/catalog/api"
	}
	if under(pkg, "adapters/outbound") {
		return under(dep, "contracts") || under(dep, "platform")
	}
	if module == "" {
		return true
	}
	switch layer {
	case "domain":
		return depModule == module && depLayer == "domain"
	case "api":
		return depLayer == "api" || under(dep, "contracts")
	case "application":
		return depLayer == "api" || under(dep, "contracts") ||
			(depModule == module && (depLayer == "application" || depLayer == "domain")) ||
			dep == taskModule+"/application" ||
			(module == "contexts/identity/stars" && dep == "contexts/identity/auth/application")
	}
	if strings.HasPrefix(layer, "adapters/") {
		if depLayer == "api" || under(dep, "contracts") ||
			(depModule == module && (depLayer == "application" || depLayer == "domain")) {
			return true
		}
		switch layer {
		case "adapters/http":
			return dep == projectView || under(dep, "platform/httpx")
		case "adapters/postgres":
			// Task bookkeeping and business writes share one database transaction.
			return under(dep, "platform/postgres") || dep == taskModule+"/adapters/postgres" || dep == taskModule+"/application" ||
				(module == "contexts/content/readme" && dep == module+"/adapters/renderer")
		case "adapters/jobs":
			return false
		default:
			return under(dep, "platform")
		}
	}
	return false
}

func businessLayer(pkg string) (module, layer string) {
	parts := strings.Split(pkg, "/")
	switch {
	case len(parts) >= 3 && parts[0] == "contexts":
		if parts[2] == "api" {
			return strings.Join(parts[:2], "/"), "api"
		}
		module, parts = strings.Join(parts[:3], "/"), parts[3:]
	case under(pkg, taskModule):
		module, parts = taskModule, parts[2:]
	default:
		return "", ""
	}
	if len(parts) > 1 && parts[0] == "adapters" {
		return module, strings.Join(parts[:2], "/")
	}
	if len(parts) > 0 && (parts[0] == "domain" || parts[0] == "application") {
		return module, parts[0]
	}
	return module, ""
}

func under(pkg, parent string) bool {
	return pkg == parent || strings.HasPrefix(pkg, parent+"/")
}

func storage(pkg string) bool {
	return under(pkg, "database/sql") || under(pkg, "gorm.io") || under(pkg, "github.com/jackc/pgx") ||
		under(pkg, "github.com/redis") || under(pkg, "github.com/lib/pq")
}

func transportOrStorage(pkg string) bool {
	return under(pkg, "net/http") || storage(pkg)
}

func TestTransportAndPersistenceModels(t *testing.T) {
	walkProduction(t, func(pkg, file string, f *ast.File) {
		_, layer := businessLayer(pkg)
		core := layer == "domain" || layer == "application" || layer == "api" || under(pkg, "contracts")
		ast.Inspect(f, func(node ast.Node) bool {
			if typ, ok := node.(*ast.TypeSpec); ok && strings.HasSuffix(file, "persistence_model.go") && typ.Name.IsExported() {
				t.Errorf("%s: persistence type %s must stay private", file, typ.Name)
			}
			if field, ok := node.(*ast.Field); ok && field.Tag != nil {
				raw, _ := strconv.Unquote(field.Tag.Value)
				tag := reflect.StructTag(raw)
				_, json := tag.Lookup("json")
				_, gorm := tag.Lookup("gorm")
				if (core && (json || gorm)) || (gorm && layer != "adapters/postgres") {
					t.Errorf("%s: protocol and table tags belong to their respective adapters", file)
				}
			}
			return true
		})
		if layer == "adapters/http" {
			checkHTTPDTOs(t, file, f)
		}
	})
	if _, err := os.Stat(filepath.Join("..", "platform", "postgres", "queries")); !os.IsNotExist(err) {
		t.Fatal("business queries must live with their owning modules")
	}
}

func checkHTTPDTOs(t *testing.T, file string, f *ast.File) {
	t.Helper()
	core := map[string]bool{}
	for _, imp := range f.Imports {
		dependency, _ := strconv.Unquote(imp.Path.Value)
		_, layer := businessLayer(strings.TrimPrefix(dependency, internalPrefix))
		if layer == "application" || layer == "api" || layer == "domain" {
			name := path.Base(dependency)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			core[name] = true
			if layer == "api" && imp.Name == nil {
				core[path.Base(path.Dir(dependency))+"api"] = true
			}
		}
	}
	ast.Inspect(f, func(node ast.Node) bool {
		typ, ok := node.(*ast.TypeSpec)
		if !ok || !(strings.HasSuffix(typ.Name.Name, "Response") || strings.HasSuffix(typ.Name.Name, "Request")) {
			return true
		}
		ast.Inspect(typ.Type, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if parent, ok := selector.X.(*ast.Ident); ok && core[parent.Name] {
					t.Errorf("%s: HTTP DTO %s exposes business type %s", file, typ.Name, selector.Sel)
				}
			}
			return true
		})
		return false
	})
}

func TestRouterDependsOnHandlers(t *testing.T) {
	router := filepath.Join("..", "adapters", "inbound", "http", "router.go")
	f, err := parser.ParseFile(token.NewFileSet(), router, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(f, func(node ast.Node) bool {
		typ, ok := node.(*ast.TypeSpec)
		if !ok || typ.Name.Name != "Handlers" {
			return true
		}
		found = true
		structure, ok := typ.Type.(*ast.StructType)
		if !ok {
			t.Fatal("router Handlers must be an explicit struct")
		}
		for _, field := range structure.Fields.List {
			if pointer, ok := field.Type.(*ast.StarExpr); ok {
				if selector, ok := pointer.X.(*ast.SelectorExpr); ok && strings.HasSuffix(selector.Sel.Name, "Handler") {
					continue
				}
			}
			t.Errorf("router dependency must be a handler: %v", field.Names)
		}
		return false
	})
	if !found {
		t.Fatal("router must declare its Handlers")
	}
}

func walkProduction(t *testing.T, visit func(pkg, file string, f *ast.File)) {
	t.Helper()
	err := filepath.WalkDir("..", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		pkg, err := filepath.Rel("..", filepath.Dir(file))
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			return err
		}
		visit(filepath.ToSlash(pkg), file, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
