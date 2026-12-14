//! FLTK 启动器窗口：渲染程序状态快照并转发按钮意图，不执行业务。
//!
//! UI 文案、状态语义、配色与按钮规则遵循 main 分支 `doc/UI_SPEC.md` v1.5；
//! 数据契约见 `doc/CONTRACT.md` v1.5。`programs` 为空时回退到旧 backend/frontend 字段。

use std::sync::{Arc, Mutex};

use fltk::{
    app,
    button::Button,
    enums::{Align, Color, Event, Font, FrameType},
    frame::Frame,
    group::{Group, Pack, PackType},
    image::{PngImage, SvgImage},
    input::Input,
    prelude::*,
    window::Window,
};

use crate::icons;
use crate::model::{controls_for, label, resolve_state, tone, Action, LauncherConfig, StatusView};
use crate::note::bind_note_copy;

const POLL_SECS: f64 = 0.4;
const ROW_BG: Color = Color::from_rgb(248, 248, 248);
const ROW_W: i32 = 600;
const LABEL_W: i32 = 92;
const CMD_W: i32 = 110;
const BUTTON_W: i32 = 62;
const BUTTON_H: i32 = 26;
const BUTTON_GAP: i32 = 6;
const BUTTON_GROUP_W: i32 = BUTTON_W * 4 + BUTTON_GAP * 3;

// 底部固定分区（UI 规范 v1.5）：窗口 640×400，左右边距 20。
const CONTENT_X: i32 = 20;
const CONTENT_TOP: i32 = 20;
const CONTENT_BOTTOM: i32 = 380;
const INFO_H: i32 = 26;
const BAR_H: i32 = 32;
const NOTE_H: i32 = 26;
const SECTION_GAP: i32 = 8;

/// 圆点色（UI 规范 v1.5 第 3 节）：标准色调色，仅用于状态圆点。
#[must_use]
fn tone_color(tone: &str) -> Color {
    match tone {
        tone::OK => Color::from_rgb(76, 175, 80),   // #4CAF50
        tone::WARN => Color::from_rgb(255, 152, 0), // #FF9800
        tone::FAIL => Color::from_rgb(176, 0, 32),  // #B00020
        _ => Color::from_rgb(158, 158, 158),        // #9E9E9E
    }
}

/// 状态文字色（UI 规范 v1.5 第 3 节）：高对比深色，确保浅色行背景上可读。
/// 与圆点色是两套独立映射，均由测试断言；只作用于状态文本，不影响命令行/补充信息。
#[must_use]
fn tone_text_color(tone: &str) -> Color {
    match tone {
        tone::OK => Color::from_rgb(27, 94, 32),   // #1B5E20
        tone::WARN => Color::from_rgb(230, 81, 0), // #E65100
        tone::FAIL => Color::from_rgb(176, 0, 32), // #B00020
        _ => Color::from_rgb(97, 97, 97),          // #616161
    }
}

/// 只在文本变化时写回，避免清除用户正在进行的选中。
fn text_changed(previous: &str, next: &str) -> bool {
    previous != next
}

/// 普通文本框（UI 规范 v1.5）：可编辑、可选中、Ctrl+C 复制、单行内建水平滚动，
/// 但去掉输入框边框/底色（FlatBox + 行背景色），呈现融入行背景的纯文本观感。
fn plain_input(w: i32, h: i32) -> Input {
    let mut input = Input::default().with_size(w, h);
    input.set_frame(FrameType::FlatBox);
    input.set_color(ROW_BG);
    input.set_text_size(13);
    input
}

