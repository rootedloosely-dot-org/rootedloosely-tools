package graph

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckRebuild(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "graph.json")
	built, _ := base().Encode()

	if err := CheckRebuild(p, built); err != nil {
		t.Fatalf("missing graph.json must pass: %v", err)
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(p, built, 0o600))
	if err := CheckRebuild(p, built); err != nil {
		t.Fatalf("identical bytes without a stamp must pass: %v", err)
	}

	g := base()
	g.Nodes = append(g.Nodes, Node{ID: "epic:new", Type: "epic", Label: "n"})
	next, _ := g.Encode()
	if err := CheckRebuild(p, next); !errors.Is(err, ErrHandEdited) {
		t.Fatalf("differing graph with no stamp must refuse, got %v", err)
	}

	must(WriteStamp(p, built))
	if err := CheckRebuild(p, next); err != nil {
		t.Fatalf("stamped, unedited graph must rebuild: %v", err)
	}

	must(os.WriteFile(p, append(append([]byte{}, built...), ' '), 0o600))
	if err := CheckRebuild(p, next); !errors.Is(err, ErrHandEdited) {
		t.Fatalf("hand-edited graph must refuse, got %v", err)
	}
}
