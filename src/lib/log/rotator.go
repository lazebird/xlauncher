package log

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const (
	defaultMaxSize    = 10 << 20 // 10 MB
	defaultMaxBackups = 3
)

// RotatingLogger writes to a file with automatic rotation by size.
// Zero values use sensible defaults.
type RotatingLogger struct {
	mu         sync.Mutex
	file       *os.File
	dir        string
	name       string
	maxSize    int64
	maxBackups int
}

// NewRotatingLogger creates a new RotatingLogger.
// If maxSize <= 0, 10 MB is used. If maxBackups <= 0, 3 is used.
func NewRotatingLogger(dir, name string, maxSize int64, maxBackups int) (*RotatingLogger, error) {
	if dir == "" {
		dir = "."
	}
	if maxSize <= 0 {
		maxSize = defaultMaxSize
	}
	if maxBackups <= 0 {
		maxBackups = defaultMaxBackups
	}
	l := &RotatingLogger{
		dir:        dir,
		name:       name,
		maxSize:    maxSize,
		maxBackups: maxBackups,
	}
	if err := l.openFile(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *RotatingLogger) openFile() error {
	if err := os.MkdirAll(l.dir, 0755); err != nil {
		return fmt.Errorf("create log dir %s: %w", l.dir, err)
	}
	path := filepath.Join(l.dir, l.name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", path, err)
	}
	l.file = f
	return nil
}

// Write implements io.Writer.
func (l *RotatingLogger) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file == nil {
		return 0, fmt.Errorf("logger is closed")
	}

	if err := l.rotateIfNeeded(); err != nil {
		return 0, err
	}
	return l.file.Write(p)
}

// Close closes the underlying file.
func (l *RotatingLogger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file == nil {
		return nil
	}
	return l.file.Close()
}

func (l *RotatingLogger) rotateIfNeeded() error {
	stat, err := l.file.Stat()
	if err != nil {
		return fmt.Errorf("stat log file: %w", err)
	}
	if stat.Size() < l.maxSize {
		return nil
	}

	l.file.Close()
	l.file = nil

	basePath := filepath.Join(l.dir, l.name)

	for i := l.maxBackups - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", basePath, i)
		older := fmt.Sprintf("%s.%d", basePath, i+1)
		if _, err := os.Stat(old); err == nil {
			os.Rename(old, older)
		}
	}

	os.Rename(basePath, basePath+".1")

	return l.openFile()
}

// CleanOldBackups removes backup files beyond maxBackups.
func (l *RotatingLogger) CleanOldBackups() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	pattern := filepath.Join(l.dir, l.name+".*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	sort.Slice(matches, func(i, j int) bool { return matches[i] > matches[j] })
	for i := l.maxBackups; i < len(matches); i++ {
		os.Remove(matches[i])
	}
	return nil
}

var _ io.WriteCloser = (*RotatingLogger)(nil)
