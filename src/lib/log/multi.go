package log

import (
	"fmt"
	"io"
	"path/filepath"
	"sync"
)

// MultiLogger manages per-program loggers.
type MultiLogger struct {
	mu    sync.RWMutex
	dir   string
	logs  map[string]io.WriteCloser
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

	ext := filepath.Ext(logFile)
	name := logFile[:len(logFile)-len(ext)]

	l, err := NewRotatingLogger(m.dir, name+ext, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("create logger for %s: %w", programID, err)
	}
	m.logs[logFile] = l
	return l, nil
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
