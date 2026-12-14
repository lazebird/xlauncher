//! 样例宿主的进程编排：在 `on_action` 回调中真实启动/停止/重启服务进程，
//! 并以 TCP 探活驱动 `StatusView` 状态，功能与 Go 库自带进程池对齐。
//!
//! Rust 库只负责视图层，进程管理由宿主实现；本模块即「同样的业务逻辑」在
//! Rust 侧的落地，与 Go 的 `src/lib/process` 行为一致。

use std::collections::HashMap;
use std::io::Write;
use std::net::{TcpStream, ToSocketAddrs};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use xlauncher::model::{run_state, ProgramView, StatusView};

use crate::scenario::Scenario;

const HEALTH_PERIOD: Duration = Duration::from_millis(500);
const HEALTH_RETRY: usize = 10;

/// 单个受管程序的运行时信息。
struct Managed {
    cmd: String,
    args: Vec<String>,
    work_dir: PathBuf,
    url: String,
    child: Option<Child>,
}

/// 进程编排器：持有子进程表与共享状态快照。
pub struct Runtime {
    managed: Mutex<HashMap<String, Managed>>,
    status: Arc<Mutex<StatusView>>,
    log_dir: PathBuf,
}

/// 把 URL 解析为 host:port，供 TCP 探活使用；无端口时按协议补默认端口。
fn addr_from_url(url: &str) -> Option<String> {
    let (scheme, rest) = url.split_once("://")?;
    let authority = rest.split('/').next()?.trim();
    if authority.is_empty() {
        return None;
    }
    if authority.contains(':') {
        return Some(authority.to_string());
    }
    let port = match scheme {
        "https" => 443,
        _ => 80,
    };
    Some(format!("{authority}:{port}"))
}

/// TCP 探活：在超时内尝试连接地址，成功即认为服务就绪。
fn probe_once(addr: &str) -> bool {
    let resolved: Vec<_> = match addr.to_socket_addrs() {
        Ok(addrs) => addrs.collect(),
        Err(_) => return false,
    };
    for target in resolved {
        if TcpStream::connect_timeout(&target, HEALTH_PERIOD).is_ok() {
            return true;
        }
    }
    false
}

/// 带重试的健康检查，与 Go 侧 500ms × 10 次保持一致。
fn wait_healthy(addr: &str) -> bool {
    for _ in 0..HEALTH_RETRY {
        if probe_once(addr) {
            return true;
        }
        std::thread::sleep(HEALTH_PERIOD);
    }
    false
}

fn append_log(log_dir: &Path, id: &str, line: &str) {
    let _ = std::fs::create_dir_all(log_dir);
    if let Ok(mut f) = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(log_dir.join(format!("{id}.log")))
    {
        let _ = writeln!(f, "{line}");
    }
}

fn set_state(status: &Arc<Mutex<StatusView>>, id: &str, state: &str) {
    if let Ok(mut view) = status.lock() {
        if let Some(p) = view.programs.iter_mut().find(|p| p.id == id) {
            p.state = state.to_string();
        }
    }
}

fn resolve_cmd(cmd: &str, work_dir: &Path) -> String {
    if cmd.is_empty() || PathBuf::from(cmd).is_absolute() || cmd.contains('/') {
        cmd.to_string()
    } else {
        work_dir.join(cmd).to_string_lossy().into_owned()
    }
}

impl Runtime {
    /// 依据场景初始化运行时：程序行首帧为 stopped，命令行展示解析后的路径。
    ///
    /// `services_dir` 为逻辑名到实际二进制的解析目录。
    #[must_use]
    pub fn new(scenario: &Scenario, services_dir: &Path, status: Arc<Mutex<StatusView>>) -> Self {
        let dir_view = services_dir;
        let log_dir = if scenario.log_dir.is_empty() {
            PathBuf::from("data")
        } else {
            PathBuf::from(&scenario.log_dir)
        };
        let mut managed = HashMap::new();
        let mut views = Vec::new();
        for p in &scenario.programs {
            let cmd = resolve_cmd(&p.cmd, dir_view);
            managed.insert(
                p.id.clone(),
                Managed {
                    cmd: cmd.clone(),
                    args: split_args(&p.args),
                    work_dir: services_dir.to_path_buf(),
                    url: p.url.clone(),
                    child: None,
                },
            );
            views.push(ProgramView {
                id: p.id.clone(),
                cmd,
                state: run_state::STOPPED.to_string(),
                url: p.url.clone(),
                ..ProgramView::default()
            });
        }
        if let Ok(mut view) = status.lock() {
            view.programs = views;
            view.home_url.clone_from(&scenario.homepage);
            view.detail.clone_from(&scenario.detail);
        }
        Self {
            managed: Mutex::new(managed),
            status,
            log_dir,
        }
    }