/// 渲染一行"标签 + 普通文本框"，返回（行容器，值控件）以支持按需显示。
/// v1.5：值控件为普通 Input（可编辑、可选中、Ctrl+C 复制、内建横向滚动）+ 去输入框框感。
fn info_row(label_text: &str, initial: &str) -> (Pack, Input) {
    let mut row = Pack::default().with_size(ROW_W, 26);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);
    let _key = Frame::default()
        .with_size(LABEL_W, 26)
        .with_label(label_text)
        .with_align(Align::Inside | Align::Left);
    let mut value = plain_input(ROW_W - LABEL_W - 6, 26);
    value.set_value(initial);
    row.end();
    (row, value)
}

type ActionCallback = Arc<dyn Fn(Action) + Send + Sync>;

#[derive(Clone, Copy)]
struct ProgramEntry<'a> {
    id: &'a str,
    cmd: &'a str,
    state: &'a str,
    text: &'a str,
    tone_key: &'a str,
    url: &'a str,
}

/// 把旧 backend/frontend 字段转换为统一的程序条目，保持旧宿主可用。
fn legacy_entries(view: &StatusView) -> Vec<ProgramEntry<'_>> {
    let has_url = !view.home_url.is_empty();
    let mut entries = vec![ProgramEntry {
        id: "backend",
        cmd: "",
        state: resolve_state(&view.backend_key),
        text: if view.backend.is_empty() {
            crate::model::text_for(resolve_state(&view.backend_key))
        } else {
            view.backend.as_str()
        },
        tone_key: if view.tone.is_empty() {
            crate::model::tone_for(resolve_state(&view.backend_key))
        } else {
            view.tone.as_str()
        },
        url: if has_url { view.home_url.as_str() } else { "" },
    }];
    if let Some(frontend_key) = &view.frontend_key {
        entries.push(ProgramEntry {
            id: "frontend",
            cmd: "",
            state: resolve_state(frontend_key),
            text: if view.frontend.is_empty() {
                crate::model::text_for(resolve_state(frontend_key))
            } else {
                view.frontend.as_str()
            },
            tone_key: if view.tone.is_empty() {
                crate::model::tone_for(resolve_state(frontend_key))
            } else {
                view.tone.as_str()
            },
            url: if has_url { view.home_url.as_str() } else { "" },
        });
    }
    entries
}

fn current_entries(view: &StatusView) -> Vec<ProgramEntry<'_>> {
    if view.programs.is_empty() {
        return legacy_entries(view);
    }
    view.programs
        .iter()
        .map(|p| ProgramEntry {
            id: p.id.as_str(),
            cmd: p.cmd.as_str(),
            state: p.state_key(),
            text: p.text_value(),
            tone_key: p.tone_key(),
            url: p.url.as_str(),
        })
        .collect()
}

struct ProgramButtons {
    start: Button,
    stop: Button,
    restart: Button,
    open: Button,
}

/// 一行程序：状态指示 + ID + 命令行 + 状态文本 + 本行按钮组。
struct ProgramRow {
    outer: Pack,
    dot: Frame,
    id_label: Frame,
    cmd: Input,
    status: Input,
    group: Pack,
    spacer: Frame,
    buttons: ProgramButtons,
    current_id: Arc<Mutex<String>>,
    last_cmd: String,
    last_text: String,
    shown_tone: Option<String>,
    shown: Option<(bool, bool, bool, bool)>,
    group_shown: Option<bool>,
    row_shown: Option<bool>,
}

fn bind_button(
    mut button: Button,
    make_action: fn(String) -> Action,
    id: Arc<Mutex<String>>,
    on_action: &ActionCallback,
) {
    let cb = Arc::clone(on_action);
    button.set_callback(move |_| {
        let value = id.lock().map_or_else(|_| String::new(), |v| v.clone());
        cb(make_action(value));
    });
}

fn bind_quit_button(mut button: Button, on_action: &ActionCallback) {
    let cb = Arc::clone(on_action);
    button.set_callback(move |_| {
        cb(Action::Quit);
        app::quit();
    });
}

