package embed

import (
	"fmt"
	"os"
	"path/filepath"
)

// TempManager creates and manages a temporary directory for extracted files.
type TempManager struct {
	Dir string
}

// NewTempManager creates a temporary directory with the given prefix.
func NewTempManager(prefix string) (*TempManager, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	return &TempManager{Dir: dir}, nil
}

// Path returns a subpath within the temp directory.
func (tm *TempManager) Path(elem ...string) string {
	parts := append([]string{tm.Dir}, elem...)
	return filepath.Join(parts...)
}

// Cleanup removes the temporary directory and all contents.
func (tm *TempManager) Cleanup() error {
	return os.RemoveAll(tm.Dir)
}
