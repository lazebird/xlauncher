//! 系统原生命令：打开默认浏览器 / 打开目录。不内嵌浏览器内核（PRD 7.2）。
//! 业务页面由系统默认浏览器访问，启动器窗口不渲染业务内容。

use std::ffi::OsStr;
use std::io::Write;
use std::path::{Path, PathBuf};
#[cfg(not(target_os = "windows"))]
use std::process::{Command, Stdio};
use std::time::{SystemTime, UNIX_EPOCH};

/// Append an exit reason to the log file.
///
/// Windows GUI binaries launched from Explorer have no console, so stderr is
/// invisible. Persisting the reason keeps every exit path diagnosable. When the
/// requested log directory is unavailable, fall back to the temp directory.
pub fn append_exit_reason(log_dir: &Path, component: &str, code: i32, reason: &str) {
    let target_dir: PathBuf = if std::fs::create_dir_all(log_dir).is_ok() {
        log_dir.to_path_buf()
    } else {
        let fallback = std::env::temp_dir().join("LunaTV");
        if std::fs::create_dir_all(&fallback).is_err() {
            return;
        }
        fallback
    };
    let seconds = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs();
    let line = format!("[{seconds}] [{component}] exited with code={code}, reason: {reason}\n");
    let path = target_dir.join("exit-reason.log");
    if let Ok(mut file) = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(path)
    {
        let _ = file.write_all(line.as_bytes());
    }
}

/// Windows 下直接走系统 Shell 关联打开 URL/目录。
///
/// GUI 子系统进程没有控制台；若 spawn `cmd.exe /C start`，Windows 会为 cmd
/// 临时分配一个控制台窗口，表现为黑框一闪。ShellExecuteW 不创建 cmd 子进程，
/// 也不会把 URL 中的 `&` 等字符当作命令分隔符。
#[cfg(target_os = "windows")]
mod windows_shell {
    use std::ffi::OsStr;
    use std::os::windows::ffi::OsStrExt;

    #[link(name = "shell32")]
    extern "system" {
        fn ShellExecuteW(
            hwnd: *mut std::ffi::c_void,
            operation: *const u16,
            file: *const u16,
            parameters: *const u16,
            directory: *const u16,
            show_cmd: i32,
        ) -> *mut std::ffi::c_void;
    }

    /// 调用 Shell 的 open 动词；返回值 > 32 表示成功。
    pub fn open(target: &OsStr) -> bool {
        let operation: Vec<u16> = OsStr::new("open")
            .encode_wide()
            .chain(std::iter::once(0))
            .collect();
        let file: Vec<u16> = target.encode_wide().chain(std::iter::once(0)).collect();
        // SW_SHOWNORMAL = 1
        let result = unsafe {
            ShellExecuteW(
                std::ptr::null_mut(),
                operation.as_ptr(),
                file.as_ptr(),
                std::ptr::null(),
                std::ptr::null(),
                1,
            )
        };
        (result as isize) > 32
    }
}

/// 用系统默认浏览器打开 URL，返回是否打开成功。
#[cfg(target_os = "windows")]
#[must_use]
pub fn open_browser(url: &str) -> bool {
    windows_shell::open(OsStr::new(url))
}

/// 用系统文件管理器打开目录（仅打开，不读取/展示日志内容）。
///
/// # Errors
///
/// 操作失败时返回错误。
#[cfg(target_os = "windows")]
pub fn open_path(path: &Path) -> std::io::Result<()> {
    if windows_shell::open(path.as_os_str()) {
        Ok(())
    } else {
        Err(std::io::Error::last_os_error())
    }
}

/// 打开 URL 的候选命令（程序名 + 参数），纯函数便于测试。
#[cfg(not(target_os = "windows"))]
fn browser_commands(url: &str) -> Vec<(&'static str, Vec<String>)> {
    #[cfg(target_os = "macos")]
    {
        vec![("open", vec![url.into()])]
    }
    #[cfg(not(any(target_os = "windows", target_os = "macos")))]
    {
        vec![
            ("xdg-open", vec![url.into()]),
            ("gio", vec!["open".to_string(), url.to_string()]),
        ]
    }
}

/// 用系统默认浏览器打开 URL，返回是否找到可用命令。
#[cfg(not(target_os = "windows"))]
#[must_use]
pub fn open_browser(url: &str) -> bool {
    run_first(browser_commands(url))
}

/// 用系统文件管理器打开目录（仅打开，不读取/展示日志内容）。
///
/// # Errors
///
/// 操作失败时返回错误。
#[cfg(not(target_os = "windows"))]
pub fn open_path(path: &Path) -> std::io::Result<()> {
    let arg = path.as_os_str();
    let candidates: Vec<(&str, Vec<&OsStr>)> = {
        #[cfg(target_os = "macos")]
        {
            vec![("open", vec![arg])]
        }
        #[cfg(not(any(target_os = "windows", target_os = "macos")))]
        {
            vec![("xdg-open", vec![arg])]
        }
    };
    for (program, args) in candidates {
        if Command::new(program).args(args).spawn().is_ok() {
            return Ok(());
        }
    }
    Err(std::io::Error::new(
        std::io::ErrorKind::NotFound,
        "未找到可用的文件管理器命令",
    ))
}

/// 依次尝试候选命令，第一个 spawn 成功即返回 true。
#[cfg(not(target_os = "windows"))]
fn run_first(commands: Vec<(&str, Vec<String>)>) -> bool {
    for (program, args) in commands {
        if Command::new(program)
            .args(&args)
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn()
            .is_ok()
        {
            return true;
        }
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn exit_reason_is_appended_to_log_file() {
        let unique = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_nanos();
        let dir = std::env::temp_dir().join(format!("lunatv-exit-test-{unique}"));
        append_exit_reason(&dir, "test", 7, "test exit");
        let text = std::fs::read_to_string(dir.join("exit-reason.log")).unwrap();
        assert!(text.contains("code=7"));
        assert!(text.contains("test exit"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[cfg(not(target_os = "windows"))]
    #[test]
    fn browser_commands_pass_url() {
        let url = "http://127.0.0.1:4040/watch";
        for (_, args) in browser_commands(url) {
            assert!(args.iter().any(|a| a == url));
        }
    }
}
