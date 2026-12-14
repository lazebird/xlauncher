//! 全局操作栏：主页 / 日志按配置值按需显示，退出始终靠右。
//!
//! v1.8 起由「置灰禁用」改为「显示/隐藏」：没有主页地址或日志目录时按钮
//! 完全不渲染、不占位；隐藏后收缩前置 spacer，使「退出」仍贴窗口右侧。

use std::ffi::OsStr;
use std::sync::{Arc, Mutex};

use fltk::{
    button::Button,
    frame::Frame,
    group::{Pack, PackType},
    prelude::*,
};

use crate::icons;
use crate::model::{label, Action};
use crate::view::{
    bind_button, bind_quit_button, with_icon, ActionCallback, BAR_H, BUTTON_GAP, BUTTON_W, ROW_W,
};

/// 前置 spacer 宽度：退出始终可见，加上 `extra` 个按需按钮，
/// 满足 `spacer + (extra+1)*(BUTTON_W+BUTTON_GAP) = ROW_W`。
#[must_use]
pub(crate) fn action_bar_spacer(extra: usize) -> i32 {
    let extra = i32::try_from(extra.min(2)).unwrap_or(2);
    (ROW_W - (extra + 1) * (BUTTON_W + BUTTON_GAP)).max(0)
}

/// 主页按钮显示条件：主页地址非空。
#[must_use]
pub(crate) fn home_visible(home_url: &str) -> bool {
    !home_url.is_empty()
}

/// 日志按钮显示条件：日志目录非空。
#[must_use]
pub(crate) fn logs_visible(log_dir: &OsStr) -> bool {
    !log_dir.is_empty()
}

/// 全局按钮与容器引用；FLTK 控件 clone 共享同一底层对象，
/// 因此 ticker 可以用副本动态改可见性。
pub(crate) struct ActionBarControls {
    pub(crate) bar: Pack,
    home: Button,
    logs: Button,
    spacer: Frame,
    logs_shown: bool,
    home_last: Option<bool>,
    logs_last: Option<bool>,
}

impl ActionBarControls {
    /// 每次刷新按当前主页地址重新判定可见性；日志目录为窗口级配置，构造时确定。
    /// 只在可见性变化时重排，避免每 0.4s 无谓重绘。
    pub(crate) fn apply(&mut self, home: bool) {
        let logs = self.logs_shown;
        let home_changed = set_visible_tracked(&mut self.home, home, &mut self.home_last);
        let logs_changed = set_visible_tracked(&mut self.logs, logs, &mut self.logs_last);
        if !home_changed && !logs_changed {
            return;
        }
        // 隐藏控件不占位；收缩 spacer 让退出仍靠右。
        self.spacer.set_size(
            action_bar_spacer(usize::from(home) + usize::from(logs)),
            BAR_H,
        );
        let (x, y, w, h) = (self.bar.x(), self.bar.y(), self.bar.w(), self.bar.h());
        self.bar.resize(x, y, w, h);
        self.bar.redraw();
    }
}

fn set_visible_tracked(button: &mut Button, visible: bool, last: &mut Option<bool>) -> bool {
    if *last == Some(visible) {
        return false;
    }
    if visible {
        button.show();
    } else {
        button.hide();
    }
    *last = Some(visible);
    true
}

/// 构造全局操作栏并绑定三个动作回调。
/// 顺序固定为主页 → 日志 → 弹性间隔 → 退出；主页/日志地址为空时隐藏。
pub(crate) fn build_action_bar(
    home: bool,
    logs: bool,
    on_action: &ActionCallback,
) -> ActionBarControls {
    let mut quick = Pack::default().with_size(ROW_W, BAR_H);
    quick.set_type(PackType::Horizontal);
    quick.set_spacing(BUTTON_GAP);
    // FLTK Pack 按控件添加顺序横向排列。spacer 必须放在主页/日志之后、
    // 退出之前：若放到最前面，会把主页和日志一起推到窗口右侧（v1.8 回归）。
    let home_btn = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::HOME),
        icons::home(),
    );
    let logs_btn = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::LOGS),
        icons::logs(),
    );
    let spacer = Frame::default().with_size(action_bar_spacer(2), BAR_H);
    let quit_btn = with_icon(
        Button::default()
            .with_size(BUTTON_W, BAR_H)
            .with_label(label::QUIT),
        icons::quit(),
    );
    quick.end();

    let no_id = || Arc::new(Mutex::new(String::new()));
    bind_button(home_btn.clone(), |_| Action::OpenHome, no_id(), on_action);
    bind_button(logs_btn.clone(), |_| Action::OpenLogs, no_id(), on_action);
    bind_quit_button(quit_btn, on_action);

    let mut controls = ActionBarControls {
        bar: quick.clone(),
        home: home_btn,
        logs: logs_btn,
        spacer,
        logs_shown: logs,
        home_last: None,
        logs_last: None,
    };
    controls.apply(home);
    controls
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn global_buttons_follow_value_presence() {
        // v1.8：空值隐藏、非空显示（每次刷新可重新判定）。
        assert!(!home_visible(""));
        assert!(home_visible("http://127.0.0.1:4040"));
        assert!(!logs_visible(OsStr::new("")));
        assert!(logs_visible(OsStr::new("data")));
    }

    #[test]
    fn spacer_shrinks_when_buttons_hidden() {
        // 隐藏的按钮不占位：spacer 吸收其宽度，退出仍贴右边缘。
        for extra in 0..=2 {
            let width = action_bar_spacer(extra);
            assert_eq!(
                width + i32::try_from(extra + 1).unwrap() * (BUTTON_W + BUTTON_GAP),
                ROW_W,
                "extra={extra} 时 spacer + 可见按钮应恰好占满全局栏"
            );
        }
        assert!(action_bar_spacer(0) > action_bar_spacer(1));
        assert!(action_bar_spacer(1) > action_bar_spacer(2));
        // 越界输入被夹紧，不产生负宽度。
        assert_eq!(action_bar_spacer(9), action_bar_spacer(2));
    }
}
