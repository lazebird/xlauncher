//! FLTK 启动器窗口：渲染程序状态快照并转发按钮意图，不执行业务。
//!
//! UI 文案、状态语义、配色与按钮规则遵循 main 分支 `doc/UI_SPEC.md` v1；
//! 数据契约见 `doc/CONTRACT.md` v1。`programs` 为空时回退到旧 backend/frontend 字段。

use std::sync::{Arc, Mutex};

use fltk::{
    app,
    button::Button,
    enums::{Align, Color, Event, FrameType},
    frame::Frame,
    group::{Group, Pack, PackType},
    image::PngImage,
    output::Output,
    prelude::*,
    window::Window,
};

use crate::model::{
    controls_for, label, resolve_state, run_state, tone, Action, LauncherConfig, StatusView,
};

const POLL_SECS: f64 = 0.4;
const ROW_BG: Color = Color::from_rgb(248, 248, 248);
const ROW_W: i32 = 600;
const LABEL_W: i32 = 92;
const CMD_W: i32 = 110;
const BUTTON_W: i32 = 62;
const BUTTON_H: i32 = 26;
const BUTTON_GROUP_W: i32 = BUTTON_W * 4 + 18;

/// 统一调色板（UI 规范 3）。
fn tone_color(tone: &str) -> Color {
    match tone {
        tone::OK => Color::from_rgb(76, 175, 80),
        tone::WARN => Color::from_rgb(255, 152, 0),
        tone::FAIL => Color::from_rgb(176, 0, 32),
        _ => Color::from_rgb(158, 158, 158),
    }
}

/// 地址为空时显示提示语，避免展示失效地址。
fn display_or<'a>(value: &'a str, fallback: &'a str) -> &'a str {
    if value.is_empty() {
        fallback
    } else {
        value
    }
}

/// 只在文本变化时写回，避免清除用户正在进行的选中。
fn text_changed(previous: &str, next: &str) -> bool {
    previous != next
}

fn update_output(widget: &mut Output, previous: &mut String, next: &str) {
    if text_changed(previous.as_str(), next) {
        widget.set_value(next);
        previous.clear();
        previous.push_str(next);
    }
}

/// 渲染一行"标签 + 可选中复制的值"。
fn status_row(label_text: &str, initial: &str) -> Output {
    let mut row = Pack::default().with_size(ROW_W, 26);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);
    let _key = Frame::default()
        .with_size(LABEL_W, 26)
        .with_label(label_text)
        .with_align(Align::Inside | Align::Left);
    let mut value = Output::default()
        .with_size(ROW_W - LABEL_W - 6, 26)
        .with_align(Align::Inside | Align::Left);
    value.set_value(initial);
    value.set_readonly(true);
    value.set_frame(FrameType::FlatBox);
    value.set_color(ROW_BG);
    value.set_text_size(13);
    row.end();
    value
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
    cmd: Frame,
    status: Output,
    group: Pack,
    buttons: ProgramButtons,
    current_id: Arc<Mutex<String>>,
    last_text: String,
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
        let value = id.lock().map(|v| v.clone()).unwrap_or_default();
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

/// 构造一行程序。按钮在按钮组打开后创建，确保挂载到组而非外层行容器。
fn program_row(on_action: &ActionCallback) -> ProgramRow {
    let mut row = Pack::default().with_size(ROW_W, 30);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);

    // 圆点放在固定宽度的 Group 内，避免被横向 Pack 拉伸成竖条。
    let mut dot_holder = Group::default().with_size(20, 30);
    let mut dot = Frame::default().with_pos(4, 9).with_size(12, 12);
    dot.set_color(Color::from_rgb(158, 158, 158));
    dot.set_box(FrameType::FlatBox);
    dot_holder.end();

    let id_label = Frame::default()
        .with_size(LABEL_W, 30)
        .with_align(Align::Inside | Align::Left);
    let cmd = Frame::default()
        .with_size(CMD_W, 30)
        .with_align(Align::Inside | Align::Left);
    let status_w = ROW_W - 20 - LABEL_W - CMD_W - BUTTON_GROUP_W - 18;
    let mut status = Output::default()
        .with_size(status_w, 30)
        .with_align(Align::Inside | Align::Left);
    status.set_value("");
    status.set_readonly(true);
    status.set_frame(FrameType::FlatBox);
    status.set_color(ROW_BG);
    status.set_text_size(13);

    let mut group = Pack::default().with_size(BUTTON_GROUP_W, BUTTON_H);
    group.set_type(PackType::Horizontal);
    group.set_spacing(6);
    let start = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label(label::START);
    let stop = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label(label::STOP);
    let restart = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label(label::RESTART);
    let open = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label(label::OPEN);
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
        buttons: ProgramButtons {
            start,
            stop,
            restart,
            open,
        },
        current_id,
        last_text: String::new(),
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
        self.cmd.set_label(entry.cmd);
        if text_changed(&self.last_text, entry.text) {
            self.status.set_value(entry.text);
            self.last_text.clear();
            self.last_text.push_str(entry.text);
        }
        let color = tone_color(entry.tone_key);
        self.status.set_text_color(color);
        self.dot.set_color(color);
        self.dot.redraw();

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

