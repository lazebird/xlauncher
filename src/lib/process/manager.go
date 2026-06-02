package process

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib/platform"
)

// Manager controls the lifecycle of a single managed program.
type Manager struct {
	cfg          config.ProgramDef
	status       config.ProcessStatus
	cancel       context.CancelFunc
	done         chan struct{}
	ready        chan struct{}
	readyOnce    sync.Once
	proc         *platform.ProcessHandle
	logger       io.Writer
	onChanged    func(config.StatusChangeEvent)
	restartCount int
	started      time.Time

	mu sync.RWMutex
}

// NewManager creates a Manager from a ProgramDef.
func NewManager(cfg config.ProgramDef, logger io.Writer) *Manager {
	return &Manager{
		cfg:    cfg,
		status: config.StatusUnknown,
		done:   make(chan struct{}),
		ready:  make(chan struct{}),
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

// StartedAt returns the last start time of the managed process.
// Returns zero time if never started.
func (m *Manager) StartedAt() time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.started
}

// RestartCount returns the number of times the process has been restarted.
func (m *Manager) RestartCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.restartCount
}

// Start launches the program, runs health checks, and monitors it.
// If the program exits and restart is configured, it will be restarted automatically.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	m.status = config.StatusStarting
	m.restartCount = 0
	m.mu.Unlock()
	m.notify(config.StatusUnknown, config.StatusStarting, nil)

	ctx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()

	m.tryEmitLog("starting: %s %v", m.cfg.Cmd, m.cfg.Args)
	go m.runLoop(ctx)
	return nil
}

// Restart stops the process (if running) and starts it again.
func (m *Manager) Restart() error {
	if err := m.Stop(); err != nil {
		return err
	}
	ctx := context.Background()
	return m.Start(ctx)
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

	// Kill the current process (if any) with a timeout.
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

	<-m.done // Wait for runLoop to fully exit.

	// Ensure status is set to Stopped.
	m.mu.Lock()
	m.status = config.StatusStopped
	m.mu.Unlock()
	m.notify(config.StatusRunning, config.StatusStopped, nil)

	return nil
}

// WaitReady blocks until the initial health check completes or ctx is cancelled.
// Returns nil if healthy, an error if the health check failed or ctx cancelled.
func (m *Manager) WaitReady(ctx context.Context) error {
	select {
	case <-m.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.status == config.StatusRunning {
		return nil
	}
	return fmt.Errorf("program %s not healthy (status: %v)", m.cfg.ID, m.status)
}

// Wait blocks until the process exits (and is not restarted).
func (m *Manager) Wait() {
	<-m.done
}

func (m *Manager) runLoop(ctx context.Context) {
	defer close(m.done)

	for {
		// Check cancellation at the top of each loop iteration.
		// This prevents starting a new process after Stop() has been called.
		if ctx.Err() != nil {
			return
		}

		handle, err := platform.StartProcess(m.cfg.Cmd, m.cfg.Args, m.cfg.Env, m.cfg.WorkDir, m.logger)
		if err != nil {
			m.tryEmitLog("start failed: %v", err)
			m.mu.Lock()
			m.status = config.StatusError
			m.mu.Unlock()
			m.notify(config.StatusStarting, config.StatusError, err)
			m.readyOnce.Do(func() { close(m.ready) })
			return
		}

		m.mu.Lock()
		m.proc = handle
		m.started = time.Now()
		m.mu.Unlock()

		// Context may have been cancelled during StartProcess. If so, kill the
		// new process immediately and exit — no health check, no monitoring.
		if ctx.Err() != nil {
			handle.Cmd.Process.Kill()
			handle.Cmd.Wait()
			return
		}

		if err := runHealthCheck(ctx, m.cfg, m.logger); err != nil {
			handle.Cmd.Process.Kill()
			handle.Cmd.Wait()
			m.mu.Lock()
			m.proc = nil
			m.status = config.StatusError
			m.mu.Unlock()
			m.notify(config.StatusStarting, config.StatusError, err)
			m.tryEmitLog("health check failed: %v", err)
			m.readyOnce.Do(func() { close(m.ready) })
			return
		}

		m.mu.Lock()
		m.status = config.StatusRunning
		m.mu.Unlock()
		m.notify(config.StatusStarting, config.StatusRunning, nil)
		m.tryEmitLog("running (pid=%d)", handle.Cmd.Process.Pid)
		m.readyOnce.Do(func() { close(m.ready) })

		exitCh := make(chan error, 1)
		go func() {
			_, err := handle.Cmd.Process.Wait()
			exitCh <- err
		}()

		select {
		case <-ctx.Done():
			// Stop() was called. Kill the process and wait for it to exit.
			m.tryEmitLog("stopped by signal")
			handle.Cmd.Process.Kill()
			<-exitCh // wait for process to actually die

			m.mu.Lock()
			// Only update status if we haven't been set externally (e.g. by Stop).
			if m.status != config.StatusStopped {
				m.status = config.StatusStopped
			}
			m.mu.Unlock()
			m.notify(config.StatusRunning, config.StatusStopped, nil)
			return

		case exitErr := <-exitCh:
			if !m.shouldRestart(exitErr) {
				m.mu.Lock()
				m.status = config.StatusStopped
				m.mu.Unlock()
				m.notify(config.StatusRunning, config.StatusStopped, nil)
				m.tryEmitLog("process exited, not restarting")
				return
			}

			m.restartCount++
			if m.cfg.Restart.MaxRetry > 0 && m.restartCount > m.cfg.Restart.MaxRetry {
				m.mu.Lock()
				m.status = config.StatusError
				m.mu.Unlock()
				m.notify(config.StatusRunning, config.StatusError,
					fmt.Errorf("max retries reached (%d)", m.cfg.Restart.MaxRetry))
				m.tryEmitLog("max retries (%d) reached, giving up", m.cfg.Restart.MaxRetry)
				return
			}

			m.mu.Lock()
			m.status = config.StatusRestarting
			m.mu.Unlock()
			m.notify(config.StatusRunning, config.StatusRestarting, nil)
			m.tryEmitLog("restart attempt %d/%d", m.restartCount, m.cfg.Restart.MaxRetry)

			delay := m.cfg.Restart.Delay.Duration
			if delay <= 0 {
				delay = time.Second
			}
			select {
			case <-ctx.Done():
				m.tryEmitLog("restart cancelled")
				return
			case <-time.After(delay):
			}
		}
	}
}

func (m *Manager) shouldRestart(_ error) bool {
	rd := m.cfg.Restart
	if rd == nil {
		return false
	}
	switch rd.Mode {
	case config.RestartAlways:
		return true
	case config.RestartOnFail:
		// The process exited naturally (not via Stop). Treat as a failure.
		return true
	default:
		return false
	}
}

func (m *Manager) tryEmitLog(format string, args ...interface{}) {
	if m.logger == nil {
		return
	}
	fmt.Fprintf(m.logger, format+"\n", args...)
}

func (m *Manager) notify(from, to config.ProcessStatus, err error) {
	if m.onChanged == nil {
		return
	}
	m.onChanged(config.StatusChangeEvent{
		ProgramID: m.cfg.ID,
		From:      from,
		To:        to,
		Err:       err,
	})
}

// OnChanged registers a callback for status change events.
func (m *Manager) OnChanged(fn func(config.StatusChangeEvent)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onChanged = fn
}
