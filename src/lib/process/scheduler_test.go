package process

import (
	"testing"

	"github.com/lazebird/xlauncher/src/lib/config"
)

func TestResolveStartOrderNoDeps(t *testing.T) {
	programs := []config.ProgramDef{
		{ID: "a", Cmd: "node"},
		{ID: "b", Cmd: "go"},
	}
	batches, err := ResolveStartOrder(programs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Fatalf("expected 2 programs in batch, got %d", len(batches[0]))
	}
}

func TestResolveStartOrderWithDeps(t *testing.T) {
	programs := []config.ProgramDef{
		{ID: "a", Cmd: "node"},
		{ID: "b", Cmd: "go", DependsOn: []string{"a"}},
		{ID: "c", Cmd: "python", DependsOn: []string{"a"}},
	}
	batches, err := ResolveStartOrder(programs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(batches))
	}
}

func TestResolveStartOrderCycle(t *testing.T) {
	programs := []config.ProgramDef{
		{ID: "a", Cmd: "node", DependsOn: []string{"b"}},
		{ID: "b", Cmd: "go", DependsOn: []string{"a"}},
	}
	_, err := ResolveStartOrder(programs)
	if err == nil {
		t.Fatal("expected error for circular dependency")
	}
}

func TestResolveStartOrderChain(t *testing.T) {
	programs := []config.ProgramDef{
		{ID: "a", Cmd: "a"},
		{ID: "b", Cmd: "b", DependsOn: []string{"a"}},
		{ID: "c", Cmd: "c", DependsOn: []string{"b"}},
	}
	batches, err := ResolveStartOrder(programs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(batches) != 3 {
		t.Fatalf("expected 3 batches, got %d", len(batches))
	}
	if !containsID(batches[0], "a") {
		t.Fatal("expected batch 0 to contain a")
	}
	if !containsID(batches[1], "b") {
		t.Fatal("expected batch 1 to contain b")
	}
	if !containsID(batches[2], "c") {
		t.Fatal("expected batch 2 to contain c")
	}
}

func TestResolveStartOrderEmptyDependsOn(t *testing.T) {
	programs := []config.ProgramDef{
		{ID: "a", Cmd: "node", DependsOn: []string{}},
	}
	batches, err := ResolveStartOrder(programs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
}

func containsID(batch []config.ProgramDef, id string) bool {
	for _, p := range batch {
		if p.ID == id {
			return true
		}
	}
	return false
}
