package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type testCase struct {
	Name               string
	Flags, Directories []string
}
type info struct {
	window      bool
	calls       map[string]bool
	flags, dirs map[string]bool
}

var smokeNames = []string{
	"TestBundledActorRigs", "TestCaptureWindowResize", "TestGuardianStomp46eActualRig",
	"TestMenu47aFrontFrames", "TestNativeFireUploads", "TestRetainedEffectsUpload", "TestWallClipColorMatchesUnculled",
}

func identifier(x ast.Expr) string {
	if i, ok := x.(*ast.Ident); ok {
		return i.Name
	}
	return ""
}
func selector(x ast.Expr) (string, string) {
	if s, ok := x.(*ast.SelectorExpr); ok {
		return identifier(s.X), s.Sel.Name
	}
	return "", ""
}
func literal(x ast.Expr) (string, bool) {
	if s, ok := x.(*ast.BasicLit); ok && s.Kind == token.STRING {
		v, e := strconv.Unquote(s.Value)
		return v, e == nil
	}
	return "", false
}
func envName(x ast.Expr, vars map[string]string) string {
	if n := identifier(x); n != "" {
		return vars[n]
	}
	if f, ok := x.(*ast.CallExpr); ok && len(f.Args) == 1 {
		pkg, fn := selector(f.Fun)
		if pkg == "os" && fn == "Getenv" {
			key, _ := literal(f.Args[0])
			return key
		}
	}
	return ""
}
func allowedGate(s string) bool {
	return strings.HasPrefix(s, "DUNGEONFORGE_") || s == "AEGIS_FRAMES" || s == "THUNDER_FRAMES" || s == "RS_FRAMES"
}
func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Derive required flags/directories from the tests' own explicit Skip guards.
// Follow same-package test helpers (e.g. TestSpiritFrames -> captureEncounter).
// Never set unrelated input, external path, or private debug variables.
func discover(dir string) ([]testCase, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	funcs := map[string]info{}
	tests := map[string]bool{}
	for _, p := range paths {
		f, e := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if e != nil {
			return nil, e
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv != nil {
				continue
			}
			d := info{calls: map[string]bool{}, flags: map[string]bool{}, dirs: map[string]bool{}}
			vars := map[string]string{}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch v := node.(type) {
				case *ast.AssignStmt:
					if len(v.Lhs) == len(v.Rhs) {
						for i, x := range v.Rhs {
							if key := envName(x, vars); key != "" {
								vars[identifier(v.Lhs[i])] = key
							}
						}
					}
				case *ast.CallExpr:
					pkg, name := selector(v.Fun)
					if pkg == "rl" && name == "InitWindow" {
						d.window = true
					}
					if name := identifier(v.Fun); name != "" {
						d.calls[name] = true
					}
				case *ast.IfStmt:
					// Only immediate t.Skip branches define a gate. An optional screenshot
					// or size selector later in a test must not become a required setting.
					skip := false
					for _, st := range v.Body.List {
						if ex, ok := st.(*ast.ExprStmt); ok {
							if call, ok := ex.X.(*ast.CallExpr); ok {
								_, n := selector(call.Fun)
								skip = skip || n == "Skip" || n == "Skipf"
							}
						}
					}
					if skip {
						ast.Inspect(v.Cond, func(x ast.Node) bool {
							cmp, ok := x.(*ast.BinaryExpr)
							if !ok {
								return true
							}
							key := envName(cmp.X, vars)
							val, ok := literal(cmp.Y)
							if !ok || !allowedGate(key) {
								return true
							}
							if val == "1" && cmp.Op == token.NEQ {
								d.flags[key] = true
							}
							if val == "" && cmp.Op == token.EQL {
								d.dirs[key] = true
							}
							return true
						})
					}
				}
				return true
			})
			funcs[fn.Name.Name] = d
			if strings.HasPrefix(fn.Name.Name, "Test") && fn.Type.Params != nil && len(fn.Type.Params.List) == 1 {
				field := fn.Type.Params.List[0].Type
				if pt, ok := field.(*ast.StarExpr); ok {
					pkg, n := selector(pt.X)
					if pkg == "testing" && n == "T" {
						tests[fn.Name.Name] = true
					}
				}
			}
		}
	}
	var cs []testCase
	for _, n := range sortedKeys(tests) {
		seen := map[string]bool{}
		a := info{flags: map[string]bool{}, dirs: map[string]bool{}}
		var visit func(string)
		visit = func(n string) {
			v, ok := funcs[n]
			if !ok || seen[n] {
				return
			}
			seen[n] = true
			a.window = a.window || v.window
			for k := range v.flags {
				a.flags[k] = true
			}
			for k := range v.dirs {
				a.dirs[k] = true
			}
			for k := range v.calls {
				visit(k)
			}
		}
		visit(n)
		if !a.window && !a.flags["DUNGEONFORGE_RENDER_TEST"] && !a.flags["DUNGEONFORGE_RENDER_BENCH"] {
			continue
		}
		// Audio-only tests need an audio device and do not belong to this audit.
		if a.flags["DUNGEONFORGE_AUDIO_TEST"] && !a.window {
			continue
		}
		cs = append(cs, testCase{n, sortedKeys(a.flags), sortedKeys(a.dirs)})
	}
	if len(cs) == 0 {
		return nil, fmt.Errorf("no visual tests found in %s", dir)
	}
	return cs, nil
}
func choose(all []testCase, suite, one string) ([]testCase, error) {
	if suite != "smoke" && suite != "full" {
		return nil, fmt.Errorf("suite must be smoke or full")
	}
	if one != "" {
		for _, c := range all {
			if c.Name == one {
				return []testCase{c}, nil
			}
		}
		return nil, fmt.Errorf("unknown visual test %q; see -suite full -list", one)
	}
	if suite == "full" {
		return all, nil
	}
	byName := map[string]testCase{}
	for _, c := range all {
		byName[c.Name] = c
	}
	var result []testCase
	for _, n := range smokeNames {
		c, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("missing required smoke test %s", n)
		}
		result = append(result, c)
	}
	return result, nil
}
func findRoot(start string) (string, error) {
	p, e := filepath.Abs(start)
	if e != nil {
		return "", e
	}
	for {
		if info, e := os.Stat(filepath.Join(p, "go.mod")); e == nil && !info.IsDir() {
			if info, e = os.Stat(filepath.Join(p, "internal", "render", "scene.go")); e == nil && !info.IsDir() {
				return p, nil
			}
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	return "", fmt.Errorf("run from a DungeonForge checkout or set -repo")
}
