// Package archtest enforces Go structural encapsulation and architectural
// boundaries using only the Go standard library (go/ast, go/parser, go/types).
//
// It checks:
//   - Stateful structs expose zero exported fields and zero anonymous embedding.
//   - Methods and free functions never directly touch another struct's private fields.
//   - Optional ratcheted access debt shrinks monotonically over time.
//   - Standalone packages never import forbidden internal prefixes.
//   - External process execution is gated or explicitly reviewed.
package archtest

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// EncapsulationViolation describes one structural rule violation found in a Go source file.
type EncapsulationViolation struct {
	File    string
	Line    int
	Rule    string
	Message string
	Struct  string // owner of the private field, for access violations
}

// SortViolations sorts violations deterministically by file, line, rule, and message.
func SortViolations(v []EncapsulationViolation) {
	slices.SortFunc(v, func(a, b EncapsulationViolation) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Message, b.Message))
	})
}

// ParseRegistry parses a compact "path/a.go=One,Two;path/b.go=Three" registry spec.
func ParseRegistry(spec string) map[string][]string {
	registry := map[string][]string{}
	for entry := range strings.SplitSeq(spec, ";") {
		path, names, ok := strings.Cut(entry, "=")
		path = strings.TrimSpace(path)
		if !ok || path == "" {
			continue
		}
		for name := range strings.SplitSeq(names, ",") {
			if name = strings.TrimSpace(name); name != "" {
				registry[path] = append(registry[path], name)
			}
		}
	}
	return registry
}

// WalkPackages parses all non-test Go files under root, grouped by directory.
func WalkPackages(root string, visit func(string, *token.FileSet, []*ast.File)) error {
	fset := token.NewFileSet()
	dirs := map[string][]*ast.File{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		dir := filepath.Dir(rel)
		dirs[dir] = append(dirs[dir], file)
		return nil
	})
	if err != nil {
		return err
	}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		visit(dir, fset, dirs[dir])
	}
	return nil
}

// SourcePath returns the slash-separated path of file relative to dir.
func SourcePath(dir string, fset *token.FileSet, file *ast.File) string {
	return filepath.ToSlash(filepath.Join(dir, filepath.Base(fset.File(file.Pos()).Name())))
}

func uninstantiated(expr ast.Expr) ast.Expr {
	switch x := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		return x.X
	case *ast.IndexListExpr:
		return x.X
	default:
		return x
	}
}

func pointerReceivers(files []*ast.File) map[string]bool {
	names := map[string]bool{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			if ptr, ok := ast.Unparen(fn.Recv.List[0].Type).(*ast.StarExpr); ok {
				if id, ok := uninstantiated(ptr.X).(*ast.Ident); ok {
					names[id.Name] = true
				}
			}
		}
	}
	return names
}

func hasState(st *ast.StructType) bool {
	for _, field := range st.Fields.List {
		for _, id := range field.Names {
			if !id.IsExported() {
				return true
			}
		}
		if len(field.Names) > 0 {
			continue
		}
		expr := field.Type
		if ptr, ok := expr.(*ast.StarExpr); ok {
			expr = ptr.X
		}
		switch typ := uninstantiated(expr).(type) {
		case *ast.Ident:
			if !typ.IsExported() {
				return true
			}
		case *ast.SelectorExpr:
			if pkg, ok := typ.X.(*ast.Ident); ok && (pkg.Name == "sync" || pkg.Name == "atomic") {
				return true
			}
		}
	}
	return false
}

