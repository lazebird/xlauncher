package gui

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ProgramStatus mirrors the status of a single managed program for the GUI.
type ProgramStatus struct {
	ID          string
	Cmd         string
	Pid         int
	Port        int
	Status      string // "starting" | "running" | "stopped"
	HealthCheck *struct {
		Type string
		Port int
		URL  string
	}
}

// Config configures the GUI window.
type Config struct {
	Title    string
	Homepage string
	LogDir   string
	IconPath string

	// Status returns the current snapshot of all programs.
	// Called periodically from a background goroutine.
	Status func() []ProgramStatus

	// Callbacks for user actions.
	OnStop    func(id string)
	OnRestart func(id string)
	OnOpen    func(id string) // opens the program's URL (port-based)
}

// GUI holds the state of the Fyne window.
type GUI struct {
	cfg Config

	cards map[string]*programCard
	latest struct {
		homepage string
		logDir  string
	}

	fyneApp fyne.App
	window  fyne.Window
	statusL *widget.Label
	homeBtn *widget.Button
	logBtn  *widget.Button
}

// newGUI creates a GUI from a Config.
func newGUI(cfg Config) *GUI {
	return &GUI{
		cfg:   cfg,
		cards: make(map[string]*programCard),
	}
}

// Run creates and shows the Fyne window, blocking until it is closed.
// It must be called from the main goroutine.
func Run(cfg Config) error {
	g := newGUI(cfg)
	g.fyneApp = app.New()
	g.fyneApp.Settings().SetTheme(newXTheme())

	title := cfg.Title
	if title == "" {
		title = "xlauncher"
	}
	g.window = g.fyneApp.NewWindow(title)
	g.window.Resize(fyne.NewSize(520, 480))

	if cfg.IconPath != "" {
		if res, err := fyne.LoadResourceFromPath(cfg.IconPath); err == nil {
			g.window.SetIcon(res)
		}
	}

	g.statusL = widget.NewLabel("starting...")
	g.statusL.TextStyle = fyne.TextStyle{Italic: true}

	g.homeBtn = widget.NewButtonWithIcon("Home", theme.HomeIcon(), g.onOpenHome)
	if cfg.Homepage == "" {
		g.homeBtn.Disable()
	}
	g.logBtn = widget.NewButtonWithIcon("Logs", theme.FolderOpenIcon(), g.onOpenLogDir)
	if cfg.LogDir == "" {
		g.logBtn.Disable()
	}
	exitBtn := widget.NewButtonWithIcon("Exit", theme.CancelIcon(), func() {
		g.window.Close()
	})
	actionBar := container.NewHBox(g.homeBtn, g.logBtn, layout.NewSpacer(), exitBtn)

	cardList := container.NewVBox()
	bottom := container.NewVBox(g.statusL, actionBar)
	content := container.NewBorder(nil, bottom, nil, nil, container.NewVScroll(cardList))
	g.window.SetContent(content)

	go g.pollLoop(cardList)

	g.window.ShowAndRun()
	return nil
}

// pollLoop periodically refreshes the UI from the status source.
func (g *GUI) pollLoop(cardList *fyne.Container) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	g.refresh(cardList)

	for range ticker.C {
		g.refresh(cardList)
	}
}

// refresh reads the current status snapshot and updates the UI.
// Must be called from the pollLoop goroutine; UI updates are routed to the
// main goroutine via fyne.Do so they are safe on all platforms (especially
// Windows, where GLFW/Win32 is strict about thread affinity).
func (g *GUI) refresh(cardList *fyne.Container) {
	progs := g.cfg.Status()

	g.latest.homepage = g.cfg.Homepage
	g.latest.logDir = g.cfg.LogDir

	homepage := g.cfg.Homepage
	logDir := g.cfg.LogDir

	fyne.Do(func() {
		if homepage != "" {
			g.homeBtn.Enable()
		} else {
			g.homeBtn.Disable()
		}
		if logDir != "" {
			g.logBtn.Enable()
		} else {
			g.logBtn.Disable()
		}

		changed := false
		for _, prog := range progs {
			if _, ok := g.cards[prog.ID]; !ok {
				c := newProgramCard(prog, g.cfg.OnStop, g.cfg.OnRestart, g.onOpenProgram)
				g.cards[prog.ID] = c
				cardList.Add(c.widget)
				changed = true
			}
			c := g.cards[prog.ID]
			c.updateStatus(prog.Status)
		}

		if len(progs) > 0 {
			running := 0
			for _, p := range progs {
				if p.Status == "running" {
					running++
				}
			}
			g.statusL.SetText(fmt.Sprintf("%d / %d programs running", running, len(progs)))
		} else {
			g.statusL.SetText("no programs configured")
		}

		if changed {
			g.window.Content().Refresh()
		}
	})
}

func (g *GUI) onOpenProgram(id string) {
	// 先调用外部回调（如日志记录）
	if g.cfg.OnOpen != nil {
		g.cfg.OnOpen(id)
	}
	// 通过端口打开程序 Web 界面
	for _, c := range g.cards {
		if c.id == id && c.prog.Port > 0 {
			u := fmt.Sprintf("http://localhost:%d", c.prog.Port)
			if parsed, err := url.Parse(u); err == nil {
				g.fyneApp.OpenURL(parsed)
			}
			return
		}
	}
}

func (g *GUI) onOpenHome() {
	if g.cfg.Homepage == "" {
		return
	}
	if parsed, err := url.Parse(g.cfg.Homepage); err == nil {
		g.fyneApp.OpenURL(parsed)
	}
}

func (g *GUI) onOpenLogDir() {
	if g.cfg.LogDir == "" {
		return
	}
	path := filepath.ToSlash(g.cfg.LogDir)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := &url.URL{Scheme: "file", Path: path}
	g.fyneApp.OpenURL(u)
}
