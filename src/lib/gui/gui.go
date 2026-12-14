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

// ProgramStatus 是单个程序的视图快照（契约 2.3）。
// Status 为兼容旧调用方保留；新代码请填写 State/Text/Tone/Detail。
type ProgramStatus struct {
	ID     string
	Cmd    string
	Pid    int
	URL    string
	Status string // Deprecated: 使用 State

	State  string
	Text   string
	Tone   string
	Detail string
}

func (p ProgramStatus) state() string {
	if p.State != "" {
		return ResolveState(p.State)
	}
	return ResolveState(p.Status)
}

func (p ProgramStatus) tone() string {
	if p.Tone != "" {
		return p.Tone
	}
	return StateTone(p.state())
}

func (p ProgramStatus) text() string {
	if p.Text != "" {
		return p.Text
	}
	return StateText(p.state())
}

// Config 是视图层配置（契约第 3 节）。
// OnAction 为统一动作回调；OnStop/OnRestart/OnOpen 为兼容旧接口保留，
// 仅在 OnAction 为空时生效。
type Config struct {
	Title        string
	Homepage     string
	HomepageHint string
	LogDir       string
	IconPath     string
	Status       func() []ProgramStatus
	OnAction     func(Action)
	OnStop       func(id string) // Deprecated: 使用 OnAction
	OnRestart    func(id string) // Deprecated: 使用 OnAction
	OnOpen       func(id string) // Deprecated: 使用 OnAction
}

// GUI 持有 Fyne 窗口状态。
type GUI struct {
	cfg     Config
	cards   map[string]*programCard
	fyneApp fyne.App
	window  fyne.Window
	statusL *widget.Label
	homeBtn *widget.Button
	logBtn  *widget.Button
}

func newGUI(cfg Config) *GUI {
	return &GUI{cfg: cfg, cards: make(map[string]*programCard)}
}

// dispatch 优先走统一 Action 回调，否则回落到旧回调。
func (g *GUI) dispatch(action Action, legacy func()) {
	if g.cfg.OnAction != nil {
		g.cfg.OnAction(action)
		return
	}
	if legacy != nil {
		legacy()
	}
}

// Run 创建并显示 Fyne 窗口，阻塞至窗口关闭。必须在主 goroutine 调用。
func Run(cfg Config) error {
	g := newGUI(cfg)
	g.fyneApp = app.New()
	g.fyneApp.Settings().SetTheme(newXTheme())

	title := cfg.Title
	if title == "" {
		title = "xlauncher"
	}
	g.window = g.fyneApp.NewWindow(title)
	g.window.Resize(fyne.NewSize(640, 400))

	if cfg.IconPath != "" {
		if res, err := fyne.LoadResourceFromPath(cfg.IconPath); err == nil {
			g.window.SetIcon(res)
		}
	}

	g.statusL = widget.NewLabel("")
	g.statusL.TextStyle = fyne.TextStyle{Italic: true}
	hint := widget.NewLabel(CopyHint)
	hint.TextStyle = fyne.TextStyle{Italic: true}

	g.homeBtn = widget.NewButtonWithIcon(LabelHome, theme.HomeIcon(), func() {
		g.dispatch(Action{Kind: ActionOpenHome}, g.onOpenHome)
	})
	g.logBtn = widget.NewButtonWithIcon(LabelLogs, theme.FolderOpenIcon(), func() {
		g.dispatch(Action{Kind: ActionOpenLogs}, g.onOpenLogDir)
	})
	exitBtn := widget.NewButtonWithIcon(LabelQuit, theme.CancelIcon(), g.onQuit)
	actionBar := container.NewHBox(g.homeBtn, g.logBtn, layout.NewSpacer(), exitBtn)

	cardList := container.NewVBox()
	bottom := container.NewVBox(g.statusL, actionBar, hint)
	content := container.NewBorder(nil, bottom, nil, nil, container.NewVScroll(cardList))
	g.window.SetContent(content)
	g.window.SetCloseIntercept(g.onQuit)

	go g.pollLoop(cardList)
	g.window.ShowAndRun()
	return nil
}

func (g *GUI) onQuit() {
	g.dispatch(Action{Kind: ActionQuit}, nil)
	fyne.Do(g.window.Close)
}

// pollLoop 周期刷新 UI；刷新操作由 refresh 路由到主 goroutine。
func (g *GUI) pollLoop(cardList *fyne.Container) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	g.refresh(cardList)
	for range ticker.C {
		g.refresh(cardList)
	}
}

// refresh 读取状态快照并更新 UI。UI 操作通过 fyne.Do 路由到主 goroutine，
// 满足 Windows 上 GLFW/Win32 的线程亲和性要求。
func (g *GUI) refresh(cardList *fyne.Container) {
	progs := g.cfg.Status()
	homepage := g.cfg.Homepage
	logDir := g.cfg.LogDir

	fyne.Do(func() {
		setEnabled(g.homeBtn, homepage != "")
		setEnabled(g.logBtn, logDir != "")

		changed := false
		for _, prog := range progs {
			c, ok := g.cards[prog.ID]
			if !ok {
				c = newProgramCard(prog, g.cfg)
				g.cards[prog.ID] = c
				cardList.Add(c.widget)
				changed = true
			}
			c.update(prog)
		}

		if len(progs) == 0 {
			g.statusL.SetText("未配置程序")
		} else {
			running := 0
			for _, p := range progs {
				if p.state() == StateRunning {
					running++
				}
			}
			g.statusL.SetText(fmt.Sprintf("%d / %d 运行中", running, len(progs)))
		}
		if changed {
			g.window.Content().Refresh()
		}
	})
}

// onOpenProgram 是旧 OnOpen 回调路径下的默认实现：打开程序 URL。
func (g *GUI) onOpenProgram(id string) {
	if g.cfg.OnOpen != nil {
		g.cfg.OnOpen(id)
	}
	for _, c := range g.cards {
		if c.prog.ID == id && c.prog.URL != "" {
			if parsed, err := url.Parse(c.prog.URL); err == nil {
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
	g.fyneApp.OpenURL(&url.URL{Scheme: "file", Path: path})
}
