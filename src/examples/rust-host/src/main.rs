//! Rust 样例宿主：以 `xlauncher::run` 驱动的双服务窗口。
//!
//! 与 Go 自带进程池的样例不同，这里由宿主持有共享状态快照，在 `on_action`
//! 回调中处理按钮意图。为便于无外部依赖地演示，启停只推进状态快照，不启动
//! 真实进程；接入真实服务时把 `spawn_transition` 替换为进程管理调用即可。
//!
//! 所有退出路径均通过 `append_exit_reason` 留痕（工程约束）。

use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::Duration;

use xlauncher::model::{run_state, Action, LauncherConfig, ProgramView, StatusView};
use xlauncher::system::{append_exit_reason, open_browser, open_path};

const LOG_DIR: &str = "data";
const TRANSITION_MS: u64 = 600;

/// 首帧状态快照：后端运行中、前端已停止。程序行数量按此快照确定。
#[must_use]
fn initial_view() -> StatusView {
    StatusView {
        programs: vec![
            ProgramView {
                id: "backend".to_string(),
                cmd: "./backend --port 4103".to_string(),
                state: run_state::RUNNING.to_string(),
                url: "http://127.0.0.1:4103".to_string(),
                ..ProgramView::default()
            },
            ProgramView {
                id: "frontend".to_string(),
                cmd: "./web --port 4104".to_string(),
                state: run_state::STOPPED.to_string(),
                url: "http://127.0.0.1:4104".to_string(),
                ..ProgramView::default()
            },
        ],
        home_url: "http://127.0.0.1:4104".to_string(),
        detail: "rust-host 样例：按钮回调推进状态快照，可换成真实进程管理。".to_string(),
        ..StatusView::new()
    }
}

/// 更新指定程序的状态键；找不到 ID 时静默忽略。
fn set_state(status: &Arc<Mutex<StatusView>>, id: &str, state: &str) {
    if let Ok(mut view) = status.lock() {
        if let Some(program) = view.programs.iter_mut().find(|p| p.id == id) {
            program.state = state.to_string();
        }
    }
}

/// 模拟一次带中间态的启停：先写入 transient，再在后台线程写入最终态。
/// 真实宿主应在这里启动/停止子进程，并把就绪结果写回快照。
fn spawn_transition(
    status: Arc<Mutex<StatusView>>,
    id: String,
    transient: &'static str,
    final_state: &'static str,
) {
    set_state(&status, &id, transient);
    thread::spawn(move || {
        thread::sleep(Duration::from_millis(TRANSITION_MS));
        set_state(&status, &id, final_state);
    });
}

/// 查找程序 URL；按钮回调用它决定「打开」的目标。
#[must_use]
fn find_url(status: &Arc<Mutex<StatusView>>, id: &str) -> Option<String> {
    let view = status.lock().ok()?;
    view.programs
        .iter()
        .find(|p| p.id == id)
        .map(|p| p.url.clone())
}

/// 构造统一动作回调。耗时操作必须放到后台线程，不能阻塞 FLTK 事件循环。
#[must_use]
fn action_handler(status: Arc<Mutex<StatusView>>) -> Arc<dyn Fn(Action) + Send + Sync> {
    Arc::new(move |action| match action {
        Action::Start(id) => spawn_transition(
            Arc::clone(&status),
            id,
            run_state::STARTING,
            run_state::RUNNING,
        ),
        Action::Restart(id) => spawn_transition(
            Arc::clone(&status),
            id,
            run_state::STOPPING,
            run_state::RUNNING,
        ),
        Action::Stop(id) => spawn_transition(
            Arc::clone(&status),
            id,
            run_state::STOPPING,
            run_state::STOPPED,
        ),
        Action::Open(id) => {
            if let Some(url) = find_url(&status, &id) {
                let _ = open_browser(&url);
            }
        }
        Action::OpenHome => {
            let home = status
                .lock()
                .map_or_else(|_| String::new(), |v| v.home_url.clone());
            if !home.is_empty() {
                let _ = open_browser(&home);
            }
        }
        Action::OpenLogs => {
            let _ = open_path(&PathBuf::from(LOG_DIR));
        }
        Action::Quit => {}
    })
}

fn main() {
    let status = Arc::new(Mutex::new(initial_view()));
    let cfg = LauncherConfig {
        title: "xlauncher - Rust Host".to_string(),
        note: "rust-host 样例：按钮仅模拟状态变化，可替换为真实进程管理。".to_string(),
        log_dir: PathBuf::from(LOG_DIR),
        icon: None,
        status: Arc::clone(&status),
        on_action: action_handler(Arc::clone(&status)),
    };

    let reason = xlauncher::run(&cfg);
    append_exit_reason(&PathBuf::from(LOG_DIR), "rust-host", 0, &reason);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn initial_view_has_two_program_rows() {
        let view = initial_view();
        assert_eq!(view.programs.len(), 2);
        assert_eq!(view.programs[0].id, "backend");
        assert_eq!(view.programs[1].id, "frontend");
        assert_eq!(view.programs[0].state, run_state::RUNNING);
    }

    #[test]
    fn state_transition_updates_matching_program() {
        let status = Arc::new(Mutex::new(initial_view()));
        set_state(&status, "frontend", run_state::RUNNING);
        assert_eq!(status.lock().unwrap().programs[1].state, run_state::RUNNING);
        set_state(&status, "missing", run_state::FAILED);
        assert_eq!(status.lock().unwrap().programs[0].state, run_state::RUNNING);
    }

    #[test]
    fn find_url_returns_program_url() {
        let status = Arc::new(Mutex::new(initial_view()));
        assert_eq!(
            find_url(&status, "backend").as_deref(),
            Some("http://127.0.0.1:4103")
        );
        assert_eq!(find_url(&status, "missing"), None);
    }
}