    /// 启动单个程序：拉起子进程 → 健康探活 → 置为 running。
    pub fn start(&self, id: &str) {
        set_state(&self.status, id, run_state::STARTING);
        let spawned = {
            let Ok(mut map) = self.managed.lock() else {
                return;
            };
            let Some(m) = map.get_mut(id) else {
                set_state(&self.status, id, run_state::FAILED);
                return;
            };
            if m.child.is_some() {
                return;
            }
            let result = Command::new(&m.cmd)
                .args(&m.args)
                .current_dir(&m.work_dir)
                .stdout(Stdio::null())
                .stderr(Stdio::null())
                .spawn();
            match result {
                Ok(child) => {
                    m.child = Some(child);
                    Some((m.cmd.clone(), m.url.clone()))
                }
                Err(err) => {
                    append_log(&self.log_dir, id, &format!("start failed: {err}"));
                    None
                }
            }
        };
        let Some((cmd, url)) = spawned else {
            set_state(&self.status, id, run_state::FAILED);
            return;
        };
        append_log(&self.log_dir, id, &format!("starting: {cmd}"));
        let healthy = url.is_empty() || addr_from_url(&url).is_none_or(|a| wait_healthy(&a));
        if healthy {
            set_state(&self.status, id, run_state::RUNNING);
            append_log(&self.log_dir, id, "running");
        } else {
            append_log(&self.log_dir, id, "health check failed");
            self.kill(id);
            set_state(&self.status, id, run_state::FAILED);
        }
    }

    /// 停止单个程序：kill 子进程并 reap，状态置为 stopped。
    pub fn stop(&self, id: &str) {
        set_state(&self.status, id, run_state::STOPPING);
        self.kill(id);
        set_state(&self.status, id, run_state::STOPPED);
        append_log(&self.log_dir, id, "stopped");
    }

    /// 重启：先停止再启动，与 Go 的 `Manager.Restart` 行为一致。
    pub fn restart(&self, id: &str) {
        self.stop(id);
        self.start(id);
    }

    /// 退出时停止全部程序，避免遗留子进程。
    pub fn stop_all(&self) {
        let ids: Vec<String> = match self.managed.lock() {
            Ok(m) => m.keys().cloned().collect(),
            Err(_) => return,
        };
        for id in ids {
            self.stop(&id);
        }
    }

    /// 查询程序 URL，供「打开」按钮使用。
    #[must_use]
    pub fn url_of(&self, id: &str) -> Option<String> {
        let map = self.managed.lock().ok()?;
        map.get(id).map(|m| m.url.clone()).filter(|u| !u.is_empty())
    }

    fn kill(&self, id: &str) {
        let mut child = {
            let Ok(mut map) = self.managed.lock() else {
                return;
            };
            match map.get_mut(id).and_then(|m| m.child.take()) {
                Some(c) => c,
                None => return,
            }
        };
        let _ = child.kill();
        let _ = child.wait();
    }
}

/// 把空格分隔的参数串切分为参数列表；空串返回空列表。
#[must_use]
pub fn split_args(args: &str) -> Vec<String> {
    args.split_whitespace().map(str::to_string).collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::scenario::Program;

    #[test]
    fn addr_from_url_adds_default_ports() {
        assert_eq!(
            addr_from_url("http://localhost:4101"),
            Some("localhost:4101".into())
        );
        assert_eq!(
            addr_from_url("https://example.com"),
            Some("example.com:443".into())
        );
        assert_eq!(
            addr_from_url("http://127.0.0.1:4102/path"),
            Some("127.0.0.1:4102".into())
        );
        assert_eq!(addr_from_url("not-a-url"), None);
    }

    #[test]
    fn split_args_handles_empty_and_multiple() {
        assert_eq!(split_args(""), Vec::<String>::new());
        assert_eq!(
            split_args("server/index.js --port 4040"),
            vec!["server/index.js", "--port", "4040"]
        );
    }

    #[test]
    fn runtime_initializes_stopped_rows() {
        let scenario = Scenario {
            name: "t".into(),
            title: "t".into(),
            homepage: "http://127.0.0.1:4101".into(),
            log_dir: "data".into(),
            detail: "d".into(),
            note: "n".into(),
            programs: vec![Program {
                id: "svc".into(),
                cmd: "svc".into(),
                url: "http://127.0.0.1:4101".into(),
                args: String::new(),
            }],
        };
        let status = Arc::new(Mutex::new(StatusView::new()));
        let rt = Runtime::new(&scenario, Path::new("dist/services"), Arc::clone(&status));
        let view = status.lock().unwrap();
        assert_eq!(view.programs.len(), 1);
        assert_eq!(view.programs[0].state, run_state::STOPPED);
        assert_eq!(view.home_url, scenario.homepage);
        assert_eq!(view.detail, scenario.detail);
        drop(view);
        assert_eq!(rt.url_of("svc").as_deref(), Some("http://127.0.0.1:4101"));
    }
}
