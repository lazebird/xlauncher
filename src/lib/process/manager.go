package process

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/platform"
)

// Manager controls the lifecycle of a single managed program.
type Manager struct {
	cfg    config.ProgramDef
	status config.ProcessStatus
	cancel context.CancelFunc
	done   chan struct{}
	proc   *platform.ProcessHandle
	logger io.Writer

	mu sync.RWMutex
}

// NewManager creates a Manager from a ProgramDef.
func NewManager(cfg config.ProgramDef, logger io.Writer) *Manager {
	return &Manager{
		cfg:    cfg,
		status: config.StatusStarting,
		done:   make(chan struct{}),
		logger: logger,
	}
}

// Status returns the current process status.
func (m *Manager) Status() config.ProcessStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// ID returns the program ID.
func (m *Manager) ID() string { return m.cfg.ID }

// Cfg returns the program definition.
func (m *Manager) Cfg() config.ProgramDef { return m.cfg }

// PID returns the process ID, or -1 if the process is not running.
func (m *Manager) PID() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.proc == nil || m.proc.Cmd.Process == nil {
		return -1
	}
	return m.proc.Cmd.Process.Pid
}

// Start launches the program, runs health checks, and monitors it until exit.
func (m *Manager) Start(ctx context.Context) error {
	m.tryEmitLog("starting: %s %v", m.cfg.Cmd, m.cfg.Args)

	ctx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()

	handle, err := platform.StartProcess(m.cfg.Cmd, m.cfg.Args, m.cfg.Env, m.cfg.WorkDir, m.logger)
	if err != nil {
		m.tryEmitLog("start failed: %v", err)
		m.mu.Lock()
		m.status = config.StatusStopped
		close(m.done)
		m.mu.Unlock()
		return fmt.Errorf("start %s: %w", m.cfg.ID, err)
	}

	m.mu.Lock()
	m.proc = handle
	m.mu.Unlock()

	// Context may have been cancelled during StartProcess.
	if ctx.Err() != nil {
		handle.Cmd.Process.Kill()
		handle.Cmd.Wait()
		m.mu.Lock()
		close(m.done)
		m.mu.Unlock()
		return ctx.Err()
	}

	// Run health check if configured.
	if err := runHealthCheck(ctx, m.cfg, m.logger); err != nil {
		handle.Cmd.Process.Kill()
		handle.Cmd.Wait()
		m.mu.Lock()
		m.proc = nil
		m.status = config.StatusStopped
		close(m.done)
		m.mu.Unlock()
		m.tryEmitLog("health check failed: %v", err)
		return fmt.Errorf("health check %s: %w", m.cfg.ID, err)
	}

	m.mu.Lock()
	m.status = config.StatusRunning
	m.mu.Unlock()
	m.tryEmitLog("running (pid=%d)", handle.Cmd.Process.Pid)

	go m.waitExit(ctx, handle)
	return nil
}

func (m *Manager) waitExit(ctx context.Context, handle *platform.ProcessHandle) {
	defer close(m.done)

	exitCh := make(chan error, 1)
	go func() {
		_, err := handle.Cmd.Process.Wait()
		exitCh <- err
	}()

	select {
	case <-ctx.Done():
		m.tryEmitLog("stopped by signal")
		if err := handle.Cmd.Process.Kill(); err != nil {
			m.tryEmitLog("kill failed: %v", err)
		}
		select {
		case <-exitCh:
		case <-time.After(5 * time.Second):
			m.tryEmitLog("timeout waiting for process exit after kill")
		}
	case <-exitCh:
		m.tryEmitLog("process exited")
	}

	m.mu.Lock()
	m.status = config.StatusStopped
	m.mu.Unlock()
}

// Stop terminates the program gracefully, then forcefully if needed.
func (m *Manager) Stop() error {
	m.mu.Lock()
	cancel := m.cancel
	proc := m.proc
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	if proc != nil && proc.Cmd.Process != nil {
		done := make(chan struct{}, 1)
		go func() {
			proc.Cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			proc.Cmd.Process.Kill()
			<-done
		}
	}

	<-m.done
	return nil
}

// Restart stops the program and starts it again with a fresh lifecycle.
func (m *Manager) Restart(ctx context.Context) error {
	m.tryEmitLog("restarting: %s", m.cfg.ID)

	m.mu.Lock()
	hasCancel := m.cancel != nil
	m.mu.Unlock()

	if hasCancel {
		if err := m.Stop(); err != nil {
			return err
		}
	}

	m.mu.Lock()
	m.done = make(chan struct{})
	m.mu.Unlock()

	return m.Start(ctx)
}

// Wait blocks until the process exits.
func (m *Manager) Wait() {
	<-m.done
}

func (m *Manager) tryEmitLog(format string, args ...interface{}) {
	if m.logger == nil {
		return
	}
	fmt.Fprintf(m.logger, format+"\n", args...)
}
