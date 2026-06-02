package process

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/lazebird/xlauncher/src/lib/config"
)

// Pool manages multiple programs with dependency ordering and status notifications.
type Pool struct {
	mu         sync.RWMutex
	managers   map[string]*Manager
	logger     io.Writer
	subscriber func(config.StatusChangeEvent)
}

// NewPool creates a Pool.
// logger is used for pool-level log messages; program-specific logs are set per-Manager.
func NewPool(logger io.Writer) *Pool {
	return &Pool{
		managers: make(map[string]*Manager),
		logger:   logger,
	}
}

// Subscribe registers a callback for status change events.
func (p *Pool) Subscribe(fn func(config.StatusChangeEvent)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.subscriber = fn
	// Wire the callback to all existing managers.
	for _, m := range p.managers {
		m.OnChanged(fn)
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
	if p.subscriber != nil {
		mgr.OnChanged(p.subscriber)
	}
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

// StartAll resolves dependency order and starts all programs.
// Programs are started in batches: programs in the same batch start in parallel,
// batches are started sequentially.
func (p *Pool) StartAll(ctx context.Context) error {
	programs := p.listPrograms()

	batches, err := ResolveStartOrder(programs)
	if err != nil {
		return fmt.Errorf("resolve start order: %w", err)
	}

	for batchIdx, batch := range batches {
		if len(batch) == 0 {
			continue
		}

		var wg sync.WaitGroup
		errCh := make(chan error, len(batch))

		for _, prog := range batch {
			mgr := p.managers[prog.ID]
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

		for err := range errCh {
			if err != nil {
				return fmt.Errorf("batch %d: %w", batchIdx, err)
			}
		}
	}

	return nil
}

// StopAll stops all programs in reverse dependency order.
func (p *Pool) StopAll(ctx context.Context) error {
	programs := p.listPrograms()

	batches, err := ResolveStartOrder(programs)
	if err != nil {
		return err
	}

	// Reverse order: stop last batch first.
	for batchIdx := len(batches) - 1; batchIdx >= 0; batchIdx-- {
		batch := batches[batchIdx]
		if len(batch) == 0 {
			continue
		}

		var wg sync.WaitGroup
		errCh := make(chan error, len(batch))

		for _, prog := range batch {
			mgr := p.managers[prog.ID]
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

		for err := range errCh {
			if err != nil {
				return fmt.Errorf("stop batch %d: %w", batchIdx, err)
			}
		}
	}

	return nil
}

// ManagerByID returns the manager for the given program ID, or nil if not found.
func (p *Pool) ManagerByID(id string) *Manager {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.managers[id]
}

func (p *Pool) listPrograms() []config.ProgramDef {
	p.mu.RLock()
	defer p.mu.RUnlock()

	programs := make([]config.ProgramDef, 0, len(p.managers))
	for _, m := range p.managers {
		programs = append(programs, m.cfg)
	}
	return programs
}
