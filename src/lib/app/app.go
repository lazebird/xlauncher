package app

import (
	"context"
	"encoding/json"
	"fmt"
	stdlog "log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
	xlog "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/log"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/process"
)

// App orchestrates the full lifecycle of managed programs.
type App struct {
	cfg    config.LauncherConfig
	pool   *process.Pool
	logger *xlog.MultiLogger
	sysLog *stdlog.Logger

	signalOnce sync.Once
	sigCh      chan os.Signal
}

// New creates an App from a LauncherConfig.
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

func (a *App) initSignal() *App {
	a.signalOnce.Do(func() {
		a.sigCh = make(chan os.Signal, 1)
		signal.Notify(a.sigCh, syscall.SIGINT, syscall.SIGTERM)
	})
	return a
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
		return a.runWithGUI(ctx, cancel)
	}

	<-a.initSignal().sigCh
	a.sysLog.Println("shutting down...")
	a.pool.StopAll(ctx)
	return a.logger.Close()
}

func (a *App) runWithGUI(ctx context.Context, cancel context.CancelFunc) error {
	statusFile, err := os.CreateTemp("", "xlauncher-*.json")
	if err != nil {
		return fmt.Errorf("create status file: %w", err)
	}
	statusPath := statusFile.Name()
	statusFile.Close()

	cmdDir, err := os.MkdirTemp("", "xlauncher-cmd-*")
	if err != nil {
		os.Remove(statusPath)
		return fmt.Errorf("create cmd dir: %w", err)
	}

	guiPath, err := findGUIBinary()
	if err != nil {
		os.RemoveAll(cmdDir)
		os.Remove(statusPath)
		return fmt.Errorf("find gui binary: %w", err)
	}

	updateCtx, updateStop := context.WithCancel(ctx)
	defer updateStop()
	go a.updateStatusFile(updateCtx, statusPath)

	cmdCtx, cmdStop := context.WithCancel(ctx)
	defer cmdStop()
	go a.pollCommands(cmdCtx, cmdDir)

	guiCmd := exec.CommandContext(ctx, guiPath, "--status-file", statusPath, "--cmd-dir", cmdDir)
	guiCmd.Stdout = a.sysLog.Writer()
	guiCmd.Stderr = a.sysLog.Writer()
	if err := guiCmd.Start(); err != nil {
		a.sysLog.Printf("gui start failed: %v", err)
		a.pool.StopAll(ctx)
		a.logger.Close()
		os.RemoveAll(cmdDir)
		os.Remove(statusPath)
		return fmt.Errorf("start gui: %w", err)
	}

	guiDone := make(chan error, 1)
	go func() {
		guiDone <- guiCmd.Wait()
	}()

	select {
	case <-guiDone:
		a.sysLog.Println("gui exited, shutting down...")
	case <-a.initSignal().sigCh:
		a.sysLog.Println("signal received, shutting down...")
		guiCmd.Process.Kill()
		<-guiDone
	}

	cancel()
	a.pool.StopAll(ctx)
	a.logger.Close()
	os.RemoveAll(cmdDir)
	os.Remove(statusPath)
	return nil
}

type statusProgram struct {
	ID          string `json:"id"`
	Cmd         string `json:"cmd"`
	Pid         int    `json:"pid"`
	Port        int    `json:"port"`
	Status      string `json:"status"`
	HealthCheck *struct {
		Type string `json:"type"`
		Port int    `json:"port"`
		URL  string `json:"url"`
	} `json:"health_check,omitempty"`
}

func statusString(s config.ProcessStatus) string {
	switch s {
	case config.StatusStarting:
		return "starting"
	case config.StatusRunning:
		return "running"
	default:
		return "stopped"
	}
}

func (a *App) updateStatusFile(ctx context.Context, path string) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	write := func() {
		progs := make([]statusProgram, 0)
		for _, m := range a.pool.Managers() {
			sp := statusProgram{
				ID:     m.ID(),
				Cmd:    m.Cfg().Cmd,
				Pid:    m.PID(),
				Port:   m.Cfg().Port,
				Status: statusString(m.Status()),
			}
			if hc := m.Cfg().HealthCheck; hc != nil {
				sp.HealthCheck = &struct {
					Type string `json:"type"`
					Port int    `json:"port"`
					URL  string `json:"url"`
				}{Type: string(hc.Type), Port: hc.Port, URL: hc.URL}
			}
			progs = append(progs, sp)
		}
		data, _ := json.Marshal(map[string]interface{}{
			"window_title": a.cfg.WindowTitle,
			"homepage_url": a.cfg.HomePageURL,
			"log_dir":      a.cfg.LogDir,
			"programs":     progs,
		})
		os.WriteFile(path, data, 0644)
	}

	write()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			write()
		}
	}
}

func (a *App) pollCommands(ctx context.Context, dir string) {
	cmdPath := filepath.Join(dir, "cmd.json")
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			data, err := os.ReadFile(cmdPath)
			if err != nil {
				continue
			}
			os.Remove(cmdPath)

			var cmd struct {
				Action    string `json:"action"`
				ProgramID string `json:"program_id"`
			}
			if err := json.Unmarshal(data, &cmd); err != nil {
				continue
			}
			switch cmd.Action {
			case "stop":
				mgr := a.pool.ManagerByID(cmd.ProgramID)
				if mgr != nil {
					go func() {
						if err := mgr.Stop(); err != nil {
							a.sysLog.Printf("stop %s: %v", cmd.ProgramID, err)
						}
					}()
				}
			case "restart":
				mgr := a.pool.ManagerByID(cmd.ProgramID)
				if mgr != nil {
					go func() {
						if err := mgr.Restart(ctx); err != nil {
							a.sysLog.Printf("restart %s: %v", cmd.ProgramID, err)
						}
					}()
				}
			}
		}
	}
}

func findGUIBinary() (string, error) {
	execPath, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(execPath)
		candidates := []string{
			filepath.Join(dir, "xlauncher-gui"),
			filepath.Join(dir, "xlauncher-gui.exe"),
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				return c, nil
			}
		}
	}

	if p, err := exec.LookPath("xlauncher-gui"); err == nil {
		return p, nil
	}

	return "", fmt.Errorf("xlauncher-gui not found in PATH or next to executable")
}

// RunHeadless starts all programs in non-GUI mode and waits for shutdown.
func (a *App) RunHeadless() error {
	guiMode := a.cfg.GUIMode
	a.cfg.GUIMode = false
	err := a.Run()
	a.cfg.GUIMode = guiMode
	return err
}
