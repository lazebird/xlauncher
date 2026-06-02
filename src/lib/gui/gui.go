package gui

import (
	"fmt"
	"os/exec"
	"runtime"
	"sync"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib/process"
)

// GUI manages the Fyne application lifecycle.
type GUI struct {
	cfg     config.LauncherConfig
	pool    *process.Pool
	cards   map[string]*programCard
	onQuit  func()
	quitOnce sync.Once

	fyneApp fyne.App
	window  fyne.Window
}

// New creates a GUI bound to the given pool and config.
// onQuit is called when the user clicks Quit or closes the window.
func New(pool *process.Pool, cfg config.LauncherConfig, onQuit func()) *GUI {
	g := &GUI{
		cfg:    cfg,
		pool:   pool,
		cards:  make(map[string]*programCard),
		onQuit: onQuit,
	}
	g.build()
	return g
}

// Run shows the window and starts the event loop. Blocks until the window closes.
func (g *GUI) Run() {
	g.window.Show()
	g.pool.Subscribe(func(ev config.StatusChangeEvent) {
		fyne.Do(func() {
			if c, ok := g.cards[ev.ProgramID]; ok {
				c.updateStatus(ev.To)
			}
		})
	})
	for id, mgr := range g.pool.Managers() {
		if c, ok := g.cards[id]; ok {
			c.updateStatus(mgr.Status())
		}
	}
	g.fyneApp.Run()
}

// Close forces the window to close.
func (g *GUI) Close() {
	g.fireQuit()
	fyne.DoAndWait(func() {
		g.window.Close()
	})
}

func (g *GUI) fireQuit() {
	g.quitOnce.Do(func() {
		if g.onQuit != nil {
			g.onQuit()
		}
	})
}

func (g *GUI) build() {
	title := g.cfg.WindowTitle
	if title == "" {
		title = "xlauncher"
	}
	g.fyneApp = app.New()
	g.fyneApp.Settings().SetTheme(newXTheme())
	g.window = g.fyneApp.NewWindow(title)
	g.window.Resize(fyne.NewSize(520, 480))
	cardList := container.NewVBox()
	for _, prog := range g.cfg.Programs {
		c := newProgramCard(prog, g.onStopProgram)
		g.cards[prog.ID] = c
		cardList.Add(c.widget)
	}
	scroll := container.NewVScroll(cardList)
	toolbar := g.buildToolbar()
	content := container.NewBorder(nil, toolbar, nil, nil, scroll)
	g.window.SetContent(content)
	g.window.SetCloseIntercept(g.fireQuit)
}

func (g *GUI) buildToolbar() fyne.CanvasObject {
	homeBtn := widget.NewButtonWithIcon("Home", theme.HomeIcon(), func() {
		g.openURL(g.cfg.HomePageURL)
	})
	logBtn := widget.NewButtonWithIcon("Logs", theme.FolderIcon(), func() {
		g.openDir(g.cfg.LogDir)
	})
	quitBtn := widget.NewButtonWithIcon("Quit", theme.CancelIcon(), g.fireQuit)

	return container.NewBorder(
		nil, nil, nil, nil,
		container.NewHBox(
			container.NewPadded(homeBtn),
			container.NewPadded(logBtn),
			container.NewPadded(quitBtn),
		),
	)
}

func (g *GUI) onStopProgram(id string) {
	mgr := g.pool.ManagerByID(id)
	if mgr == nil {
		return
	}
	go func() {
		if err := mgr.Stop(); err != nil {
			fmt.Printf("stop %s: %v\n", id, err)
		}
	}()
}

func (g *GUI) openURL(url string) {
	if url == "" {
		return
	}
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd = "cmd"
		args = []string{"/c", "start", url}
	case "darwin":
		cmd = "open"
		args = []string{url}
	default:
		cmd = "xdg-open"
		args = []string{url}
	}
	exec.Command(cmd, args...).Start()
}

func (g *GUI) openDir(dir string) {
	if dir == "" {
		dir = "."
	}
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd = "explorer"
		args = []string{dir}
	case "darwin":
		cmd = "open"
		args = []string{dir}
	default:
		cmd = "xdg-open"
		args = []string{dir}
	}
	exec.Command(cmd, args...).Start()
}