/// 给按钮附加与 Go/Fyne 同款 SVG 图标（UI 规范 v1.5：两端按钮均带图标）。
/// `ImageNextToText` 让图标与文案水平并排，避免 FLTK 默认的「图标在上、文案在下」
/// 把 26px 高的按钮撑成两行。
fn with_icon(mut button: Button, image: Option<SvgImage>) -> Button {
    if let Some(image) = image {
        button.set_image(Some(image));
        button.set_align(Align::Inside | Align::Center | Align::ImageNextToText);
    }
    button
}

/// 按钮组左填充宽度：隐藏的按钮不占位，用前置 spacer 吸收剩余宽度，
/// 让可见按钮始终靠右（与 Go 侧 spacer + 右对齐按钮组语义一致）。
/// 返回 (是否显示 spacer, spacer 宽度)；四个按钮全可见时无需 spacer。
#[must_use]
fn button_group_spacer(visible: usize) -> (bool, i32) {
    // 先夹紧到 0..=4，再用 try_from 转换，避免 clippy 的窄化告警。
    let visible = i32::try_from(visible.min(4)).unwrap_or(4);
    if visible == 4 {
        return (false, 0);
    }
    let width = BUTTON_GROUP_W - visible * (BUTTON_W + BUTTON_GAP);
    (true, width.max(0))
}

/// 构造一行程序。按钮在按钮组打开后创建，确保挂载到组而非外层行容器。
fn program_row(on_action: &ActionCallback) -> ProgramRow {
    let mut row = Pack::default().with_size(ROW_W, 30);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);

    // 圆点放在固定宽度的 Group 内，避免被横向 Pack 拉伸成竖条。
    let dot_holder = Group::default().with_size(20, 30);
    let mut dot = Frame::default().with_pos(4, 9).with_size(12, 12);
    dot.set_color(Color::from_rgb(158, 158, 158));
    dot.set_frame(FrameType::FlatBox);
    dot_holder.end();

    let id_label = Frame::default()
        .with_size(LABEL_W, 30)
        .with_align(Align::Inside | Align::Left);
    // v1.5：命令行与状态文本均为普通 Input 文本框：可选中、Ctrl+C 复制，
    // 单行超长时内建水平滚动/拖动可查看并选中完整内容，不实现 hover；
    // 去输入框边框/底色，状态文本按 tone 文字色着色（命令行保持正常前景色）。
    let mut cmd = plain_input(CMD_W, 30);
    cmd.set_text_font(Font::Courier); // 等宽字体（UI 规范 4.2）
    let status_w = ROW_W - 20 - LABEL_W - CMD_W - BUTTON_GROUP_W - 18;
    let mut status = plain_input(status_w, 30);
    status.set_value("");

    let mut group = Pack::default().with_size(BUTTON_GROUP_W, BUTTON_H);
    group.set_type(PackType::Horizontal);
    group.set_spacing(BUTTON_GAP);
    // 前置弹性占位：apply() 按可见按钮数调整宽度，按钮组整体右对齐。
    let spacer = Frame::default().with_size(BUTTON_GROUP_W, BUTTON_H);
    let start = with_icon(
        Button::default()
            .with_size(BUTTON_W, BUTTON_H)
            .with_label(label::START),
        icons::start(),
    );
    let stop = with_icon(
        Button::default()
            .with_size(BUTTON_W, BUTTON_H)
            .with_label(label::STOP),
        icons::stop(),
    );
    let restart = with_icon(
        Button::default()
            .with_size(BUTTON_W, BUTTON_H)
            .with_label(label::RESTART),
        icons::restart(),
    );
    let open = with_icon(
        Button::default()
            .with_size(BUTTON_W, BUTTON_H)
            .with_label(label::OPEN),
        icons::open(),
    );
    group.end();
    row.end();

    let current_id = Arc::new(Mutex::new(String::new()));
    bind_button(
        start.clone(),
        Action::Start,
        Arc::clone(&current_id),
        on_action,
    );
    bind_button(
        stop.clone(),
        Action::Stop,
        Arc::clone(&current_id),
        on_action,
    );
    bind_button(
        restart.clone(),
        Action::Restart,
        Arc::clone(&current_id),
        on_action,
    );
    bind_button(open.clone(), Action::Open, current_id.clone(), on_action);

    ProgramRow {
        outer: row,
        dot,
        id_label,
        cmd,
        status,
        group,
        spacer,
        buttons: ProgramButtons {
            start,
            stop,
            restart,
            open,
        },
        current_id,
        last_cmd: String::new(),
        last_text: String::new(),
        shown_tone: None,
        shown: None,
        group_shown: None,
        row_shown: None,
    }
}

