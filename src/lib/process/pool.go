package process

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/lazebird/xlauncher/src/lib/config"
)

// Pool manages multiple programs.
type Pool struct {
	mu       sync.RWMutex
	managers []*Manager
	logger   io.Writer
}

// NewPool creates a Pool.
func NewPool(logger io.Writer) *Pool {
	return &Pool{
		logger: logger,
	}
}

// Add registers a program definition and creates its Manager.
// Must be called before StartAll.
func (p *Pool) Add(cfg config.ProgramDef, logger io.Writer) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, mgr := range p.managers {
		if mgr.ID() == cfg.ID {
			return fmt.Errorf("program %q already registered", cfg.ID)
		}
	}

	mgr := NewManager(cfg, logger)
	p.managers = append(p.managers, mgr)
	return nil
}

// Managers returns a copy of the managers slice.
func (p *Pool) Managers() []*Manager {
	p.mu.RLock()
	defer p.mu.RUnlock()
	m := make([]*Manager, len(p.managers))
	copy(m, p.managers)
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
	for _, mgr := range p.managers {
		if mgr.ID() == id {
			return mgr
		}
	}
	return nil
}

// SnapshotItem is a thread-safe copy of a single manager's state.
type SnapshotItem struct {
	ID          string
	Cmd         string
	Args        []string
	Pid         int
	URL         string
	State       string // 契约状态键：starting/running/stopping/stopped/failed
	StatusText  string // Deprecated: 使用 State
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
		state := statusText(mgr.Status())
		items = append(items, SnapshotItem{
			ID:          mgr.ID(),
			Cmd:         mgr.Cfg().Cmd,
			Args:        mgr.Cfg().Args,
			Pid:         mgr.PID(),
			URL:         mgr.Cfg().URL,
			State:       state,
			StatusText:  state,
			HealthCheck: mgr.Cfg().HealthCheck,
		})
	}
	return items
}
