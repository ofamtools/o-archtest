// Command apidoc writes a stripped-down, agent-readable API.md for a Go module.
//
// Usage:
//
//	apidoc [-root .] [-out API.md]
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	root := flag.String("root", ".", "module root directory")
	out := flag.String("out", "API.md", "output Markdown file (or '-' for stdout)")
	flag.Parse()

	md, err := generate(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "apidoc: %v\n", err)
		os.Exit(1)
	}
	if *out == "-" {
		_, _ = os.Stdout.WriteString(md)
		return
	}
	if err := os.WriteFile(*out, []byte(md), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "apidoc: write %s: %v\n", *out, err)
		os.Exit(1)
	}
}

func readModulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if after, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(after), nil
		}
	}
	return "", fmt.Errorf("module directive not found in go.mod")
}

func generate(root string) (string, error) {
	mod, err := readModulePath(root)
	if err != nil {
		return "", err
	}
	var dirs []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "internal") {
			return filepath.SkipDir
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
				dirs = append(dirs, path)
				break
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	slices.Sort(dirs)

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# %s — API Reference\n\n", mod)
	fmt.Fprintf(&buf, "Generated stripped-down Go API summary for agents (`apidoc`).\n")

	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return "", err
		}
		importPath := mod
		if rel != "." {
			importPath = mod + "/" + filepath.ToSlash(rel)
		}
		sec, err := renderPackage(dir, importPath)
		if err != nil {
			return "", err
		}
		if sec != "" {
			buf.WriteString("\n")
			buf.WriteString(sec)
		}
	}
	return buf.String(), nil
}

func renderPackage(dir, importPath string) (string, error) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var files []*ast.File
	pkgName := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments)
		if err != nil {
			return "", err
		}
		if f.Name.Name == "main" {
			continue
		}
		if pkgName == "" {
			pkgName = f.Name.Name
		}
		if f.Name.Name == pkgName {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return "", nil
	}
	p, err := doc.NewFromFiles(fset, files, importPath, doc.PreserveAST)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "## `%s` (`package %s`)\n\n", importPath, p.Name)
	if s := firstSentence(p.Doc); s != "" {
		fmt.Fprintf(&buf, "%s\n\n", s)
	}

	if len(p.Consts) > 0 {
		buf.WriteString("### Constants\n```go\n")
		for _, c := range p.Consts {
			writeDecl(&buf, fset, c.Decl)
		}
		buf.WriteString("```\n\n")
	}

	if len(p.Vars) > 0 {
		buf.WriteString("### Variables\n```go\n")
		for _, v := range p.Vars {
			writeDecl(&buf, fset, v.Decl)
		}
		buf.WriteString("```\n\n")
	}

	if len(p.Funcs) > 0 {
		buf.WriteString("### Functions\n")
		for _, fn := range p.Funcs {
			writeFuncLine(&buf, fset, fn)
		}
		buf.WriteString("\n")
	}

	if len(p.Types) > 0 {
		buf.WriteString("### Types\n")
		for _, t := range p.Types {
			fmt.Fprintf(&buf, "#### `type %s`\n", t.Name)
			if s := firstSentence(t.Doc); s != "" {
				fmt.Fprintf(&buf, "%s\n", s)
			}
			buf.WriteString("```go\n")
			writeTypeDecl(&buf, fset, t.Decl)
			buf.WriteString("```\n")
			for _, fn := range t.Funcs {
				writeFuncLine(&buf, fset, fn)
			}
			for _, m := range t.Methods {
				writeFuncLine(&buf, fset, m)
			}
			buf.WriteString("\n")
		}
	}
	return buf.String(), nil
}

func writeFuncLine(buf *bytes.Buffer, fset *token.FileSet, fn *doc.Func) {
	sig := formatFunc(fset, fn.Decl)
	summary := firstSentence(fn.Doc)
	if summary != "" {
		fmt.Fprintf(buf, "- `%s` — %s\n", sig, summary)
	} else {
		fmt.Fprintf(buf, "- `%s`\n", sig)
	}
}

func formatFunc(fset *token.FileSet, decl *ast.FuncDecl) string {
	clone := *decl
	clone.Doc = nil
	clone.Body = nil
	var b bytes.Buffer
	_ = printer.Fprint(&b, fset, &clone)
	return strings.Join(strings.Fields(b.String()), " ")
}

func writeDecl(buf *bytes.Buffer, fset *token.FileSet, decl *ast.GenDecl) {
	clone := *decl
	clone.Doc = nil
	var b bytes.Buffer
	_ = printer.Fprint(&b, fset, &clone)
	buf.WriteString(strings.TrimSpace(b.String()))
	buf.WriteByte('\n')
}

func writeTypeDecl(buf *bytes.Buffer, fset *token.FileSet, decl *ast.GenDecl) {
	// Keep only exported fields on struct types so API.md stays concise.
	var b bytes.Buffer
	for _, spec := range decl.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		if st, ok := ts.Type.(*ast.StructType); ok && st.Fields != nil {
			var exported []*ast.Field
			hasPrivate := false
			for _, f := range st.Fields.List {
				if len(f.Names) == 0 {
					exported = append(exported, f)
					continue
				}
				var names []*ast.Ident
				for _, n := range f.Names {
					if n.IsExported() {
						names = append(names, n)
					} else {
						hasPrivate = true
					}
				}
				if len(names) > 0 {
					fc := *f
					fc.Names = names
					fc.Doc = nil
					fc.Comment = nil
					exported = append(exported, &fc)
				}
			}
			if len(exported) == 0 && hasPrivate {
				fmt.Fprintf(&b, "type %s struct { /* encapsulated */ }\n", ts.Name.Name)
				continue
			}
			sc := *ts
			stc := *st
			stc.Fields = &ast.FieldList{List: exported}
			sc.Type = &stc
			sc.Doc = nil
			sc.Comment = nil
			var tb bytes.Buffer
			_ = printer.Fprint(&tb, fset, &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&sc}})
			b.WriteString(strings.TrimSpace(tb.String()))
			b.WriteByte('\n')
			continue
		}
		sc := *ts
		sc.Doc = nil
		sc.Comment = nil
		var tb bytes.Buffer
		_ = printer.Fprint(&tb, fset, &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&sc}})
		b.WriteString(strings.TrimSpace(tb.String()))
		b.WriteByte('\n')
	}
	buf.WriteString(b.String())
}

func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Take first paragraph, collapsed to one line.
	if i := strings.Index(s, "\n\n"); i >= 0 {
		s = s[:i]
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 180 {
		if dot := strings.Index(s[:180], ". "); dot > 20 {
			return s[:dot+1]
		}
		return s[:177] + "..."
	}
	return s
}
