package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfEncapsulation(t *testing.T) {
	v1, err := CheckStatefulStructs(".", nil)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := CheckPrivateAccess(".", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range append(v1, v2...) {
		t.Errorf("%s:%d [%s] %s", v.File, v.Line, v.Rule, v.Message)
	}
}

func TestEncapsulationDetectsViolations(t *testing.T) {
	dir := t.TempDir()
	src := `package sample

type State struct {
	Exposed int
	hidden  int
}

func (s *State) Inc() { s.hidden++ }

type Other struct { x int }

func (o *Other) Peek(s *State) int { return s.hidden }
`
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := ParseRegistry("sample.go=State")
	sv, err := CheckStatefulStructs(dir, reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(sv) != 1 || sv[0].Rule != "exported_field" {
		t.Fatalf("expected 1 exported_field violation, got %+v", sv)
	}

	pv, err := CheckPrivateAccess(dir, reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv) != 1 || pv[0].Rule != "cross_receiver_field" {
		t.Fatalf("expected 1 cross_receiver_field violation, got %+v", pv)
	}

	kept, stale := ApplyAccessDebt(pv, map[string]int{pv[0].Struct: 2}, "debt.json")
	if len(kept) != 0 || len(stale) != 1 {
		t.Fatalf("expected debt ratchet notice, kept=%+v stale=%+v", kept, stale)
	}
}

func TestLibraryBoundary(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.go"), []byte("package pkg\nimport _ \"forbidden/x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := CheckLibraryBoundary(dir, []string{"pkg"}, []string{"forbidden/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0], "forbidden/x") {
		t.Fatalf("unexpected boundary findings: %v", got)
	}
}
