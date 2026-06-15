package process

import (
	"context"
	"fmt"
	"io"
	"sync"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

// Pool manages multiple programs.
type Pool struct {
	mu       sync.RWMutex
	managers map[string]*Manager
	logger   io.Writer
}

// NewPool creates a Pool.
func NewPool(logger io.Writer) *Pool {
	return &Pool{
		managers: make(map[string]*Manager),
		logger:   logger,
	}
}

// Add registers a program definition and creates its Manager.
// Must be called before StartAll.
func (p *Pool) Add(cfg config.ProgramDef, logger io.Writer) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.managers[cfg.ID]; exists {
		return fmt.Errorf("program %q already registered", cfg.ID)
	}

	mgr := NewManager(cfg, logger)
	p.managers[cfg.ID] = mgr
	return nil
}

// Managers returns a copy of the managers map.
func (p *Pool) Managers() map[string]*Manager {
	p.mu.RLock()
	defer p.mu.RUnlock()
	m := make(map[string]*Manager, len(p.managers))
	for k, v := range p.managers {
		m[k] = v
	}
	return m
}

// StartAll starts all programs in parallel.
func (p *Pool) StartAll(ctx context.Context) error {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var wg sync.WaitGroup
	errCh := make(chan error, len(p.managers))

	for _, mgr := range p.managers {
		wg.Add(1)
		go func(m *Manager) {
			defer wg.Done()
			if err := m.Start(ctx); err != nil {
				errCh <- err
			}
		}(mgr)
	}

	wg.Wait()
	close(errCh)

	var firstErr error
	for err := range errCh {
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// StopAll stops all programs in parallel.
func (p *Pool) StopAll(ctx context.Context) error {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var wg sync.WaitGroup
	errCh := make(chan error, len(p.managers))

	for _, mgr := range p.managers {
		wg.Add(1)
		go func(m *Manager) {
			defer wg.Done()
			if err := m.Stop(); err != nil {
				errCh <- err
			}
		}(mgr)
	}

	wg.Wait()
	close(errCh)

	var firstErr error
	for err := range errCh {
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ManagerByID returns the manager for the given program ID, or nil if not found.
func (p *Pool) ManagerByID(id string) *Manager {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.managers[id]
}

// SnapshotItem is a thread-safe copy of a single manager's state.
type SnapshotItem struct {
	ID          string
	Cmd         string
	Args        []string
	Pid         int
	URL         string
	StatusText  string // "starting", "running", "stopped"
	HealthCheck *config.HealthCheckDef
}

func statusText(s config.ProcessStatus) string {
	switch s {
	case config.StatusStarting:
		return "starting"
	case config.StatusRunning:
		return "running"
	case config.StatusStopped:
		return "stopped"
	default:
		return "unknown"
	}
}

// Snapshot returns a copy of the current state of all managers.
func (p *Pool) Snapshot() []SnapshotItem {
	p.mu.RLock()
	defer p.mu.RUnlock()

	items := make([]SnapshotItem, 0, len(p.managers))
	for _, mgr := range p.managers {
		items = append(items, SnapshotItem{
			ID:          mgr.ID(),
			Cmd:         mgr.Cfg().Cmd,
			Args:        mgr.Cfg().Args,
			Pid:         mgr.PID(),
			URL:         mgr.Cfg().URL,
			StatusText:  statusText(mgr.Status()),
			HealthCheck: mgr.Cfg().HealthCheck,
		})
	}
	return items
}