// CheckStatefulStructs enforces privacy on registered structs and checks
// embedding on both registered and inferred state holders in one pass.
func CheckStatefulStructs(rootDir string, registry map[string][]string) ([]EncapsulationViolation, error) {
	var out []EncapsulationViolation
	seen := map[string]bool{}
	err := WalkPackages(rootDir, func(dir string, fset *token.FileSet, files []*ast.File) {
		pointers := pointerReceivers(files)
		for _, file := range files {
			path := SourcePath(dir, fset, file)
			seen[path] = true
			found := map[string]bool{}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}
				for _, spec := range gen.Specs {
					ts := spec.(*ast.TypeSpec)
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					name := ts.Name.Name
					found[name] = true
					registered := slices.Contains(registry[path], name)
					if !registered && !pointers[name] && !hasState(st) {
						continue
					}
					for _, field := range st.Fields.List {
						if len(field.Names) == 0 {
							msg := fmt.Sprintf("EMBEDDING VIOLATION: %s.%s uses anonymous struct embedding %q; use an explicit private field", path, name, types.ExprString(field.Type))
							out = append(out, EncapsulationViolation{File: path, Line: fset.Position(field.Pos()).Line, Rule: "struct_embedding", Message: msg})
						}
						if registered {
							for _, id := range field.Names {
								if id.IsExported() {
									msg := fmt.Sprintf("ENCAPSULATION VIOLATION: %s.%s exposes exported field %q", path, name, id.Name)
									out = append(out, EncapsulationViolation{File: path, Line: fset.Position(id.Pos()).Line, Rule: "exported_field", Message: msg})
								}
							}
						}
					}
				}
			}
			for _, name := range registry[path] {
				if !found[name] {
					out = append(out, EncapsulationViolation{File: path, Line: 1, Rule: "missing_struct", Message: fmt.Sprintf("expected struct %s in %s not found", name, path)})
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	for _, path := range slices.Sorted(maps.Keys(registry)) {
		if !seen[path] {
			return nil, fmt.Errorf("registered file %s not found under %s", path, rootDir)
		}
	}
	SortViolations(out)
	return slices.Compact(out), nil
}

func namedObject(t types.Type) types.Object {
	for t != nil {
		switch v := types.Unalias(t).(type) {
		case *types.Pointer:
			t = v.Elem()
		case *types.Named:
			return v.Obj()
		default:
			return nil
		}
	}
	return nil
}

// ownedState returns the package's private structs: every type with a method, every
// registered stateful struct, and every local struct one of those holds in a field.
func ownedState(pkg *types.Package, receivers map[types.Object]bool, registered []string) map[types.Object]bool {
	owned := maps.Clone(receivers)
	var queue []types.Object
	for _, name := range registered {
		if obj := pkg.Scope().Lookup(name); obj != nil {
			owned[obj] = true
			queue = append(queue, obj)
		}
	}
	for len(queue) > 0 {
		st, ok := queue[0].Type().Underlying().(*types.Struct)
		queue = queue[1:]
		if !ok {
			continue
		}
		for field := range st.Fields() {
			held := namedObject(field.Type())
			if held == nil || held.Pkg() != pkg || owned[held] {
				continue
			}
			if _, ok := held.Type().Underlying().(*types.Struct); ok {
				owned[held] = true
				queue = append(queue, held)
			}
		}
	}
	return owned
}

// CheckCrossReceiverAccess checks types with methods only.
func CheckCrossReceiverAccess(rootDir string) ([]EncapsulationViolation, error) {
	return CheckPrivateAccess(rootDir, nil)
}

// CheckPrivateAccess covers methods, registered state, and the local structs they hold.
// It resolves local fields without loading external module dependencies.
func CheckPrivateAccess(rootDir string, registry map[string][]string) ([]EncapsulationViolation, error) {
	var out []EncapsulationViolation
	err := WalkPackages(rootDir, func(dir string, fset *token.FileSet, files []*ast.File) {
		cfg := types.Config{Error: func(error) {}}
		info := types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
		pkg, _ := cfg.Check(dir, fset, files, &info)
		if pkg == nil {
			return
		}
		receivers := map[types.Object]bool{}
		for _, file := range files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
					continue
				}
				if obj := namedObject(info.TypeOf(fn.Recv.List[0].Type)); obj != nil && obj.Pkg() == pkg {
					receivers[obj] = true
				}
			}
		}
		var registered []string
		for _, file := range files {
			registered = append(registered, registry[SourcePath(dir, fset, file)]...)
		}
		owned := ownedState(pkg, receivers, registered)
		for _, file := range files {
			path := SourcePath(dir, fset, file)
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				var owner types.Object
				constructed := map[types.Object]bool{}
				if fn.Recv != nil {
					if len(fn.Recv.List) == 0 {
						continue
					}
					owner = namedObject(info.TypeOf(fn.Recv.List[0].Type))
					if owner == nil {
						continue
					}
				} else if fn.Type.Results != nil {
					for _, res := range fn.Type.Results.List {
						constructed[namedObject(info.TypeOf(res.Type))] = true
					}
				}
				for n := range ast.Preorder(fn.Body) {
					expr, ok := n.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					sel := info.Selections[expr]
					if sel == nil || sel.Kind() != types.FieldVal || sel.Obj() == nil || sel.Obj().Pkg() != pkg || sel.Obj().Exported() {
						continue
					}
					target := namedObject(sel.Recv())
					if !owned[target] || target == owner || constructed[target] {
						continue
					}
					v := EncapsulationViolation{File: path, Line: fset.Position(expr.Pos()).Line, Struct: filepath.ToSlash(dir) + "." + target.Name()}
					name := target.Name()
					if owner != nil {
						v.Rule = "cross_receiver_field"
						v.Message = fmt.Sprintf("CROSS-RECEIVER ENCAPSULATION VIOLATION: %s.%s directly accesses private field %s.%s (use a method on %s)", owner.Name(), fn.Name.Name, name, expr.Sel.Name, name)
					} else {
						v.Rule = "free_func_private_field"
						v.Message = fmt.Sprintf("FREE-FUNC ENCAPSULATION VIOLATION: func %s directly accesses private field %s.%s (move to a method on %s)", fn.Name.Name, name, expr.Sel.Name, name)
					}
					out = append(out, v)
				}
			}
		}
	})
	SortViolations(out)
	return out, err
}

// CheckLibraryBoundary verifies that non-test Go files in dirs under rootDir never
// import any package matching one of forbiddenPrefixes.
func CheckLibraryBoundary(rootDir string, dirs, forbiddenPrefixes []string) ([]string, error) {
	var found []string
	fset := token.NewFileSet()
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(rootDir, dir, "*.go"))
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			found = append(found, fmt.Sprintf("no Go package found in %s", dir))
			continue
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return nil, err
			}
			rel, _ := filepath.Rel(rootDir, path)
			for _, spec := range f.Imports {
				imp, _ := strconv.Unquote(spec.Path.Value)
				for _, prefix := range forbiddenPrefixes {
					if strings.HasPrefix(imp, prefix) {
						found = append(found, fmt.Sprintf("%s imports %s (forbidden prefix %s)", filepath.ToSlash(rel), imp, prefix))
					}
				}
			}
		}
	}
	slices.Sort(found)
	return found, nil
}
