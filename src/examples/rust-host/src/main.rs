//! Rust 统一样例宿主：读取 Go/Rust 共用的 scenarios.txt，构造状态快照与回调，
//! 调用 `xlauncher::run`。子进程由本宿主的 `runtime` 模块真实管理，功能与 Go 版对齐。
//!
//! 用法：
//!
//!   rust-host [--print] [--services <dir>] [scenario] [scenarios.txt]
//!
//!   --print      仅打印解析后的规范字段（用于与 Go 宿主对比逻辑一致性）
//!   --services   服务二进制目录，默认取环境变量 `XLAUNCHER_SERVICES_DIR` 或 `dist/services`
//!
//! 所有退出路径通过 `append_exit_reason` 留痕（工程约束）。

mod runtime;
mod scenario;

use std::env;
use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::thread;

use xlauncher::model::{Action, LauncherConfig, StatusView};
use xlauncher::system::{append_exit_reason, open_browser, open_path};

use runtime::Runtime;

const LOG_DIR: &str = "data";

fn default_scenario_file() -> PathBuf {
    if let Ok(env_path) = env::var("XLAUNCHER_SCENARIOS") {
        return PathBuf::from(env_path);
    }
    if let Ok(exe) = env::current_exe() {
        if let Some(parent) = exe.parent() {
            let candidate = parent.join("scenarios.txt");
            if candidate.exists() {
                return candidate;
            }
        }
    }
    PathBuf::from("scenarios.txt")
}

fn services_dir() -> PathBuf {
    match env::var("XLAUNCHER_SERVICES_DIR") {
        Ok(dir) => PathBuf::from(dir),
        Err(_) => PathBuf::from("dist/services"),
    }
}

/// 构造动作回调：耗时操作放后台线程，不阻塞 FLTK 事件循环。
fn action_handler(
    rt: Arc<Runtime>,
    status: Arc<Mutex<StatusView>>,
) -> Arc<dyn Fn(Action) + Send + Sync> {
    Arc::new(move |action| match action {
        Action::Start(_) | Action::Restart(_) | Action::Stop(_) => {
            let rt = Arc::clone(&rt);
            thread::spawn(move || match action {
                Action::Start(id) => rt.start(&id),
                Action::Restart(id) => rt.restart(&id),
                Action::Stop(id) => rt.stop(&id),
                _ => {}
            });
        }
        Action::Open(id) => {
            if let Some(url) = rt.url_of(&id) {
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

struct Args {
    print_only: bool,
    services: PathBuf,
    name: String,
    path: PathBuf,
}

fn parse_args() -> Args {
    let mut args: Vec<String> = env::args().skip(1).collect();
    let print_only = args.first().is_some_and(|a| a == "--print");
    if print_only {
        args.remove(0);
    }
    let mut services = services_dir();
    if args.first().is_some_and(|a| a == "--services") {
        args.remove(0);
        let value = args.remove(0);
        services = PathBuf::from(value);
    }
    let name = args.first().cloned().unwrap_or_default();
    let path = match args.get(1) {
        Some(value) => PathBuf::from(value),
        None => default_scenario_file(),
    };
    Args {
        print_only,
        services,
        name,
        path,
    }
}

fn main() {
    let args = parse_args();
    let scene = match scenario::load(&args.path, &args.name) {
        Ok(s) => s,
        Err(err) => {
            eprintln!("load scenario: {err}");
            append_exit_reason(&PathBuf::from(LOG_DIR), "rust-host", 2, &err);
            std::process::exit(1);
        }
    };
    if args.print_only {
        for field in scene.fields() {
            println!("{field}");
        }
        return;
    }

    let status = Arc::new(Mutex::new(StatusView::new()));
    let rt = Arc::new(Runtime::new(
        &scene,
        args.services.as_path(),
        Arc::clone(&status),
    ));
    let cfg = LauncherConfig {
        title: scene.title.clone(),
        note: scene.note.clone(),
        log_dir: PathBuf::from(&scene.log_dir),
        icon: None,
        status: Arc::clone(&status),
        on_action: action_handler(Arc::clone(&rt), Arc::clone(&status)),
    };

    // 首帧按场景预启服务，与 Go 库启动时自动 StartAll 的行为一致。
    let ids: Vec<String> = match status.lock() {
        Ok(v) => v.programs.iter().map(|p| p.id.clone()).collect(),
        Err(_) => Vec::new(),
    };
    for id in ids {
        rt.start(&id);
    }

    let reason = xlauncher::run(&cfg);
    rt.stop_all();
    append_exit_reason(&PathBuf::from(LOG_DIR), "rust-host", 0, &reason);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn services_dir_defaults_to_services_path() {
        assert!(services_dir().to_string_lossy().ends_with("services"));
    }
}
