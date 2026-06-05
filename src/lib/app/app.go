package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/gui"
	applog "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/log"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/process"
)

// App is the top-level application orchestrator.
type App struct {
	cfg  config.LauncherConfig
	pool *process.Pool
	logw io.Writer
}

// New creates an App from a config.
func New(cfg config.LauncherConfig) *App {
	return &App{cfg: cfg}
}

// Run launches the process pool and the GUI, then blocks until the GUI closes.
func (a *App) Run() error {
	if err := a.setupLogger(); err != nil {
		return err
	}

	a.pool = process.NewPool(a.logw)

	for _, prog := range a.cfg.Programs {
		progLog := a.programLogger(prog.ID)
		if err := a.pool.Add(prog, progLog); err != nil {
			fmt.Fprintf(a.logw, "add program %q: %v\n", prog.ID, err)
		}
	}

	// Start all programs in background.
	go func() {
		if err := a.pool.StartAll(context.Background()); err != nil {
			fmt.Fprintf(a.logw, "start error: %v\n", err)
		}
	}()

	// Run the GUI (blocks on Fyne event loop).
	gui.Run(gui.Config{
		Title:    a.cfg.WindowTitle,
		Homepage: a.cfg.HomePageURL,
		LogDir:   a.cfg.LogDir,
		IconPath: a.cfg.IconPath,
		Status: func() []gui.ProgramStatus {
			items := a.pool.Snapshot()
			progs := make([]gui.ProgramStatus, len(items))
			for i, item := range items {
				p := gui.ProgramStatus{
					ID:     item.ID,
					Cmd:    item.Cmd,
					Pid:    item.Pid,
					Port:   item.Port,
					Status: item.StatusText,
				}
				if item.HealthCheck != nil {
					p.HealthCheck = &struct {
						Type string
						Port int
						URL  string
					}{
						Type: string(item.HealthCheck.Type),
						Port: item.HealthCheck.Port,
						URL:  item.HealthCheck.URL,
					}
				}
				progs[i] = p
			}
			return progs
		},
		OnStop: func(id string) {
			mgr := a.pool.ManagerByID(id)
			if mgr != nil {
				if err := mgr.Stop(); err != nil {
					fmt.Fprintf(a.logw, "stop %q: %v\n", id, err)
				}
			}
		},
		OnRestart: func(id string) {
			go func() {
				mgr := a.pool.ManagerByID(id)
				if mgr != nil {
					if err := mgr.Restart(context.Background()); err != nil {
						fmt.Fprintf(a.logw, "restart %q: %v\n", id, err)
					}
				}
			}()
		},
		OnOpen: func(id string) {
			mgr := a.pool.ManagerByID(id)
			if mgr == nil {
				return
			}
			port := mgr.Cfg().Port
			if port > 0 {
				url := fmt.Sprintf("http://localhost:%d", port)
				fmt.Fprintf(a.logw, "open %s\n", url)
			}
		},
	})

	// GUI closed — stop all programs.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.pool.StopAll(ctx); err != nil {
		return fmt.Errorf("stop all: %w", err)
	}
	return nil
}

func (a *App) setupLogger() error {
	if a.cfg.LogDir == "" {
		a.cfg.LogDir = "data"
	}
	abs := a.cfg.LogDir
	if !filepath.IsAbs(abs) {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		abs = filepath.Join(wd, abs)
	}
	// 将解析后的绝对路径写回配置，供 GUI 层打开日志目录时使用
	a.cfg.LogDir = abs
	if err := os.MkdirAll(abs, 0755); err != nil {
		return err
	}

	f, err := os.OpenFile(filepath.Join(abs, "xlauncher.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	a.logw = io.MultiWriter(applog.Stderr, f)
	return nil
}

func (a *App) programLogger(id string) io.Writer {
	dir := a.cfg.LogDir
	if !filepath.IsAbs(dir) {
		wd, _ := os.Getwd()
		dir = filepath.Join(wd, dir)
	}
	f, err := os.OpenFile(filepath.Join(dir, id+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return a.logw
	}
	return io.MultiWriter(a.logw, f)
}
