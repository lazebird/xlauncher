package config

import "testing"

func TestValidateEmpty(t *testing.T) {
	cfg := LauncherConfig{}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty config")
	}
}

func TestValidateMissingID(t *testing.T) {
	cfg := LauncherConfig{
		Programs: []ProgramDef{
			{Cmd: "node"},
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestValidateMissingCmd(t *testing.T) {
	cfg := LauncherConfig{
		Programs: []ProgramDef{
			{ID: "test"},
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing cmd")
	}
}

func TestValidateDuplicateID(t *testing.T) {
	cfg := LauncherConfig{
		Programs: []ProgramDef{
			{ID: "dup", Cmd: "node"},
			{ID: "dup", Cmd: "go"},
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for duplicate id")
	}
}

func TestValidateCycle(t *testing.T) {
	cfg := LauncherConfig{
		Programs: []ProgramDef{
			{ID: "a", Cmd: "node", DependsOn: []string{"b"}},
			{ID: "b", Cmd: "go", DependsOn: []string{"c"}},
			{ID: "c", Cmd: "python", DependsOn: []string{"a"}},
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for circular dependency")
	}
}

func TestValidateValid(t *testing.T) {
	cfg := LauncherConfig{
		Programs: []ProgramDef{
			{ID: "a", Cmd: "node"},
			{ID: "b", Cmd: "go", DependsOn: []string{"a"}},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