/// 构造定时刷新回调：只更新展示与按钮可见性，不触碰业务状态。
fn status_ticker(
    config: &LauncherConfig,
    rows: Vec<ProgramRow>,
    url: Output,
    detail: Output,
    mut summary: Frame,
) -> Arc<Mutex<dyn FnMut() + Send>> {
    let status = Arc::clone(&config.status);
    let home_hint = config.home_hint.clone();
    let mut rows = rows;
    let mut url = url;
    let mut detail = detail;
    let mut last_url = String::new();
    let mut last_detail = String::new();
    let mut last_summary = String::new();

    let tick = move || {
        let view = status
            .lock()
            .map(|v| v.clone())
            .unwrap_or_else(|_| StatusView::new());
        let entries = current_entries(&view);
        for (row, entry) in rows.iter_mut().zip(entries.iter()) {
            row.apply(entry);
        }
        for row in rows.iter_mut().skip(entries.len()) {
            row.hide_row();
        }

        update_output(
            &mut url,
            &mut last_url,
            display_or(&view.home_url, &home_hint),
        );
        update_output(&mut detail, &mut last_detail, &view.detail);

        let running = entries
            .iter()
            .filter(|e| e.state == run_state::RUNNING)
            .count();
        let next_summary = if entries.is_empty() {
            "未配置程序".to_string()
        } else {
            format!("{running} / {} 运行中", entries.len())
        };
        if text_changed(&last_summary, &next_summary) {
            summary.set_label(&next_summary);
            last_summary = next_summary;
        }
    };
    Arc::new(Mutex::new(tick))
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
        .map(|v| v.clone())
        .unwrap_or_else(|_| StatusView::new());
    let row_count = if initial.programs.is_empty() {
        2
    } else {
        initial.programs.len().max(2)
    };

    let mut body = Pack::default().with_size(ROW_W, 300).with_pos(20, 20);
    body.set_spacing(8);
    let mut rows = Vec::with_capacity(row_count);
    for _ in 0..row_count {
        rows.push(program_row(&config.on_action));
    }
    let url = status_row("主页地址", &config.home_hint);
    let detail = status_row("补充信息", "");
    let summary = Frame::default()
        .with_size(ROW_W, 24)
        .with_align(Align::Inside | Align::Left);

    let mut quick = Pack::default().with_size(ROW_W, 32);
    quick.set_type(PackType::Horizontal);
    quick.set_spacing(6);
    let but_home = Button::default()
        .with_size(BUTTON_W, 32)
        .with_label(label::HOME);
    let but_logs = Button::default()
        .with_size(BUTTON_W, 32)
        .with_label(label::LOGS);
    let but_quit = Button::default()
        .with_size(BUTTON_W, 32)
        .with_label(label::QUIT);
    quick.end();

    let mut note = Frame::default()
        .with_size(ROW_W, 26)
        .with_label(label::COPY_HINT);
    note.set_label_color(Color::from_rgb(110, 110, 110));
    note.set_label_size(11);

    body.end();
    wind.end();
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

    let ticker = status_ticker(config, rows, url, detail, summary);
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
mod tests {
    use super::*;

    #[test]
    fn tone_colors_are_distinct_for_states() {
        assert_ne!(tone_color(tone::OK), tone_color(tone::FAIL));
        assert_ne!(tone_color(tone::WARN), tone_color(tone::IDLE));
    }

    #[test]
    fn unchanged_text_is_not_rewritten() {
        assert!(!text_changed("运行中", "运行中"));
        assert!(text_changed("运行中", "失败"));
        assert!(!text_changed("", ""));
    }

    #[test]
    fn empty_home_url_falls_back_to_hint() {
        let hint = label::HOME_HINT;
        assert_eq!(display_or("", hint), hint);
        assert_eq!(
            display_or("http://127.0.0.1:4040", hint),
            "http://127.0.0.1:4040"
        );
    }
}
