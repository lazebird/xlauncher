package log

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// MultiLogger manages per-program loggers backed by plain os.File (no rotation).
type MultiLogger struct {
	mu   sync.RWMutex
	dir  string
	logs map[string]io.WriteCloser
}

// NewMultiLogger creates a MultiLogger that writes logs to dir.
func NewMultiLogger(dir string) *MultiLogger {
	return &MultiLogger{
		dir:  dir,
		logs: make(map[string]io.WriteCloser),
	}
}

// Get returns the logger for the given program ID, creating one if needed.
// The log file is named after the program ID (e.g., "myapp.log").
func (m *MultiLogger) Get(programID, logFile string) (io.Writer, error) {
	if logFile == "" {
		logFile = programID + ".log"
	}

	m.mu.RLock()
	l, ok := m.logs[logFile]
	m.mu.RUnlock()
	if ok {
		return l, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Double-check after acquiring write lock.
	if l, ok := m.logs[logFile]; ok {
		return l, nil
	}

	if err := os.MkdirAll(m.dir, 0755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	path := filepath.Join(m.dir, logFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return nil, fmt.Errorf("open log file %s: %w", path, err)
	}
	m.logs[logFile] = f
	return f, nil
}

// Close closes all managed loggers.
func (m *MultiLogger) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for name, l := range m.logs {
		if err := l.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("close %s: %w", name, err)
		}
	}
	m.logs = make(map[string]io.WriteCloser)
	return firstErr
}
