# o-archtest — Agent Instructions

Module: `ofam.dev/o-archtest` (Go 1.26+)

## 1. What This Package Owns (vs `mabuchii` & Sibling `o-*` Libraries)

`o-archtest` owns standard-library-only Go AST architecture enforcement primitives and the compact agent-readable `API.md` generator across its 2 packages:
- `ofam.dev/o-archtest` (`archtest`) — AST encapsulation checks (`CheckStatefulStructs`, `CheckPrivateAccess`, `CheckCrossReceiverAccess`), monotonic access-debt ratchets (`ApplyAccessDebt`), import and process-start boundary gates (`CheckLibraryBoundary`, `CheckProgramStarts`), and AST walker helpers
- `ofam.dev/o-archtest/cmd/apidoc` — CLI tool that walks any Go module and emits a compact, zero-HTML `API.md` reference for coding agents

**Dependency & ownership boundaries:**
- **Zero external dependencies:** keep `o-archtest` 100% Go standard-library-only (`go/ast`, `go/parser`, `go/doc`, `go/printer`).
- **Zero circular dependencies back to `mabuchii` or any sibling `o-*` repo:** `o-archtest` sits at the bottom of the dependency graph so every `o-*` module and `mabuchii` can import it safely.
- **Keep domain work in its owner:** repo-specific policy rules, debt JSON files, and app-level keymap/catalog/UI checks belong in each consuming repo (e.g., `mabuchii/internal/archtest`). Reusable AST linters, ratchets, boundary checks, and `apidoc` belong HERE first, then get bumped in consumers.

## 2. Constitutional Laws & Architectural Principles (Zero Exceptions)

Every change in `o-archtest` MUST uphold the o-family foundations:
1. **Complete Transparency:** Zero hidden concepts, hidden exclusions, or silent bypasses. Every finding, debt entry, and allowlist must be explicit and inspectable.
2. **The Enabling Principle:** Build reusable, composable AST checkers that empower any repo to enforce its own invariants cleanly without hardcoding one repo's layout or exceptions.
3. **The Only Exception Is No Exceptions (Instances Are Data, Code Is Only the System):** Package names, registered structs, allowed imports, and debt ceilings are caller-supplied data/config — never hardcode `mabuchii` package names or one-off repo exceptions in `o-archtest` Go code.
4. **Stop Looking for Limitations:** Never add weak regex shortcuts or silently skip AST cases. If a static check hits an apparent limitation, stop and document it for the owner before writing code.
- **Data-From-Behavior:** Pure AST analysis over parsed files returning structured violation values; keep formatting and `testing.T` reporting cleanly separated.
- **3-Bucket Rule:** Never hardcode magic limits or repo-specific thresholds inside `o-archtest` — accept them as explicit config/data inputs.
- **Strict Encapsulation:** `o-archtest` must pass its own strict encapsulation checks (`archtest_test.go`): zero exported mutable state fields on stateful structs, zero cross-receiver private field access, method-only boundaries.

## 3. Reviewer Mandate

Reviewers (human or agent) MUST actively audit every diff for:
- Constitutional Law violations (silent skips/exclusions, hardcoded repo-specific exceptions instead of data inputs, unapproved limitations)
- Principle regressions (weakening monotonic debt ratchets, false-negative bypasses, magic thresholds, Data-From-Behavior leaks)
- Encapsulation leaks or dependency-boundary violations (introducing any external dependency, importing `mabuchii` or sibling `o-*` repos)
- Misplaced ownership (`mabuchii`-only rules pushed into `o-archtest`, or reusable AST encapsulation/boundary checks duplicated in `mabuchii/internal/archtest`)

Flag any violation as **`REVISE`** with file, line, violated rule, and required fix.

## 4. Build, Test & Release Convention

```bash
gofmt -l .   # must print nothing
GOWORK=off GOFLAGS=-trimpath ~/bin/heavy bash -c 'go vet ./... && go test -race -count=1 ./...'
```

- Regenerate `API.md` when exported APIs change: `go run ./cmd/apidoc -root . -out API.md`.
- Commit cleanly on `main`, tag semver (`vX.Y.Z`), push `main` and the tag, then bump `ofam.dev/o-archtest` across consuming `o-*` repos and `~/proj/mabuchii`.
