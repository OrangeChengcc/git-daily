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
	taskModule     = "scheduling/projecttasks"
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
		case "domain", "contracts":
			return stdlib && !transportOrStorage(dep)
		case "application":
			return (stdlib && !transportOrStorage(dep)) || under(dep, "golang.org/x/sync")
		case "adapters/inbound/http", "adapters/inbound/jobs":
			return !storage(dep)
		}
		if under(pkg, "contracts") || under(pkg, "shared") || pkg == projectView {
			return stdlib && !transportOrStorage(dep)
		}
		return true
	}

	if under(pkg, "platform") {
		return under(dep, "platform")
	}
	if under(pkg, "contracts") || under(pkg, "shared") {
		return false
	}
	if under(dep, "contracts/github") || under(dep, "shared/github") {
		return true
	}
	if pkg == projectView {
		return dep == "contexts/catalog/contracts"
	}
	if pkg == "adapters/inbound/http" {
		return depLayer(dep) == "adapters/inbound/http" || under(dep, "platform/httpx") || dep == projectView
	}
	if under(pkg, "adapters/outbound/githubapi") {
		return depLayer(dep) == "contracts" || under(dep, "platform")
	}

	depModule, depLayer := businessLayer(dep)
	if module == "" {
		return true
	}
	switch layer {
	case "domain":
		return depModule == module && depLayer == "domain"
	case "contracts":
		return under(dep, "shared")
	case "application":
		return depLayer == "contracts" ||
			(depModule == module && (depLayer == "application" || depLayer == "domain")) ||
			dep == taskModule+"/application"
	}
	if strings.HasPrefix(layer, "adapters/") {
		if depLayer == "contracts" ||
			(depModule == module && (depLayer == "application" || depLayer == "domain")) {
			return true
		}
		switch layer {
		case "adapters/inbound/http":
			return dep == projectView || under(dep, "platform/httpx")
		case "adapters/inbound/jobs":
			return under(dep, "platform")
		case "adapters/outbound/postgres", "adapters/postgres":
			return under(dep, "platform/postgres") || dep == taskModule+"/adapters/postgres" || dep == taskModule+"/application"
		case "adapters/outbound/redis", "adapters/outbound/upstream":
			return under(dep, "platform")
		case "adapters/river":
			return under(dep, "platform")
		case "adapters/outbound/renderer":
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
	case len(parts) >= 2 && parts[0] == "contexts":
		module, parts = strings.Join(parts[:2], "/"), parts[2:]
	case under(pkg, taskModule):
		module = taskModule
		parts = strings.Split(strings.TrimPrefix(strings.TrimPrefix(pkg, taskModule), "/"), "/")
	default:
		return "", ""
	}
	if len(parts) == 0 {
		return module, ""
	}
	switch parts[0] {
	case "domain", "application", "contracts":
		return module, parts[0]
	}
	if parts[0] == "adapters" {
		if len(parts) > 1 && (parts[1] == "inbound" || parts[1] == "outbound") && len(parts) > 2 {
			return module, strings.Join(parts[:3], "/")
		}
		if len(parts) > 1 {
			return module, strings.Join(parts[:2], "/")
		}
	}
	return module, ""
}

func depLayer(pkg string) string {
	_, layer := businessLayer(pkg)
	return layer
}

func under(pkg, parent string) bool {
	return pkg == parent || strings.HasPrefix(pkg, parent+"/")
}

func storage(pkg string) bool {
	return under(pkg, "database/sql") || under(pkg, "gorm.io") || under(pkg, "github.com/jackc/pgx") ||
		under(pkg, "github.com/redis")
}

func transportOrStorage(pkg string) bool {
	return under(pkg, "net/http") || storage(pkg)
}

func TestTransportAndPersistenceModels(t *testing.T) {
	walkProduction(t, func(pkg, file string, f *ast.File) {
		_, layer := businessLayer(pkg)
		core := layer == "domain" || layer == "application" || layer == "contracts" || under(pkg, "contracts") || under(pkg, "shared")
		ast.Inspect(f, func(node ast.Node) bool {
			if typ, ok := node.(*ast.TypeSpec); ok && strings.HasSuffix(file, "persistence_model.go") && typ.Name.IsExported() {
				t.Errorf("%s: persistence type %s must stay private", file, typ.Name)
			}
			if field, ok := node.(*ast.Field); ok && field.Tag != nil {
				raw, _ := strconv.Unquote(field.Tag.Value)
				tag := reflect.StructTag(raw)
				_, json := tag.Lookup("json")
				_, gorm := tag.Lookup("gorm")
				if (core && (json || gorm)) || (gorm && layer != "adapters/outbound/postgres" && layer != "adapters/postgres") {
					t.Errorf("%s: protocol and table tags belong to their respective adapters", file)
				}
			}
			return true
		})
		if layer == "adapters/inbound/http" {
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
		dep := strings.TrimPrefix(dependency, internalPrefix)
		_, layer := businessLayer(dep)
		if layer == "application" || layer == "contracts" || layer == "domain" || under(dep, "shared") {
			name := path.Base(dependency)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			core[name] = true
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
