//! 启动器数据模型：窗口只读状态快照 + 按钮意图。
//!
//! 本模块实现 main 分支 `doc/CONTRACT.md` v1 的 Rust 侧契约；
//! 数据（状态键 + 展示文本）与 UI（FLTK 窗口）分离，视图层不执行业务。
//!
//! `programs` 是契约规范列表；旧的 backend/frontend 字段保留兼容，
//! 当 `programs` 为空时视图层回退到旧字段渲染。

use std::path::PathBuf;
use std::sync::{Arc, Mutex};

/// 统一中文文案（UI 规范 v1）。
pub mod label {
    pub const START: &str = "启动";
    pub const STOP: &str = "停止";
    pub const RESTART: &str = "重启";
    pub const OPEN: &str = "打开";
    pub const HOME: &str = "主页";
    pub const LOGS: &str = "日志";
    pub const QUIT: &str = "退出";
    pub const TEXT_STARTING: &str = "启动中";
    pub const TEXT_RUNNING: &str = "运行中";
    pub const TEXT_STOPPING: &str = "停止中";
    pub const TEXT_STOPPED: &str = "已停止";
    pub const TEXT_FAILED: &str = "失败";
    pub const HOME_HINT: &str = "服务启动后显示地址";
    pub const COPY_HINT: &str =
        "状态文本可选中后按 Ctrl+C 复制；业务页面请在系统默认浏览器中访问。";
}

/// 机器可读的运行状态键：窗口据此决定按钮显示，避免匹配中文展示文本。
pub mod run_state {
    pub const STARTING: &str = "starting";
    pub const RUNNING: &str = "running";
    pub const STOPPING: &str = "stopping";
    pub const STOPPED: &str = "stopped";
    pub const FAILED: &str = "failed";
}

/// 状态色调键（颜色映射在 view 层）。
pub mod tone {
    pub const OK: &str = "ok";
    pub const WARN: &str = "warn";
    pub const FAIL: &str = "fail";
    pub const IDLE: &str = "idle";
}

/// 启动器与编排器的命令协议值。
pub mod protocol {
    pub mod action {
        pub const START: &str = "start";
        pub const STOP: &str = "stop";
        pub const RESTART: &str = "restart";
        pub const OPEN: &str = "open";
        pub const OPEN_HOME: &str = "open_home";
        pub const OPEN_LOGS: &str = "open_logs";
        pub const QUIT: &str = "quit";
    }

    pub mod target {
        pub const RUST: &str = "rust";
        pub const WEB: &str = "web";
        pub const ALL: &str = "all";
    }
}

/// 兼容旧接口的双服务标识；新代码以 `ProgramView.id` 作为目标。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Service {
    Backend,
    Frontend,
}

impl Service {
    /// 旧服务对应的契约 ID。
    #[must_use]
    pub const fn id(self) -> &'static str {
        match self {
            Self::Backend => "backend",
            Self::Frontend => "frontend",
        }
    }
}

/// 单个程序当前应显示的按钮组合（契约 2.4）。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Controls {
    pub start: bool,
    pub stop: bool,
    pub restart: bool,
    pub open: bool,
}

/// 由状态键与地址可用性推导按钮可见性。
#[must_use]
pub fn controls_for(key: &str, has_url: bool) -> Controls {
    match key {
        run_state::RUNNING => Controls {
            start: false,
            stop: true,
            restart: true,
            open: has_url,
        },
        run_state::STARTING => Controls {
            start: false,
            stop: true,
            restart: false,
            open: has_url,
        },
        run_state::STOPPING => Controls {
            start: false,
            stop: false,
            restart: false,
            open: has_url,
        },
        run_state::FAILED => Controls {
            start: true,
            stop: false,
            restart: false,
            open: has_url,
        },
        _ => Controls {
            start: true,
            stop: false,
            restart: false,
            open: has_url,
        },
    }
}

/// 未知状态归一为 `stopped`（契约 2.1）。
#[must_use]
pub fn resolve_state(state: &str) -> &str {
    match state {
        run_state::STARTING
        | run_state::RUNNING
        | run_state::STOPPING
        | run_state::STOPPED
        | run_state::FAILED => state,
        _ => run_state::STOPPED,
    }
}

