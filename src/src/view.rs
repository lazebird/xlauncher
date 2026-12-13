//! FLTK 启动器窗口：只渲染各服务状态与转发按钮意图，不执行业务。
//!
//! 业务页面（影视浏览/搜索/播放）走系统默认浏览器，本窗口不渲染业务（PRD 5.3/7.2）。
//! 状态刷新通过 FLTK 定时器周期读取共享快照，避免阻塞事件循环。
//! 每个服务行的启停按钮只作用于本行服务；生产单文件没有独立前端服务，前端行不挂按钮。

use std::sync::{Arc, Mutex};

use fltk::{
    app,
    button::Button,
    enums::{Align, Color, Event, FrameType},
    frame::Frame,
    group::{Pack, PackType},
    image::PngImage,
    output::Output,
    prelude::*,
    window::Window,
};

use crate::model::{controls_for, tone, Action, LauncherConfig, Service, StatusView};

const POLL_SECS: f64 = 0.4;
const ROW_BG: Color = Color::from_rgb(248, 248, 248);
const ROW_W: i32 = 620;
const LABEL_W: i32 = 88;
/// 所有按钮统一宽度（文案均为两个字），避免参差不齐。
const BUTTON_W: i32 = 76;
const BUTTON_H: i32 = 26;
const BUTTON_GROUP_W: i32 = BUTTON_W * 3 + 12;

