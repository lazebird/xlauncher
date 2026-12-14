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
		status: config.StatusStopped,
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

// resetLifecycle resets the manager to a clean, unstarted state and returns
// a fresh done channel. Callers must hold m.mu. The previous done channel is
// leaked on purpose: it may have been closed by a previous lifecycle, and
// closing it again would panic the whole launcher process.
func (m *Manager) resetLifecycle() {
	m.proc = nil
	m.cancel = nil
	m.done = make(chan struct{})
}

// Start launches the program, runs health checks, and monitors it until exit.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	// 每次 Start 都重建生命周期状态，保证可以重复调用：
	// 上一次 waitExit/失败路径可能已 close 旧 done，close 已关闭的 channel
	// 会 panic 整个进程（例如端口冲突时进程秒退 + GUI 启动按钮再次触发 Start）。
	if m.status != config.StatusStopped {
		// 仍在启动中/运行中时拒绝重入；调用方应先 Stop。
		m.mu.Unlock()
		return fmt.Errorf("start %s: not stopped (current=%d)", m.cfg.ID, m.status)
	}
	m.resetLifecycle()
	m.status = config.StatusStarting
	m.mu.Unlock()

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
		m.status = config.StatusStopped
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
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	defer close(done)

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
	done := m.done
	m.mu.Unlock()

	if cancel == nil && proc == nil {
		return nil
	}

	if cancel != nil {
		cancel()
	}

	if proc != nil && proc.Cmd.Process != nil {
		waitDone := make(chan struct{}, 1)
		go func() {
			proc.Cmd.Wait()
			close(waitDone)
		}()
		select {
		case <-waitDone:
		case <-time.After(5 * time.Second):
			proc.Cmd.Process.Kill()
			<-waitDone
		}
	}

	<-done
	return nil
}

// Restart stops the program and starts it again with a fresh lifecycle.
func (m *Manager) Restart(ctx context.Context) error {
	m.tryEmitLog("restarting: %s", m.cfg.ID)

	if err := m.Stop(); err != nil {
		return err
	}
	return m.Start(ctx)
}

// Wait blocks until the process exits.
func (m *Manager) Wait() {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	<-done
}

func (m *Manager) tryEmitLog(format string, args ...interface{}) {
	if m.logger == nil {
		return
	}
	fmt.Fprintf(m.logger, format+"\n", args...)
}