/// 状态键推导色调键（契约 2.1）。
#[must_use]
pub fn tone_for(state: &str) -> &'static str {
    match state {
        run_state::RUNNING => tone::OK,
        run_state::STARTING | run_state::STOPPING => tone::WARN,
        run_state::FAILED => tone::FAIL,
        _ => tone::IDLE,
    }
}

/// 状态键的默认中文文案（契约 2.1）。
#[must_use]
pub fn text_for(state: &str) -> &'static str {
    match state {
        run_state::STARTING => label::TEXT_STARTING,
        run_state::RUNNING => label::TEXT_RUNNING,
        run_state::STOPPING => label::TEXT_STOPPING,
        run_state::FAILED => label::TEXT_FAILED,
        _ => label::TEXT_STOPPED,
    }
}

/// 单个程序的视图快照（契约 2.3）。
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct ProgramView {
    pub id: String,
    pub cmd: String,
    pub state: String,
    pub text: String,
    pub tone: String,
    pub url: String,
    pub detail: String,
}

impl ProgramView {
    #[must_use]
    pub fn state_key(&self) -> &str {
        resolve_state(&self.state)
    }

    #[must_use]
    pub fn tone_key(&self) -> &str {
        if self.tone.is_empty() {
            tone_for(self.state_key())
        } else {
            &self.tone
        }
    }

    #[must_use]
    pub fn text_value(&self) -> &str {
        if self.text.is_empty() {
            text_for(self.state_key())
        } else {
            &self.text
        }
    }
}

/// 窗口展示用的状态快照（纯展示数据，不含业务逻辑）。
///
/// `programs` 非空时按契约列表渲染；为空时回退到旧 backend/frontend 字段。
#[derive(Debug, Clone, Default)]
pub struct StatusView {
    pub programs: Vec<ProgramView>,

    pub backend_key: String,
    pub backend: String,
    pub frontend_key: Option<String>,
    pub frontend: String,
    pub tone: String,
    pub home_url: String,
    pub detail: String,
}

impl StatusView {
    #[must_use]
    pub fn new() -> Self {
        Self {
            tone: tone::IDLE.to_string(),
            ..Default::default()
        }
    }
}

/// 按钮意图：窗口层只转发意图，不执行业务（契约第 4 节）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Action {
    Start(String),
    Stop(String),
    Restart(String),
    Open(String),
    OpenHome,
    OpenLogs,
    Quit,
}

/// 启动器配置：状态源 + 按钮回调 + 展示提示。
///
/// 回调统一返回 `()`，耗时操作由调用方放到后台线程，避免阻塞 FLTK 事件循环。
/// `icon` 由调用方注入，库不内嵌任何默认图标。
pub struct LauncherConfig {
    pub title: String,
    pub home_hint: String,
    pub log_dir: PathBuf,
    pub icon: Option<Vec<u8>>,
    pub status: Arc<Mutex<StatusView>>,
    pub on_action: Arc<dyn Fn(Action) + Send + Sync>,
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn controls_follow_run_state() {
        assert_eq!(
            controls_for(run_state::RUNNING, true),
            Controls {
                start: false,
                stop: true,
                restart: true,
                open: true,
            }
        );
        assert_eq!(
            controls_for(run_state::STARTING, false),
            Controls {
                start: false,
                stop: true,
                restart: false,
                open: false,
            }
        );
        assert_eq!(
            controls_for(run_state::STOPPING, true),
            Controls {
                start: false,
                stop: false,
                restart: false,
                open: true,
            }
        );
        for key in [run_state::STOPPED, run_state::FAILED, ""] {
            assert_eq!(
                controls_for(key, false),
                Controls {
                    start: true,
                    stop: false,
                    restart: false,
                    open: false,
                }
            );
        }
    }

    #[test]
    fn program_view_derives_contract_values() {
        let p = ProgramView {
            id: "backend".to_string(),
            state: run_state::RUNNING.to_string(),
            ..ProgramView::default()
        };
        assert_eq!(p.state_key(), run_state::RUNNING);
        assert_eq!(p.tone_key(), tone::OK);
        assert_eq!(p.text_value(), label::TEXT_RUNNING);

        let unknown = ProgramView::default();
        assert_eq!(unknown.state_key(), run_state::STOPPED);
        assert_eq!(unknown.tone_key(), tone::IDLE);
    }
}