/// 状态色调字符串映射到 FLTK 颜色。
fn tone_color(tone: &str) -> Color {
    match tone {
        tone::OK => Color::from_rgb(10, 125, 40),
        tone::WARN => Color::from_rgb(184, 134, 11),
        tone::FAIL => Color::from_rgb(176, 0, 32),
        _ => Color::from_rgb(90, 90, 90),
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

/// 定时刷新只在文本变化时写回，避免清除用户正在进行的选中。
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

/// 渲染一行"标签 + 可选中复制的值"，返回值控件句柄供定时器更新。
///
/// 值使用只读 `Output`（FLTK 原生支持鼠标选中、Ctrl+C 与右键复制），
/// 外观用 `FlatBox` + 窗口底色伪装成标签，不改变原有视觉布局。
fn status_row(label: &str, initial: &str) -> Output {
    let mut row = Pack::default().with_size(ROW_W, 26);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);
    let _key = Frame::default()
        .with_size(LABEL_W, 26)
        .with_label(label)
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

struct ServiceButtons {
    start: Button,
    stop: Button,
    restart: Button,
}

/// 一行服务：状态文本 + 本服务专属的启停按钮组。
struct ServiceRow {
    status: Output,
    group: Pack,
    buttons: ServiceButtons,
    shown: Option<(bool, bool, bool)>,
    group_shown: Option<bool>,
}

fn bind_button(mut button: Button, action: Action, on_action: &ActionCallback) {
    let cb = Arc::clone(on_action);
    button.set_callback(move |_| cb(action));
}

fn bind_quit_button(mut button: Button, on_action: &ActionCallback) {
    let cb = Arc::clone(on_action);
    button.set_callback(move |_| {
        cb(Action::Quit);
        app::quit();
    });
}

/// 构造服务行；按钮在 group 打开之后创建，确保挂载到按钮组而非外层行容器。
fn service_row(
    label: &str,
    initial: &str,
    service: Service,
    on_action: &ActionCallback,
) -> ServiceRow {
    let mut row = Pack::default().with_size(ROW_W, 30);
    row.set_type(PackType::Horizontal);
    row.set_spacing(6);
    let _key = Frame::default()
        .with_size(LABEL_W, 30)
        .with_label(label)
        .with_align(Align::Inside | Align::Left);
    let mut status = Output::default()
        .with_size(ROW_W - LABEL_W - BUTTON_GROUP_W - 12, 30)
        .with_align(Align::Inside | Align::Left);
    status.set_value(initial);
    status.set_readonly(true);
    status.set_frame(FrameType::FlatBox);
    status.set_color(ROW_BG);
    status.set_text_size(13);

    let mut group = Pack::default().with_size(BUTTON_GROUP_W, BUTTON_H);
    group.set_type(PackType::Horizontal);
    group.set_spacing(6);
    let start = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label("启动");
    let stop = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label("停止");
    let restart = Button::default()
        .with_size(BUTTON_W, BUTTON_H)
        .with_label("重启");
    group.end();
    row.end();

    bind_button(start.clone(), Action::Start(service), on_action);
    bind_button(stop.clone(), Action::Stop(service), on_action);
    bind_button(restart.clone(), Action::Restart(service), on_action);

    ServiceRow {
        status,
        group,
        buttons: ServiceButtons {
            start,
            stop,
            restart,
        },
        shown: None,
        group_shown: None,
    }
}

fn set_visible(button: &mut Button, visible: bool) {
    if visible {
        button.show();
    } else {
        button.hide();
    }
}

/// 按本服务的状态键同步按钮组；`None` 表示无独立服务，整组隐藏。
fn sync_row(key: Option<&str>, row: &mut ServiceRow) {
    let Some(key) = key else {
        if row.group_shown != Some(false) {
            row.group.hide();
            row.group_shown = Some(false);
        }
        return;
    };
    if row.group_shown != Some(true) {
        row.group.show();
        row.group_shown = Some(true);
    }
    let controls = controls_for(key);
    let next = (controls.start, controls.stop, controls.restart);
    if row.shown != Some(next) {
        set_visible(&mut row.buttons.start, next.0);
        set_visible(&mut row.buttons.stop, next.1);
        set_visible(&mut row.buttons.restart, next.2);
        row.shown = Some(next);
    }
}

struct StatusOutputs {
    backend: ServiceRow,
    frontend: ServiceRow,
    url: Output,
    detail: Output,
}

/// 构造状态刷新回调：只在内容变化时写回，避免清除用户选中内容。
fn status_ticker(
    config: &LauncherConfig,
    outputs: StatusOutputs,
) -> Arc<Mutex<dyn FnMut() + Send>> {
    let status = Arc::clone(&config.status);
    let refresh = move || -> StatusView {
        match status.lock() {
            Ok(v) => v.clone(),
            Err(_) => StatusView::new(),
        }
    };
    let StatusOutputs {
        mut backend,
        mut frontend,
        mut url,
        mut detail,
    } = outputs;
    let mut last_backend = String::new();
    let mut last_frontend = String::new();
    let mut last_url = String::new();
    let mut last_detail = String::new();
    let home_hint = config.home_hint.clone();
    let tick = {
        let refresh = Arc::new(Mutex::new(refresh));
        move || {
            let view = (refresh
                .lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner))();
            update_output(&mut backend.status, &mut last_backend, &view.backend);
            backend.status.set_text_color(tone_color(&view.tone));
            update_output(&mut frontend.status, &mut last_frontend, &view.frontend);
            // 地址为空（服务未就绪/已停止）时回到提示语，避免显示失效地址。
            update_output(
                &mut url,
                &mut last_url,
                display_or(&view.home_url, &home_hint),
            );
            update_output(&mut detail, &mut last_detail, &view.detail);
            sync_row(Some(&view.backend_key), &mut backend);
            sync_row(view.frontend_key.as_deref(), &mut frontend);
        }
    };
    Arc::new(Mutex::new(tick))
}

/// 运行启动器窗口，返回退出原因文本。窗口关闭或点"退出"都会结束事件循环。
#[must_use]
pub fn run(config: &LauncherConfig) -> String {
    let _app = app::App::default().with_scheme(app::Scheme::Gtk);

    let mut wind = Window::default()
        .with_size(660, 300)
        .center_screen()
        .with_label(&config.title);
    wind.set_color(ROW_BG);
    // FLTK copies the icon pixels, so the temporary image can be dropped safely.
    if let Ok(icon) = PngImage::from_data(include_bytes!("../../assets/logo.png")) {
        wind.set_icon(Some(icon));
    }

    let mut body = Pack::default().with_size(ROW_W, 260).with_pos(20, 20);
    body.set_spacing(8);

    let on_action = &config.on_action;
    let mut outputs = StatusOutputs {
        backend: service_row("后端服务", "启动中", Service::Backend, on_action),
        frontend: service_row("前端服务", "-", Service::Frontend, on_action),
        url: status_row("主页地址", &config.home_hint),
        detail: status_row("补充信息", ""),
    };

    let mut quick = Pack::default().with_size(ROW_W, 32);
    quick.set_type(PackType::Horizontal);
    quick.set_spacing(6);
    let but_home = Button::default().with_size(BUTTON_W, 32).with_label("主页");
    let but_logs = Button::default().with_size(BUTTON_W, 32).with_label("日志");
    let but_quit = Button::default().with_size(BUTTON_W, 32).with_label("退出");
    quick.end();

    let mut note = Frame::default()
        .with_size(ROW_W, 26)
        .with_label("状态文本可选中后按 Ctrl+C 复制；业务页面请在系统默认浏览器中访问。");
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

    // 全局按钮回调：只转发意图，耗时业务由 on_action 的调用方放到后台线程。
    bind_button(but_home, Action::OpenHome, on_action);
    bind_button(but_logs, Action::OpenLogs, on_action);
    bind_quit_button(but_quit, on_action);

    // 首帧前同步一次，避免按钮在首个定时器触发前显示错误状态。
    if let Ok(view) = config.status.lock() {
        sync_row(Some(&view.backend_key), &mut outputs.backend);
        sync_row(view.frontend_key.as_deref(), &mut outputs.frontend);
    }

    // 状态定时刷新：读取共享快照，仅更新展示与按钮可见性，不触碰业务状态。
    let ticker = status_ticker(config, outputs);
    arm_timer(ticker);

    wind.show();
    app::run().ok();

    "用户在启动器窗口退出或关闭窗口".to_string()
}

/// 注册一次状态刷新定时器，并在每次触发后重新注册，形成周期轮询。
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
        let hint = "服务启动后显示地址";
        assert_eq!(display_or("", hint), hint);
        assert_eq!(
            display_or("http://127.0.0.1:4040", hint),
            "http://127.0.0.1:4040"
        );
    }
}
