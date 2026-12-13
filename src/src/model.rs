//! 启动器数据模型：窗口只读状态快照 + 按钮回调。
//!
//! 数据（状态文本）与 UI（FLTK 窗口）分离：生产模式与 dev 模式各自提供
//! 状态来源与命令处理，窗口层不感知状态来自进程内还是状态文件。

use std::path::PathBuf;
use std::sync::{Arc, Mutex};

/// 机器可读的运行状态键：窗口据此决定启停按钮的显示，避免匹配中文展示文本。
pub mod run_state {
    pub const STARTING: &str = "starting";
    pub const RUNNING: &str = "running";
    pub const STOPPING: &str = "stopping";
    pub const STOPPED: &str = "stopped";
    pub const FAILED: &str = "failed";
}

/// 启动器与编排器的命令协议值（集中定义避免魔法字符串散落）。
pub mod protocol {
    pub mod action {
        pub const START: &str = "start";
        pub const STOP: &str = "stop";
        pub const RESTART: &str = "restart";
        pub const QUIT: &str = "quit";
    }

    pub mod target {
        pub const RUST: &str = "rust";
        pub const WEB: &str = "web";
        pub const ALL: &str = "all";
    }
}

/// 启停按钮作用的服务。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Service {
    Backend,
    Frontend,
}

/// 单个服务当前应显示的按钮组合。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Controls {
    pub start: bool,
    pub stop: bool,
    pub restart: bool,
}

/// 由运行状态键推导按钮可见性：运行中显示停止/重启，停止或失败显示启动。
#[must_use]
pub fn controls_for(key: &str) -> Controls {
    match key {
        run_state::RUNNING => Controls {
            start: false,
            stop: true,
            restart: true,
        },
        run_state::STARTING => Controls {
            start: false,
            stop: true,
            restart: false,
        },
        run_state::STOPPING => Controls {
            start: false,
            stop: false,
            restart: false,
        },
        _ => Controls {
            start: true,
            stop: false,
            restart: false,
        },
    }
}

/// 窗口展示用的状态快照（纯展示字符串 + 服务状态键，不含业务逻辑）。
#[derive(Debug, Clone, Default)]
pub struct StatusView {
    /// 后端服务运行状态键（见 `run_state`）。
    pub backend_key: String,
    /// 后端服务状态文本。
    pub backend: String,
    /// 前端服务运行状态键；`None` 表示无独立前端服务（生产单文件）。
    pub frontend_key: Option<String>,
    /// 前端服务状态文本（dev 模式有独立前端；生产模式与后端同一进程）。
    pub frontend: String,
    /// 后端服务色调键：ok / warn / fail / idle。
    pub tone: String,
    /// 主页地址。
    pub home_url: String,
    /// 补充信息（端口、失败原因等）。
    pub detail: String,
}

impl StatusView {
    #[must_use]
    pub fn new() -> Self {
        Self {
            tone: "idle".to_string(),
            ..Default::default()
        }
    }
}

/// 按钮意图：窗口层只负责把意图转成回调，不执行业务。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Action {
    Start(Service),
    Stop(Service),
    Restart(Service),
    OpenHome,
    OpenLogs,
    Quit,
}

/// 启动器配置：状态源 + 按钮回调 + 展示提示。
///
/// 回调统一返回 `()`，耗时操作由调用方自行放到后台线程，避免阻塞 FLTK 事件循环
///（TDD v1.1：FLTK 事件循环不能被阻塞）。
///
/// `icon` 由调用方注入（应用品牌图标），库不内嵌任何默认图标；`None` 时窗口不设置图标。
pub struct LauncherConfig {
    pub title: String,
    pub home_hint: String,
    pub log_dir: PathBuf,
    /// 可选窗口图标（PNG 字节）；调用方注入，库不内嵌默认图标。
    pub icon: Option<Vec<u8>>,
    /// 共享状态快照，由调用方周期更新；窗口定时器读取并刷新标签与按钮。
    pub status: Arc<Mutex<StatusView>>,
    /// 按钮回调。用 Arc 包裹以便窗口定时器与回调共享。
    pub on_action: Arc<dyn Fn(Action) + Send + Sync>,
}

/// 状态色调到 FLTK 颜色的映射键常量（在 view 层转具体颜色）。
pub mod tone {
    pub const OK: &str = "ok";
    pub const WARN: &str = "warn";
    pub const FAIL: &str = "fail";
    pub const IDLE: &str = "idle";
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn controls_follow_run_state() {
        assert_eq!(
            controls_for(run_state::RUNNING),
            Controls {
                start: false,
                stop: true,
                restart: true
            }
        );
        assert_eq!(
            controls_for(run_state::STARTING),
            Controls {
                start: false,
                stop: true,
                restart: false
            }
        );
        assert_eq!(
            controls_for(run_state::STOPPING),
            Controls {
                start: false,
                stop: false,
                restart: false
            }
        );
        for key in [run_state::STOPPED, run_state::FAILED, ""] {
            assert_eq!(
                controls_for(key),
                Controls {
                    start: true,
                    stop: false,
                    restart: false
                }
            );
        }
    }
}
