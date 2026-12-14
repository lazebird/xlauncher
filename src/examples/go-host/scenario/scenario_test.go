package scenario

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func scenarioPath() string {
	return filepath.Join("..", "..", "scenarios.txt")
}

func TestLoadNodeService(t *testing.T) {
	s, err := Load(scenarioPath(), "node-service")
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "xlauncher - Node Service" || s.Homepage != "http://localhost:4101" {
		t.Fatalf("unexpected scenario: %+v", s)
	}
	if len(s.Programs) != 1 || s.Programs[0].ID != "node-api" || s.Programs[0].Args != "server/index.js" {
		t.Fatalf("unexpected programs: %+v", s.Programs)
	}
}

func TestLoadMultiApp(t *testing.T) {
	s, err := Load(scenarioPath(), "multi-app")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Programs) != 2 {
		t.Fatalf("want 2 programs, got %d", len(s.Programs))
	}
	want := []string{"backend", "frontend"}
	for i, id := range want {
		if s.Programs[i].ID != id {
			t.Fatalf("program[%d].ID = %q, want %q", i, s.Programs[i].ID, id)
		}
	}
}

func TestNames(t *testing.T) {
	names, err := Names(scenarioPath())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"node-service", "go-service", "multi-app"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
}

// TestSharedFieldsContract 导出规范字段序列，便于与 Rust 侧逐行对比。
// 字段顺序与值即两端共享的「逻辑契约」，Rust 侧有对应的等价测试。
func TestSharedFieldsContract(t *testing.T) {
	s, err := Load(scenarioPath(), "multi-app")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(s.Fields(), "\n")
	for _, want := range []string{
		"name=multi-app",
		"title=xlauncher - Multi App",
		"homepage=http://localhost:4104",
		"log_dir=data",
		"program=backend|backend|http://localhost:4103|",
		"program=frontend|web|http://localhost:4104|",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("shared fields missing %q; got:\n%s", want, joined)
		}
	}
}
