package archtest

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ReviewedStarts lists reviewed process starts that do not require an inline runtime gate.
type ReviewedStarts struct {
	Programs  map[string]string `json:"programs"`
	Functions map[string]string `json:"functions"`
}

// ProgramStartsOptions customizes CheckProgramStarts for a repository.
type ProgramStartsOptions struct {
	// GateNames are function/method names whose call before exec satisfies the gate.
	// Defaults to ["mayStart", "MayStart"].
	GateNames []string
	// GuardedPairs are [creatorCall, guardCall] full import-qualified symbols (e.g.
	// ["bright/internal/mux.New", "bright/internal/dispatch.New"]) where calling
	// creatorCall requires also calling guardCall in the same declaration.
	GuardedPairs [][2]string
	// ConfigFile is the label shown in stale-entry findings (defaults to "program_starts.json").
	ConfigFile string
}

// LoadReviewedStarts parses a ReviewedStarts JSON file.
func LoadReviewedStarts(data []byte) (ReviewedStarts, error) {
	var out ReviewedStarts
	if len(data) == 0 {
		return out, nil
	}
	return out, json.Unmarshal(data, &out)
}

// CheckProgramStarts finds every place in production code that launches an external
// process without calling a gate or appearing in known, plus unused/undocumented entries.
func CheckProgramStarts(root string, known ReviewedStarts, opts ProgramStartsOptions) ([]string, error) {
	if len(opts.GateNames) == 0 {
		opts.GateNames = []string{"mayStart", "MayStart"}
	}
	if opts.ConfigFile == "" {
		opts.ConfigFile = "program_starts.json"
	}
	var found []string
	used := map[string]bool{}
	files := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		packages := ImportNames(file)
		for _, decl := range file.Decls {
			where := filepath.ToSlash(rel)
			if fn, ok := decl.(*ast.FuncDecl); ok {
				where += " " + fn.Name.Name
			}
			found = append(found, startsIn(decl, where, packages, known, used, opts)...)
		}
		return nil
	})
	for _, list := range []map[string]string{known.Programs, known.Functions} {
		for name, reason := range list {
			if !used[name] {
				found = append(found, fmt.Sprintf("%s: is in %s, but nothing starts it any more", name, opts.ConfigFile))
			} else if strings.TrimSpace(reason) == "" {
				found = append(found, fmt.Sprintf("%s: has no reason in %s", name, opts.ConfigFile))
			}
		}
	}
	slices.Sort(found)
	return found, err
}

// ImportNames maps local package identifiers in file to their full import paths.
func ImportNames(file *ast.File) map[string]string {
	out := map[string]string{}
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		out[name] = path
	}
	return out
}

func startsIn(decl ast.Decl, where string, packages map[string]string, known ReviewedStarts, used map[string]bool, opts ProgramStartsOptions) []string {
	var found []string
	gate := token.Pos(0)
	pairSeen := make([][2]bool, len(opts.GuardedPairs))
	ast.Inspect(decl, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			if lit, ok := n.(*ast.CompositeLit); ok && Selected(lit.Type, packages) == "os/exec.Cmd" {
				found = append(found, where+": makes an exec.Cmd by hand; use exec.Command, so that it can be checked")
			}
			return true
		}
		if slices.Contains(opts.GateNames, calledName(call)) {
			gate = max(gate, call.Pos())
		}
		sel := Selected(call.Fun, packages)
		for i, pair := range opts.GuardedPairs {
			if sel == pair[0] {
				pairSeen[i][0] = true
				return true
			}
			if sel == pair[1] {
				pairSeen[i][1] = true
				return true
			}
		}
		program := 0
		switch sel {
		case "os/exec.CommandContext":
			program = 1
		case "os/exec.Command", "os.StartProcess", "syscall.Exec", "syscall.ForkExec", "syscall.StartProcess", "golang.org/x/sys/unix.Exec":
		default:
			return true
		}
		if gate != 0 && gate < call.Pos() {
			return true
		}
		if name, ok := constant(call.Args, program); ok && known.Programs[name] != "" {
			used[name] = true
			return true
		} else if _, listed := known.Functions[where]; listed {
			used[where] = true
			return true
		} else if ok {
			found = append(found, fmt.Sprintf("%s: starts %s without asking whether it is off limits", where, name))
			return true
		}
		found = append(found, where+": starts a program without asking whether it is off limits")
		return true
	})
	for i, seen := range pairSeen {
		if !seen[0] {
			continue
		}
		if _, ok := known.Functions[where]; ok {
			used[where] = true
		} else if !seen[1] {
			found = append(found, fmt.Sprintf("%s: calls %s without %s", where, opts.GuardedPairs[i][0], opts.GuardedPairs[i][1]))
		}
	}
	return found
}

// Selected returns "<importPath>.<Sel>" when expr is a package-qualified selector.
func Selected(expr ast.Expr, packages map[string]string) string {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || packages[pkg.Name] == "" {
		return ""
	}
	return packages[pkg.Name] + "." + sel.Sel.Name
}

func calledName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func constant(args []ast.Expr, at int) (string, bool) {
	if at >= len(args) {
		return "", false
	}
	lit, ok := args[at].(*ast.BasicLit)
	if !ok {
		return "", false
	}
	name, err := strconv.Unquote(lit.Value)
	return name, err == nil
}
