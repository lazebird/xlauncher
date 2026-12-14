//! 通用 FLTK 服务管理启动器窗口：只显示服务状态与启停按钮，业务页面由
//! 系统默认浏览器访问，不在窗口内渲染。
//!
//! 一文件一职责：model 定义数据与回调契约，view 负责 FLTK 渲染与事件循环，
//! system 提供原生打开浏览器/目录与退出原因记录，icons 提供与 Go 同款按钮图标。
//!
//! 本 crate 不感知状态来自进程内 runtime 还是状态文件，调用方通过
//! `LauncherConfig` 注入状态快照与按钮回调，便于多种宿主（生产单文件、
//! dev 编排器）复用同一套窗口。
//!
//! 对外参数、状态语义与 UI 规范以 main 分支的 `doc/CONTRACT.md` v1.6 和
//! `doc/UI_SPEC.md` v1.8 为基础；Rust 特有的用法见 `doc/USAGE-rust.md`。

mod action_bar;
mod icons;
pub mod model;
mod note;
pub mod system;
mod view;

pub use view::run;