impl ProgramRow {
    fn apply(&mut self, entry: &ProgramEntry<'_>) {
        self.show_row();
        if let Ok(mut id) = self.current_id.lock() {
            *id = entry.id.to_string();
        }
        self.id_label.set_label(entry.id);
        // 只在文本变化时写回，避免清除用户正在进行的选中/复制。
        update_input_tracked(&mut self.cmd, &mut self.last_cmd, entry.cmd);
        update_input_tracked(&mut self.status, &mut self.last_text, entry.text);
        // v1.5：圆点用标准色调色，状态文本用同色调的高对比文字色，二者同步更新。
        self.dot.set_color(tone_color(entry.tone_key));
        self.dot.redraw();
        // 只在色调变化时写回，避免每轮刷新重绘打断用户选中/复制。
        if self.shown_tone.as_deref() != Some(entry.tone_key) {
            self.status.set_text_color(tone_text_color(entry.tone_key));
            self.status.redraw();
            self.shown_tone = Some(entry.tone_key.to_string());
        }

        let controls = controls_for(entry.state, !entry.url.is_empty());
        let next = (
            controls.start,
            controls.stop,
            controls.restart,
            controls.open,
        );
        if self.shown != Some(next) {
            set_visible(&mut self.buttons.start, next.0);
            set_visible(&mut self.buttons.stop, next.1);
            set_visible(&mut self.buttons.restart, next.2);
            set_visible(&mut self.buttons.open, next.3);
            // 可见按钮数量决定左填充：按钮组靠右，不随状态左右跳动。
            let visible = usize::from(next.0)
                + usize::from(next.1)
                + usize::from(next.2)
                + usize::from(next.3);
            let (show_spacer, spacer_w) = button_group_spacer(visible);
            if show_spacer {
                self.spacer.show();
            } else {
                self.spacer.hide();
            }
            self.spacer.set_size(spacer_w, BUTTON_H);
            // 重新 resize 触发 Pack 按当前可见子控件重排（FLTK 无公开 relayout）。
            let (x, y, w, h) = (
                self.group.x(),
                self.group.y(),
                self.group.w(),
                self.group.h(),
            );
            self.group.resize(x, y, w, h);
            self.group.redraw();
            self.shown = Some(next);
        }
    }

    fn show_row(&mut self) {
        if self.row_shown != Some(true) {
            self.outer.show();
            self.row_shown = Some(true);
        }
        if self.group_shown != Some(true) {
            self.group.show();
            self.group_shown = Some(true);
        }
    }

    fn hide_row(&mut self) {
        if self.row_shown != Some(false) {
            self.outer.hide();
            self.row_shown = Some(false);
        }
    }
}

fn set_visible(button: &mut Button, visible: bool) {
    if visible {
        button.show();
    } else {
        button.hide();
    }
}

/// 信息区控件：v1.4 只有补充信息一行（普通 Input 文本框），非空才显示。
struct InfoArea {
    detail_row: Pack,
    detail: Input,
    last_visible: Option<bool>,
}

