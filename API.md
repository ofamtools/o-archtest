# ofam.dev/o-archtest — API Reference

Generated stripped-down Go API summary for agents (`apidoc`).

## `ofam.dev/o-archtest` (`package archtest`)

Package archtest enforces Go structural encapsulation and architectural boundaries using only the Go standard library (go/ast, go/parser, go/types).

### Functions
- `func CheckLibraryBoundary(rootDir string, dirs, forbiddenPrefixes []string) ([]string, error)` — CheckLibraryBoundary verifies that non-test Go files in dirs under rootDir never import any package matching one of forbiddenPrefixes.
- `func CheckProgramStarts(root string, known ReviewedStarts, opts ProgramStartsOptions) ([]string, error)` — CheckProgramStarts finds every place in production code that launches an external process without calling a gate or appearing in known, plus unused/undocumented entries.
- `func ImportNames(file *ast.File) map[string]string` — ImportNames maps local package identifiers in file to their full import paths.
- `func LoadAccessDebt(data []byte) (map[string]int, error)` — LoadAccessDebt parses a JSON object mapping "dir.Struct" -> allowed count.
- `func ParseRegistry(spec string) map[string][]string` — ParseRegistry parses a compact "path/a.go=One,Two;path/b.go=Three" registry spec.
- `func Selected(expr ast.Expr, packages map[string]string) string` — Selected returns "<importPath>.<Sel>" when expr is a package-qualified selector.
- `func SortViolations(v []EncapsulationViolation)` — SortViolations sorts violations deterministically by file, line, rule, and message.
- `func SourcePath(dir string, fset *token.FileSet, file *ast.File) string` — SourcePath returns the slash-separated path of file relative to dir.
- `func WalkPackages(root string, visit func(string, *token.FileSet, []*ast.File)) error` — WalkPackages parses all non-test Go files under root, grouped by directory.

### Types
#### `type EncapsulationViolation`
EncapsulationViolation describes one structural rule violation found in a Go source file.
```go
type EncapsulationViolation struct {
	File	string
	Line	int
	Rule	string
	Message	string
	Struct	string
}
```
- `func ApplyAccessDebt(found []EncapsulationViolation, debt map[string]int, debtFile string) (kept []EncapsulationViolation, stale []string)` — ApplyAccessDebt drops violations for structs with recorded debt up to their cap.
- `func CheckCrossReceiverAccess(rootDir string) ([]EncapsulationViolation, error)` — CheckCrossReceiverAccess checks types with methods only.
- `func CheckPrivateAccess(rootDir string, registry map[string][]string) ([]EncapsulationViolation, error)` — CheckPrivateAccess covers methods, registered state, and the local structs they hold. It resolves local fields without loading external module dependencies.
- `func CheckStatefulStructs(rootDir string, registry map[string][]string) ([]EncapsulationViolation, error)` — CheckStatefulStructs enforces privacy on registered structs and checks embedding on both registered and inferred state holders in one pass.

#### `type ProgramStartsOptions`
ProgramStartsOptions customizes CheckProgramStarts for a repository.
```go
type ProgramStartsOptions struct {
	GateNames	[]string

	GuardedPairs	[][2]string

	ConfigFile	string
}
```

#### `type ReviewedStarts`
ReviewedStarts lists reviewed process starts that do not require an inline runtime gate.
```go
type ReviewedStarts struct {
	Programs	map[string]string	`json:"programs"`
	Functions	map[string]string	`json:"functions"`
}
```
- `func LoadReviewedStarts(data []byte) (ReviewedStarts, error)` — LoadReviewedStarts parses a ReviewedStarts JSON file.

