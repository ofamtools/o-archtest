<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="o-archtest" src="assets/banner-light.svg" width="760">
  </picture>
  <br>
  <a href="https://github.com/ofamtools/o-archtest/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ofamtools/o-archtest"></a>
  <a href="https://pkg.go.dev/ofam.dev/o-archtest"><img alt="Go Reference" src="https://pkg.go.dev/badge/ofam.dev/o-archtest.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/ofamtools/o-archtest"></a>
  <a href="https://ofam.dev/o-archtest/"><img alt="ofam.dev" src="https://img.shields.io/badge/ofam.dev-o--archtest-ffb43a?labelColor=2a1a12"></a>
</p>

<p align="center">
  Standard-library-only Go AST encapsulation linter, monotonic access-debt ratchets, import and process-start boundary gates, and a compact agent-readable <code>API.md</code> generator.
</p>

Module `ofam.dev/o-archtest` · requires Go 1.26 or newer · zero external dependencies · see [API.md](API.md) for the complete agent-readable API reference.

## Install

```sh
go get ofam.dev/o-archtest@latest
```

To run the `apidoc` CLI directly:

```sh
go run ofam.dev/o-archtest/cmd/apidoc@latest -root . -out API.md
```

## Package Map

| Package | Import Path | Responsibility |
| --- | --- | --- |
| `archtest` | `ofam.dev/o-archtest` | AST encapsulation checks (`CheckStatefulStructs`, `CheckPrivateAccess`, `CheckCrossReceiverAccess`), `ApplyAccessDebt` ratchets, `CheckLibraryBoundary`, `CheckProgramStarts`, and AST walker helpers |
| `apidoc` | `ofam.dev/o-archtest/cmd/apidoc` | CLI tool that walks a Go module and emits a stripped-down, zero-HTML `API.md` reference for coding agents |

## Architecture

```mermaid
flowchart LR
  GoSource["Go Module Source Tree"] --> Walker["archtest.WalkPackages (go/ast & go/parser)"]
  Walker --> Encap["Stateful Struct & Private Access Checks"]
  Walker --> Boundary["Import Boundary & Program-Start Gates"]
  Encap --> Debt["ApplyAccessDebt (Monotonic Ratchet)"]
  Debt --> TestSuite["go test Architecture Gate"]
  Boundary --> TestSuite

  GoSource --> APIDoc["cmd/apidoc (go/doc & go/printer)"]
  APIDoc --> APIMD["Compact API.md Reference"]
```

## Quick Start

Add an architecture contract test to any Go repository:

```go
package arch_test

import (
	"testing"

	"ofam.dev/o-archtest"
)

func TestArchitecture(t *testing.T) {
	registry := archtest.ParseRegistry("engine/state.go=Engine")

	stateViolations, err := archtest.CheckStatefulStructs(".", registry)
	if err != nil {
		t.Fatal(err)
	}
	accessViolations, err := archtest.CheckPrivateAccess(".", registry)
	if err != nil {
		t.Fatal(err)
	}
	all := append(stateViolations, accessViolations...)
	archtest.SortViolations(all)
	for _, v := range all {
		t.Errorf("%s:%d [%s] %s", v.File, v.Line, v.Rule, v.Message)
	}

	leaks, err := archtest.CheckLibraryBoundary(".", []string{"pkg"}, []string{"internal/app"})
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range leaks {
		t.Error(leak)
	}
}
```

## Design Principles & Testing

- **Standard library only:** Uses `go/ast`, `go/parser`, `go/doc`, `go/printer`, and `go/token` with zero external module dependencies, so architecture tests stay fast and self-contained.
- **Strict encapsulation with ratcheted migration:** Bans exported fields on registered stateful structs, anonymous struct embedding on state holders, and cross-receiver private field access, while `ApplyAccessDebt` allows legacy counts to shrink monotonically without regression.
- **Explicit process & package boundaries:** `CheckLibraryBoundary` blocks unwanted dependency drift across package trees, and `CheckProgramStarts` ensures every external process launch is either gated at runtime or documented in `ReviewedStarts`.

```sh
go test -race ./...
```

## In the o-family

Part of the [ofam.dev](https://ofam.dev/) stack of modular Go libraries powering [mabuchii](https://ofam.dev/mabuchii/).
