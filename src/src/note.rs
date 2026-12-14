//! 提示行点击复制：左键按下把完整 note 写入系统剪贴板，
//! 并短暂显示「已复制 ✓」再恢复（与 Go 侧交互一致）。

use fltk::{app, enums::Event, frame::Frame, prelude::*};

/// 判断 FLTK 原始按钮值是否为左键。
/// 用 `event_button()`（返回 i32）而非 `event_mouse_button()`：后者对非鼠标事件
/// 返回的无效值做 transmute，会在定时器/绘制事件中直接 abort。
#[must_use]
pub(crate) fn is_left_button(button: i32) -> bool {
    button == app::MouseButton::Left as i32
}

/// 给提示行 `Frame` 附加点击复制。
/// `Fl_Box` 默认不处理鼠标事件，注册 handle 后对复制点击返回 true 消费事件。
/// 先判 `Push` 再读按钮（短路），确保非鼠标事件不触碰按钮取值。
pub(crate) fn bind_note_copy(mut note: Frame, text: &str) -> Frame {
    let copy_text = text.to_string();
    note.handle(move |w, ev| {
        if ev == Event::Push && is_left_button(app::event_button()) {
            app::copy(&copy_text);
            w.set_label("已复制 ✓");
            let restore = copy_text.clone();
            let mut target = w.clone();
            app::add_timeout3(0.6, move |_| {
                target.set_label(&restore);
                app::redraw();
            });
            return true;
        }
        false
    });
    note
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn note_copy_only_on_left_button() {
        // v1.7：提示行点击复制只对左键生效，避免右键菜单/中键等误触发。
        assert!(is_left_button(app::MouseButton::Left as i32));
        assert!(!is_left_button(app::MouseButton::Right as i32));
        assert!(!is_left_button(app::MouseButton::Middle as i32));
        // 非鼠标事件返回的原始负值不应被当作左键（且不 panic）。
        assert!(!is_left_button(-65256));
    }
}
