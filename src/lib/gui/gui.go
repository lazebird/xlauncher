package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// GuiProgram mirrors the status file entries.
type GuiProgram struct {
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

type statusFile struct {
	WindowTitle string       `json:"window_title"`
	HomePageURL string       `json:"homepage_url"`
	LogDir      string       `json:"log_dir"`
	Programs    []GuiProgram `json:"programs"`
}

type GUI struct {
	statusFile string
	cmdDir     string

	cards  map[string]*programCard
	latest struct {
		homepageURL string
		logDir      string
	}

	fyneApp fyne.App
	window  fyne.Window
	statusL *widget.Label
	homeBtn *widget.Button
	logBtn  *widget.Button
}

func newGUI(statusFile, cmdDir string) *GUI {
	return &GUI{
		statusFile: statusFile,
		cmdDir:     cmdDir,
		cards:      make(map[string]*programCard),
	}
}

func (g *GUI) Run() {
	g.fyneApp = app.New()
	g.fyneApp.Settings().SetTheme(newXTheme())

	title := "xlauncher"
	g.window = g.fyneApp.NewWindow(title)
	g.window.Resize(fyne.NewSize(520, 480))

	g.statusL = widget.NewLabel("starting...")
	g.statusL.TextStyle = fyne.TextStyle{Italic: true}

	g.homeBtn = widget.NewButtonWithIcon("Home", theme.HomeIcon(), g.onOpenHome)
	g.homeBtn.Disable()
	g.logBtn = widget.NewButtonWithIcon("Logs", theme.FolderOpenIcon(), g.onOpenLogDir)
	g.logBtn.Disable()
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
}

func (g *GUI) pollLoop(cardList *fyne.Container) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	g.refresh(cardList)

	for range ticker.C {
		g.refresh(cardList)
	}
}

func (g *GUI) refresh(cardList *fyne.Container) {
	data, err := os.ReadFile(g.statusFile)
	if err != nil {
		return
	}

	var sf statusFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return
	}

	if sf.WindowTitle != "" {
		g.window.SetTitle(sf.WindowTitle)
	}

	g.latest.homepageURL = sf.HomePageURL
	g.latest.logDir = sf.LogDir
	if sf.HomePageURL != "" {
		g.homeBtn.Enable()
	} else {
		g.homeBtn.Disable()
	}
	if sf.LogDir != "" {
		g.logBtn.Enable()
	} else {
		g.logBtn.Disable()
	}

	// Build cards for new programs, update existing.
	changed := false
	for _, prog := range sf.Programs {
		if _, ok := g.cards[prog.ID]; !ok {
			c := newProgramCard(prog, g.onStopProgram, g.onRestartProgram, g.onOpenProgram)
			g.cards[prog.ID] = c
			cardList.Add(c.widget)
			changed = true
		}
		c := g.cards[prog.ID]
		c.updateStatus(prog.Status)
	}

	if len(sf.Programs) > 0 {
		running := 0
		for _, p := range sf.Programs {
			if p.Status == "running" {
				running++
			}
		}
		g.statusL.SetText(fmt.Sprintf("%d / %d programs running", running, len(sf.Programs)))
	} else {
		g.statusL.SetText("no programs configured")
	}

	if changed {
		g.window.Content().Refresh()
	}
}

func (g *GUI) onStopProgram(id string) {
	cmd := map[string]string{"action": "stop", "program_id": id}
	data, _ := json.Marshal(cmd)
	path := filepath.Join(g.cmdDir, "cmd.json")
	os.WriteFile(path, data, 0644)
}

func (g *GUI) onRestartProgram(id string) {
	cmd := map[string]string{"action": "restart", "program_id": id}
	data, _ := json.Marshal(cmd)
	path := filepath.Join(g.cmdDir, "cmd.json")
	os.WriteFile(path, data, 0644)
}

func (g *GUI) onOpenProgram(id string) {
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
	if g.latest.homepageURL == "" {
		return
	}
	if parsed, err := url.Parse(g.latest.homepageURL); err == nil {
		g.fyneApp.OpenURL(parsed)
	}
}

func (g *GUI) onOpenLogDir() {
	if g.latest.logDir == "" {
		return
	}
	u := &url.URL{Scheme: "file", Path: g.latest.logDir}
	g.fyneApp.OpenURL(u)
}



