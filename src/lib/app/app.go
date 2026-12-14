package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib/gui"
	applog "github.com/lazebird/xlauncher/src/lib/log"
	"github.com/lazebird/xlauncher/src/lib/platform"
	"github.com/lazebird/xlauncher/src/lib/process"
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

	// GUI 视图层：配置与动作协议遵循 main 分支的 doc/CONTRACT.md v1.2。
	guiErr := gui.Run(gui.Config{
		Title:    a.cfg.WindowTitle,
		Homepage: a.cfg.HomePageURL,
		Detail:   a.cfg.Detail,
		Note:     a.cfg.Note,
		LogDir:   a.cfg.LogDir,
		IconPath: a.cfg.IconPath,
		Status: func() []gui.ProgramStatus {
			items := a.pool.Snapshot()
			progs := make([]gui.ProgramStatus, len(items))
			for i, item := range items {
				progs[i] = gui.ProgramStatus{
					ID:     item.ID,
					Cmd:    item.Cmd,
					Pid:    item.Pid,
					URL:    item.URL,
					State:  item.State,
					Status: item.StatusText,
				}
			}
			return progs
		},
		OnAction: a.handleAction,
	})
	if guiErr != nil {
		fmt.Fprintf(a.logw, "gui error: %v\n", guiErr)
	}

	// GUI closed — stop all programs.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.pool.StopAll(ctx); err != nil {
		return fmt.Errorf("stop all: %w", err)
	}
	return nil
}

// handleAction 实现统一 Action 协议（契约第 4 节）。
// 耗时操作放到后台 goroutine，避免阻塞 Fyne 事件循环。
func (a *App) handleAction(action gui.Action) {
	switch action.Kind {
	case gui.ActionStart, gui.ActionStop, gui.ActionRestart:
		go func() {
			mgr := a.pool.ManagerByID(action.ID)
			if mgr == nil {
				return
			}
			var err error
			switch action.Kind {
			case gui.ActionStart:
				err = mgr.Start(context.Background())
			case gui.ActionStop:
				err = mgr.Stop()
			case gui.ActionRestart:
				err = mgr.Restart(context.Background())
			}
			if err != nil {
				fmt.Fprintf(a.logw, "%s %q: %v\n", action.Kind, action.ID, err)
			}
		}()
	case gui.ActionOpen:
		mgr := a.pool.ManagerByID(action.ID)
		if mgr == nil || mgr.Cfg().URL == "" {
			return
		}
		a.openURL(mgr.Cfg().URL)
	case gui.ActionOpenHome:
		if a.cfg.HomePageURL != "" {
			a.openURL(a.cfg.HomePageURL)
		}
	case gui.ActionOpenLogs:
		if a.cfg.LogDir != "" {
			if err := platform.OpenDir(a.cfg.LogDir); err != nil {
				fmt.Fprintf(a.logw, "open logs: %v\n", err)
			}
		}
	case gui.ActionQuit:
		// 记录退出原因；窗口关闭后 Run 返回，统一在 Run 末尾停止所有程序。
		fmt.Fprintf(a.logw, "exit reason: user quit from GUI\n")
	}
}

func (a *App) openURL(raw string) {
	if err := platform.OpenURL(raw); err != nil {
		fmt.Fprintf(a.logw, "open %s: %v\n", raw, err)
	}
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