fn set_row_visible(row: &mut Pack, visible: bool) {
    if visible {
        row.show();
    } else {
        row.hide();
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
struct BottomLayout {
    program_h: i32,
    info_y: i32,
    bar_y: i32,
    note_y: i32,
}

/// 纯坐标计算：从窗口底部向上依次排提示行、全局栏、补充信息，剩余高度给程序区。
/// 与 Go 侧 `container.NewBorder(nil, bottom, ...)` 语义一致（UI 规范 v1.5），
/// 空内容不占位，便于不依赖 GUI 单测断言贴底约束。
fn bottom_layout(info_visible: bool, note_visible: bool) -> BottomLayout {
    let mut y = CONTENT_BOTTOM;
    let note_y = if note_visible {
        y -= NOTE_H;
        let pos = y;
        y -= SECTION_GAP;
        pos
    } else {
        0
    };
    y -= BAR_H;
    let bar_y = y;
    y -= SECTION_GAP;
    let info_y = if info_visible {
        y -= INFO_H;
        let pos = y;
        y -= SECTION_GAP;
        pos
    } else {
        0
    };
    BottomLayout {
        program_h: y - CONTENT_TOP,
        info_y,
        bar_y,
        note_y,
    }
}

/// 把补充信息 / 全局栏 / 提示行贴到窗口底部，程序区占据其上的剩余空间。
/// 按需显示时由 ticker 重新调用，避免底部区域被程序区顶到窗口中部。
fn layout_bottom(
    program_area: &mut Pack,
    detail_row: &mut Pack,
    action_bar: &mut Pack,
    note: &mut Frame,
    info_visible: bool,
    note_visible: bool,
) {
    let layout = bottom_layout(info_visible, note_visible);
    if note_visible {
        note.set_pos(CONTENT_X, layout.note_y);
    }
    action_bar.set_pos(CONTENT_X, layout.bar_y);
    if info_visible {
        detail_row.set_pos(CONTENT_X, layout.info_y);
    }
    program_area.set_size(ROW_W, layout.program_h.max(INFO_H));
}

/// 全局按钮的动态启用态控制（UI 规范 v1.2：每次刷新重新判定）。
/// Button 的 clone 共享同一底层控件，故可把副本交给 ticker 控制启用态。
struct ActionBarControls {
    home: Button,
    logs: Button,
    action_bar: Pack,
    log_dir_enabled: bool,
    home_last: Option<bool>,
    logs_last: Option<bool>,
}

/// 全局按钮启用态的纯判定（UI 规范 v1.2）：地址内容非空即启用。
fn home_enabled(home_url: &str) -> bool {
    !home_url.is_empty()
}

fn logs_enabled(log_dir: &std::ffi::OsStr) -> bool {
    !log_dir.is_empty()
}

impl ActionBarControls {
    fn apply(&mut self, home_enabled: bool) {
        set_enabled_tracked(&mut self.home, home_enabled, &mut self.home_last);
        set_enabled_tracked(&mut self.logs, self.log_dir_enabled, &mut self.logs_last);
    }
}

/// 只在启用态变化时调用 activate/deactivate，避免无谓重绘。
fn set_enabled_tracked(button: &mut Button, enabled: bool, last: &mut Option<bool>) {
    if *last != Some(enabled) {
        if enabled {
            button.activate();
        } else {
            button.deactivate();
        }
        *last = Some(enabled);
    }
}

/// 构造定时刷新回调：只更新展示、按钮可见性与全局按钮启用态，不触碰业务状态。
fn status_ticker(
    config: &LauncherConfig,
    rows: Vec<ProgramRow>,
    mut program_area: Pack,
    mut info: InfoArea,
    mut note: Frame,
    mut bar: ActionBarControls,
    note_visible: bool,
) -> Arc<Mutex<dyn FnMut() + Send>> {
    let status = Arc::clone(&config.status);
    let note_text = config.note.clone();
    let has_note = !note_text.is_empty();
    if has_note {
        note.set_label(&note_text);
    }
    let mut rows = rows;
    let mut last_detail = String::new();

    let tick = move || {
        let view = status
            .lock()
            .map_or_else(|_| StatusView::new(), |v| v.clone());
        let entries = current_entries(&view);
        for (row, entry) in rows.iter_mut().zip(entries.iter()) {
            row.apply(entry);
        }
        for row in rows.iter_mut().skip(entries.len()) {
            row.hide_row();
        }

        // 信息区：非空才显示；可见性变化时重新贴底，空内容不占位（UI 规范 v1.5）。
        let info_visible = !view.detail.is_empty();
        if info.last_visible != Some(info_visible) {
            set_row_visible(&mut info.detail_row, info_visible);
            layout_bottom(
                &mut program_area,
                &mut info.detail_row,
                &mut bar.action_bar,
                &mut note,
                info_visible,
                note_visible,
            );
            info.last_visible = Some(info_visible);
        }
        update_input_tracked(&mut info.detail, &mut last_detail, &view.detail);

        // 全局按钮启用态：每次刷新按当前地址内容重新判定（v1.2）。
        // 主页地址由空变非空时自动启用，日志目录同理。
        bar.apply(home_enabled(&view.home_url));
    };
    Arc::new(Mutex::new(tick))
}

/// 只在文本变化时写回 Input，避免清除用户选中与复制内容。
fn update_input_tracked(widget: &mut Input, previous: &mut String, next: &str) {
    if text_changed(previous.as_str(), next) {
        widget.set_value(next);
        previous.clear();
        previous.push_str(next);
    }
}

/// 构造全局操作栏，返回（容器，主页，日志，退出）。
/// 顺序固定为主页 → 日志 → 弹性间隔 → 退出；主页 / 日志地址为空时禁用。
fn build_action_bar(
    initial: &StatusView,
    config: &LauncherConfig,
) -> (Pack, Button, Button, Button) {
    let mut quick = Pack::default().with_size(ROW_W, 32);
    quick.set_type(PackType::Horizontal);
    quick.set_spacing(6);
    let mut but_home = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::HOME),
        icons::home(),
    );
    let mut but_logs = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::LOGS),
        icons::logs(),
    );
    // 弹性间隔：占据主页、日志与退出之间的剩余宽度，使退出靠右。
    let spacer_w = ROW_W - BUTTON_W * 3 - 6 * 3;
    let _spacer = Frame::default().with_size(spacer_w, BAR_H);
    let but_quit = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::QUIT),
        icons::quit(),
    );
    quick.end();
    if initial.home_url.is_empty() {
        but_home.deactivate();
    }
    if config.log_dir.as_os_str().is_empty() {
        but_logs.deactivate();
    }
    (quick, but_home, but_logs, but_quit)
}

