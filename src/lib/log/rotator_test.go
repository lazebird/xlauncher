package log

import (
	"os"
	"testing"
)

func TestRotatingLoggerWriteAndRotate(t *testing.T) {
	dir := t.TempDir()
	name := "test.log"

	l, err := NewRotatingLogger(dir, name, 100, 2)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	data := make([]byte, 60)
	for i := range data {
		data[i] = 'A'
	}

	for i := 0; i < 5; i++ {
		if _, err := l.Write(data); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}

	l.Close()

	// Should have rotated at least once.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) < 2 {
		t.Fatalf("expected at least 2 files after rotation, got %d", len(entries))
	}
}

func TestRotatingLoggerDefaults(t *testing.T) {
	l, err := NewRotatingLogger("", "test.log", 0, 0)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	defer l.Close()
	defer os.Remove("test.log")
	defer os.Remove("test.log.1")

	if _, err := l.Write([]byte("hello")); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestRotatingLoggerClose(t *testing.T) {
	dir := t.TempDir()
	l, err := NewRotatingLogger(dir, "close.log", 0, 0)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestMultiLoggerGet(t *testing.T) {
	dir := t.TempDir()
	ml := NewMultiLogger(dir)

	w, err := ml.Get("app1", "")
	if err != nil {
		t.Fatalf("get logger: %v", err)
	}
	if _, err := w.Write([]byte("test")); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Same logger should be returned on second get.
	w2, err := ml.Get("app1", "")
	if err != nil {
		t.Fatalf("get logger again: %v", err)
	}
	if w != w2 {
		t.Fatal("expected same writer for same id")
	}

	ml.Close()
}

func TestMultiLoggerCloseError(t *testing.T) {
	dir := t.TempDir()
	ml := NewMultiLogger(dir)

	ml.Get("a", "")
	ml.Get("b", "")

	if err := ml.Close(); err != nil {
		t.Fatalf("close multi logger: %v", err)
	}
}


