package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestAppDecouplingBoundary 静态守卫 rios-sim/app/... 的架构解耦红线：
//  1. 严禁导入任何终端或桌面 UI 框架（bubbletea / bubbles / lipgloss / wails）；
//  2. 严禁直写标准流（fmt.Print* / os.Stdin / os.Stdout / os.Stderr）；
//  3. 严禁底层包反向依赖上层包，以及同层业务域包横向耦合。
func TestAppDecouplingBoundary(t *testing.T) {
	forbiddenImportSubstrings := []string{
		"github.com/charmbracelet/bubbletea",
		"github.com/charmbracelet/bubbles",
		"github.com/charmbracelet/lipgloss",
		"github.com/wailsapp/wails",
	}

	// 允许的内部依赖白名单（单向分层）
	allowedInternalDeps := map[string]map[string]bool{
		"workspace":  {},
		"runtimeenv": {},
		"bootstrap":  {"rios-sim/app/runtimeenv": true, "rios-sim/app/workspace": true},
		"catalog":    {"rios-sim/app/runtimeenv": true},
		"account":    {"rios-sim/app/runtimeenv": true},
		"solver":     {"rios-sim/app/runtimeenv": true, "rios-sim/app/account": true, "rios-sim/app/workspace": true},
	}

	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		subpkg := filepath.Base(filepath.Dir(path))
		for _, imp := range f.Imports {
			impPath := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range forbiddenImportSubstrings {
				if strings.Contains(impPath, bad) {
					t.Errorf("%s 禁止导入 UI 框架包 %q", path, impPath)
				}
			}
			if strings.HasPrefix(impPath, "rios-sim/app/") {
				if allow, ok := allowedInternalDeps[subpkg]; ok && !allow[impPath] {
					t.Errorf("%s（包 %s）违反单向分层约束：禁止导入 %q", path, subpkg, impPath)
				}
			}
		}

		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if id.Name == "fmt" && strings.HasPrefix(sel.Sel.Name, "Print") {
				t.Errorf("%s 禁止直接调用 fmt.%s（请改用 EventSink 或返回值）", path, sel.Sel.Name)
			}
			if id.Name == "os" && (sel.Sel.Name == "Stdout" || sel.Sel.Name == "Stdin" || sel.Sel.Name == "Stderr") {
				t.Errorf("%s 禁止直接访问 os.%s", path, sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk app dir: %v", err)
	}
}