/// 构造程序区容器与固定数量的行（不足的程序位由 ticker 隐藏）。
fn build_program_area(config: &LauncherConfig, row_count: usize) -> (Pack, Vec<ProgramRow>) {
    let mut area = Pack::default()
        .with_size(ROW_W, 300)
        .with_pos(CONTENT_X, CONTENT_TOP);
    area.set_type(PackType::Vertical);
    area.set_spacing(SECTION_GAP);
    let mut rows = Vec::with_capacity(row_count);
    for _ in 0..row_count {
        rows.push(program_row(&config.on_action));
    }
    area.end();
    (area, rows)
}

/// 运行启动器窗口，返回退出原因文本。
#[must_use]
pub fn run(config: &LauncherConfig) -> String {
    let _app = app::App::default().with_scheme(app::Scheme::Gtk);

    let title = config.title.as_str();
    let title = if title.is_empty() { "xlauncher" } else { title };
    let mut wind = Window::default()
        .with_size(640, 400)
        .center_screen()
        .with_label(title);
    wind.set_color(ROW_BG);
    if let Some(icon_bytes) = &config.icon {
        if let Ok(icon) = PngImage::from_data(icon_bytes) {
            wind.set_icon(Some(icon));
        }
    }

    let initial = config
        .status
        .lock()
        .map_or_else(|_| StatusView::new(), |v| v.clone());
    let row_count = if initial.programs.is_empty() {
        2
    } else {
        initial.programs.len().max(2)
    };

    // 程序区：占据底部固定分区之上的剩余空间（贴底布局由 layout_bottom 完成）。
    let (mut program_area, mut rows) = build_program_area(config, row_count);

    // 信息区（按需）：v1.4 只有补充信息一行，普通文本框可选中复制；主页地址不再渲染。
    let (mut detail_row, detail_out) = info_row("补充信息", "");
    let info_visible = !initial.detail.is_empty();
    set_row_visible(&mut detail_row, info_visible);
    let mut info = InfoArea {
        detail_row,
        detail: detail_out,
        last_visible: Some(info_visible),
    };

    // 全局操作栏：主页 → 日志 → 弹性间隔 → 退出（退出靠右）。
    let (mut quick, but_home, but_logs, but_quit) = build_action_bar(&initial, config);
    // 保留一份按钮引用交给 ticker，用于按内容变化动态更新启用态（v1.2）。
    let bar = ActionBarControls {
        home: but_home.clone(),
        logs: but_logs.clone(),
        action_bar: quick.clone(),
        log_dir_enabled: logs_enabled(config.log_dir.as_os_str()),
        home_last: None,
        logs_last: None,
    };

    // 提示行（按需）：note 非空才显示，灰色小字。
    let mut note = Frame::default().with_size(ROW_W, NOTE_H);
    note.set_label_color(Color::from_rgb(110, 110, 110));
    note.set_label_size(11);
    // UI 规范 v1.5：提示行与程序行、补充信息统一左对齐（FLTK 默认居中）。
    note.set_align(Align::Inside | Align::Left);
    // v1.7：点击提示行复制完整 note（与 Go 侧交互一致）。
    note = bind_note_copy(note, &config.note);
    let note_visible = !config.note.is_empty();
    if note_visible {
        note.show();
    } else {
        note.hide();
    }

    wind.end();

    // 首帧前先贴底一次，避免全局栏/提示行在第一次 ticker（0.4s 后）前停留在中部。
    layout_bottom(
        &mut program_area,
        &mut info.detail_row,
        &mut quick,
        &mut note,
        info_visible,
        note_visible,
    );
    wind.make_resizable(false);
    wind.set_callback({
        let on_action = Arc::clone(&config.on_action);
        move |w| {
            if app::event() == Event::Close {
                on_action(Action::Quit);
                w.hide();
            }
        }
    });

    bind_button(
        but_home,
        |_| Action::OpenHome,
        Arc::new(Mutex::new(String::new())),
        &config.on_action,
    );
    bind_button(
        but_logs,
        |_| Action::OpenLogs,
        Arc::new(Mutex::new(String::new())),
        &config.on_action,
    );
    bind_quit_button(but_quit, &config.on_action);

    // 首帧前同步一次，避免按钮在首个定时器触发前显示错误状态。
    if let Ok(view) = config.status.lock() {
        let entries = current_entries(&view);
        for (row, entry) in rows.iter_mut().zip(entries.iter()) {
            row.apply(entry);
        }
    }

    let ticker = status_ticker(config, rows, program_area, info, note, bar, note_visible);
    arm_timer(ticker);

    wind.show();
    app::run().ok();

    "用户在启动器窗口退出或关闭窗口".to_string()
}

/// 注册状态刷新定时器，每次触发后重新注册，形成周期轮询。
fn arm_timer(ticker: Arc<Mutex<dyn FnMut() + Send>>) {
    app::add_timeout3(POLL_SECS, move |_| {
        if let Ok(mut t) = ticker.lock() {
            t();
        }
        arm_timer(ticker.clone());
    });
}

#[cfg(test)]
mod tests;
