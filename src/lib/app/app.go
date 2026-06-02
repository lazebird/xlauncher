package app

import (
	"context"
	"fmt"
	stdlog "log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib/gui"
	xlog "github.com/lazebird/xlauncher/src/lib/log"
	"github.com/lazebird/xlauncher/src/lib/process"
)

// App orchestrates the full lifecycle of managed programs.
type App struct {
	cfg    config.LauncherConfig
	pool   *process.Pool
	logger *xlog.MultiLogger
	sysLog *stdlog.Logger

	// signalOnce ensures signal.Notify is only called once per App lifetime.
	signalOnce sync.Once
	// sigCh receives OS signals for graceful shutdown.
	sigCh chan os.Signal
}

// New creates an App from a validated LauncherConfig.
// The system logger is initialized before config validation so that startup
// errors are always captured in the log file.
func New(cfg config.LauncherConfig) (*App, error) {
	logDir := cfg.LogDir
	if logDir == "" {
		logDir = "data"
	}

	ml := xlog.NewMultiLogger(logDir)
	sysWriter, err := ml.Get("system", "xlauncher.log")
	if err != nil {
		return nil, fmt.Errorf("create system logger: %w", err)
	}
	sysLogger := stdlog.New(sysWriter, "[xlauncher] ", stdlog.LstdFlags)
	sysLogger.Println("xlauncher starting...")

	if err := cfg.Validate(); err != nil {
		sysLogger.Printf("invalid config: %v", err)
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	a := &App{
		cfg:    cfg,
		pool:   process.NewPool(sysLogger.Writer()),
		logger: ml,
		sysLog: sysLogger,
	}

	for _, prog := range cfg.Programs {
		progLog, err := ml.Get(prog.ID, prog.LogFile)
		if err != nil {
			return nil, fmt.Errorf("create logger for %s: %w", prog.ID, err)
		}
		if err := a.pool.Add(prog, progLog); err != nil {
			return nil, fmt.Errorf("add program %s: %w", prog.ID, err)
		}
	}

	return a, nil
}

// Run starts all programs and waits for a shutdown signal.
func (a *App) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := a.pool.StartAll(ctx); err != nil {
		return fmt.Errorf("start programs: %w", err)
	}

	a.sysLog.Println("all programs started")

	if a.cfg.GUIMode {
		quitCh := make(chan struct{})
		var quitOnce sync.Once
		quit := func() {
			quitOnce.Do(func() {
				close(quitCh)
			})
		}
		g := gui.New(a.pool, a.cfg, quit)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-quitCh:
			case <-a.initSignal().sigCh:
				// Received OS signal — stop the GUI so g.Run() returns.
				quit()
			}
			a.sysLog.Println("shutting down...")
			cancel()
			if err := a.pool.StopAll(context.Background()); err != nil {
				a.sysLog.Printf("stop programs: %v", err)
			}
			g.Close()
		}()
		g.Run()
		wg.Wait()
	} else {
		<-a.initSignal().sigCh
		a.sysLog.Println("shutting down...")
		if err := a.pool.StopAll(ctx); err != nil {
			return fmt.Errorf("stop programs: %w", err)
		}
	}

	return a.logger.Close()
}

// initSignal lazily creates a single signal-notify channel.
// This ensures signal.Notify is registered only once per App lifetime,
// avoiding accumulated registrations on repeated calls.
func (a *App) initSignal() *App {
	a.signalOnce.Do(func() {
		a.sigCh = make(chan os.Signal, 1)
		signal.Notify(a.sigCh, syscall.SIGINT, syscall.SIGTERM)
	})
	return a
}

// RunHeadless starts all programs in non-GUI mode and waits for shutdown.
func (a *App) RunHeadless() error {
	guiMode := a.cfg.GUIMode
	a.cfg.GUIMode = false
	err := a.Run()
	a.cfg.GUIMode = guiMode
	return err
}
