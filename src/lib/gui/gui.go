package gui

import (
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ProgramStatus 是单个程序的视图快照（契约 2.3）。
// Status 为兼容旧调用方保留；新代码请填写 State/Text/Tone。
type ProgramStatus struct {
	ID     string
	Cmd    string
	Pid    int
	URL    string
	Status string // Deprecated: 使用 State

	State  string
	Text   string
	Tone   string
	Detail string // Deprecated: v1.1 补充信息统一由 Config.Detail 提供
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
	Title    string
	Homepage string
	Detail   string // 补充信息；非空时在信息区显示
	Note     string // 提示行内容；非空时在末行显示
	LogDir   string
	IconPath string
	Status   func() []ProgramStatus
	OnAction func(Action)

	HomepageHint string          // Deprecated: v1.1 删除固定地址行，不再使用
	OnStop       func(id string) // Deprecated: 使用 OnAction
	OnRestart    func(id string) // Deprecated: 使用 OnAction
	OnOpen       func(id string) // Deprecated: 使用 OnAction
}

// GUI 持有 Fyne 窗口状态。
type GUI struct {
	cfg       Config
	cards     map[string]*programCard
	fyneApp   fyne.App
	window    fyne.Window
	homeBtn   *widget.Button
	logBtn    *widget.Button
	actionBar *fyne.Container // 可见性变化后需 Refresh 触发 HBox 重排（Resize 同尺寸不会重排）

	// v1.6：信息区只有补充信息一行（无框纯文本按钮）；主页地址行已删除。
	detailEntry *widget.Button
	detailRow   fyne.CanvasObject
	infoArea    *fyne.Container
	noteLabel   *canvas.Text
	noteContent fyne.CanvasObject // 提示行文本 + 透明点击层（点击复制）
	noteArea    *fyne.Container

	lastDetail string
	lastNote   string
	infoShown  bool // 信息区当前是否可见；仅变化时重建，避免清除用户选中

	// v1.8：全局主页/日志按钮按需显示；记录当前可见态，仅变化时 Show/Hide。
	// 初值与控件默认可见态一致，首帧按配置修正。
	homeShown bool
	logShown  bool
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

// applyGlobalVisibility 按配置值决定主页/日志按钮的可见性（v1.8）。
// 没有对应地址/目录时按钮完全隐藏、不占宽度，而不是置灰占位；每次刷新重新判定。
func (g *GUI) applyGlobalVisibility(homepage, logDir string) {
	homeChanged := setVisibleTracked(g.homeBtn, homepage != "", &g.homeShown)
	logsChanged := setVisibleTracked(g.logBtn, logDir != "", &g.logShown)
	// Fyne 的 Container.Resize 在尺寸不变时不会重排；隐藏控件后必须显式 Refresh。
	if (homeChanged || logsChanged) && g.actionBar != nil {
		g.actionBar.Refresh()
	}
}

// setVisibleTracked 只在可见性变化时 Show/Hide，避免每秒轮询触发无谓重绘；
// 返回值表示本次是否发生变化。
func setVisibleTracked(button *widget.Button, visible bool, last *bool) bool {
	if *last == visible {
		return false
	}
	if visible {
		button.Show()
	} else {
		button.Hide()
	}
	*last = visible
	return true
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

	// 信息区（按需）：v1.6 只有补充信息一行，无框纯文本、点击复制。
	// 初始为空容器；refresh 只在内容非空时加入行，避免空内容时占位。
	detailValue, detailRow := newInfoRow("补充信息", "")
	g.detailEntry = detailValue
	g.detailRow = detailRow
	g.infoArea = container.NewVBox()

	// 全局操作栏：主页 → 日志 → 弹性 → 退出（v1.8：主页/日志按需显示）。
	g.homeBtn = widget.NewButtonWithIcon(LabelHome, theme.HomeIcon(), func() {
		g.dispatch(Action{Kind: ActionOpenHome}, g.onOpenHome)
	})
	g.logBtn = widget.NewButtonWithIcon(LabelLogs, theme.FolderOpenIcon(), func() {
		g.dispatch(Action{Kind: ActionOpenLogs}, g.onOpenLogDir)
	})
	exitBtn := widget.NewButtonWithIcon(LabelQuit, theme.CancelIcon(), g.onQuit)
	// 隐藏的按钮不参与 HBox 布局，弹性间隔仍把退出推到右侧。
	actionBar := container.NewHBox(g.homeBtn, g.logBtn, layout.NewSpacer(), exitBtn)
	g.actionBar = actionBar
	g.homeShown, g.logShown = true, true
	g.applyGlobalVisibility(cfg.Homepage, cfg.LogDir)

	// 提示行（按需）：note 非空才创建。
	g.noteLabel, g.noteContent = newNoteLabel()
	g.noteArea = container.NewVBox()

	// 程序行显式 8px 间距（UI 规范 4.2），不依赖主题默认 padding。
	cardList := container.New(layout.NewCustomPaddedVBoxLayout(RowGap()))
	programs := container.NewVScroll(cardList)
	middle := container.NewBorder(nil, g.infoArea, nil, nil, programs)
	bottom := container.NewVBox(actionBar, g.noteArea)
	// v1.9：两端上下贴边（留白 0），与 Rust CONTENT_TOP=0 / CONTENT_BOTTOM=400 对齐。
	// 程序行栅格自身宽 600，横向左右 20px 由卡片内部布局保证。
	content := container.NewBorder(nil, bottom, nil, nil, middle)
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
	detail := g.cfg.Detail
	note := g.cfg.Note

	fyne.Do(func() {
		// v1.8：主页/日志按需显示，隐藏后不占位；退出仍靠右。
		g.applyGlobalVisibility(homepage, g.cfg.LogDir)

		// 信息区：v1.4 只显示补充信息一行，非空才占位。
		if detail != g.lastDetail {
			g.detailEntry.SetText(detail)
			g.lastDetail = detail
		}
		showInfo := detail != ""
		if showInfo != g.infoShown {
			if showInfo {
				g.infoArea.Objects = []fyne.CanvasObject{g.detailRow}
			} else {
				g.infoArea.Objects = nil
			}
			g.infoArea.Refresh()
			g.infoShown = showInfo
		}

		// 提示行：note 非空才显示。
		if note != "" {
			if note != g.lastNote {
				g.noteLabel.Text = note
				g.noteLabel.Refresh()
				g.lastNote = note
			}
			g.noteArea.Objects = []fyne.CanvasObject{g.noteContent}
			g.noteArea.Refresh()
		} else if len(g.noteArea.Objects) != 0 {
			g.noteArea.Objects = nil
			g.noteArea.Refresh()
		}

		changed := false
		seen := make(map[string]bool, len(progs))
		for _, prog := range progs {
			seen[prog.ID] = true
			c, ok := g.cards[prog.ID]
			if !ok {
				c = newProgramCard(prog, g.cfg)
				g.cards[prog.ID] = c
				cardList.Add(c.widget)
				changed = true
			} else {
				c.update(prog)
			}
		}
		// 状态源移除的程序卡片不再显示。
		for id, c := range g.cards {
			if !seen[id] {
				cardList.Remove(c.widget)
				delete(g.cards, id)
				changed = true
			}
		}
		if changed {
			cardList.Refresh()
		}
	})
}

// onOpenHome 是旧接口路径下打开主页的默认实现。
func (g *GUI) onOpenHome() {
	if g.cfg.Homepage == "" {
		return
	}
	if parsed, err := url.Parse(g.cfg.Homepage); err == nil {
		g.fyneApp.OpenURL(parsed)
	}
}

// onOpenLogDir 是旧接口路径下打开日志目录的默认实现。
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
