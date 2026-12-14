//! view 模块的单元测试（颜色映射、贴底布局、刷新去重）。

use super::*;

#[test]
fn tone_colors_are_distinct_for_states() {
    assert_ne!(tone_color(tone::OK), tone_color(tone::FAIL));
    assert_ne!(tone_color(tone::WARN), tone_color(tone::IDLE));
}

#[test]
fn status_text_uses_high_contrast_tone_colors() {
    // v1.5：状态文本按色调键着色，使用高对比深色（与圆点标准色是两套映射）。
    assert_eq!(tone_text_color(tone::OK), Color::from_rgb(27, 94, 32));
    assert_eq!(tone_text_color(tone::WARN), Color::from_rgb(230, 81, 0));
    assert_eq!(tone_text_color(tone::FAIL), Color::from_rgb(176, 0, 32));
    assert_eq!(tone_text_color(tone::IDLE), Color::from_rgb(97, 97, 97));
    assert_ne!(tone_text_color(tone::OK), tone_color(tone::OK));
    assert_ne!(tone_text_color(tone::WARN), tone_color(tone::WARN));
}

#[test]
fn dot_and_text_color_maps_are_distinct_per_tone() {
    // v1.5：两套映射各自在色调间可区分，且均由测试断言。
    let tones = [tone::OK, tone::WARN, tone::FAIL, tone::IDLE];
    for (i, a) in tones.iter().enumerate() {
        for b in tones.iter().skip(i + 1) {
            assert_ne!(tone_color(a), tone_color(b));
            assert_ne!(tone_text_color(a), tone_text_color(b));
        }
    }
}

#[test]
fn bottom_sections_are_anchored_to_window_bottom() {
    // v1.5：提示行贴窗口底，全局栏紧随其上，补充信息再其上，程序区吃剩余空间。
    let both = bottom_layout(true, true);
    assert_eq!(both.note_y + NOTE_H, CONTENT_BOTTOM);
    assert_eq!(both.bar_y + BAR_H + SECTION_GAP + NOTE_H, CONTENT_BOTTOM);
    assert_eq!(both.info_y + INFO_H + SECTION_GAP, both.bar_y);
    assert_eq!(CONTENT_TOP + both.program_h + SECTION_GAP, both.info_y);

    // 空内容不占位：无 info / note 时全局栏直接贴底，程序区获得更多高度。
    let none = bottom_layout(false, false);
    assert_eq!(none.bar_y + BAR_H, CONTENT_BOTTOM);
    assert_eq!(CONTENT_TOP + none.program_h + SECTION_GAP, none.bar_y);
    assert!(none.program_h > both.program_h);

    let note_only = bottom_layout(false, true);
    assert_eq!(note_only.note_y + NOTE_H, CONTENT_BOTTOM);
    assert_eq!(
        CONTENT_TOP + note_only.program_h + SECTION_GAP,
        note_only.bar_y
    );

    let info_only = bottom_layout(true, false);
    assert_eq!(info_only.bar_y + BAR_H, CONTENT_BOTTOM);
    assert_eq!(
        CONTENT_TOP + info_only.program_h + SECTION_GAP,
        info_only.info_y
    );
}

#[test]
fn button_group_spacer_keeps_visible_buttons_right_aligned() {
    // 隐藏按钮不占位；前置 spacer 吸收剩余宽度，使可见按钮始终贴按钮组右边缘。
    for visible in 0..=3 {
        let (show, width) = button_group_spacer(visible);
        assert!(show, "visible={visible} 应显示 spacer");
        assert_eq!(
            width + i32::try_from(visible).unwrap() * (BUTTON_W + BUTTON_GAP),
            BUTTON_GROUP_W,
            "visible={visible} 时 spacer + 按钮 + 间距应恰好占满按钮组"
        );
    }
    // 四按钮全显示时无需 spacer，本身已占满。
    assert_eq!(button_group_spacer(4), (false, 0));
    assert_eq!(button_group_spacer(9), (false, 0));
}

#[test]
fn unchanged_text_is_not_rewritten() {
    assert!(!text_changed("运行中", "运行中"));
    assert!(text_changed("运行中", "失败"));
    assert!(!text_changed("", ""));
}

#[test]
fn global_buttons_follow_address_presence() {
    // v1.2：启用态由内容决定——空则禁用，非空则启用（且每次刷新可重新判定）。
    assert!(!home_enabled(""));
    assert!(home_enabled("http://127.0.0.1:4040"));
    assert!(!logs_enabled(std::ffi::OsStr::new("")));
    assert!(logs_enabled(std::ffi::OsStr::new("data")));
}

#[test]
fn tracked_input_only_writes_on_change() {
    // v1.4：文本框只在内容变化时写回，避免清除用户的选中/复制内容。
    let mut previous = String::from("运行中");
    let mut changed = false;
    let next = "运行中";
    if text_changed(&previous, next) {
        previous.clear();
        previous.push_str(next);
        changed = true;
    }
    assert!(!changed);
    let next = "失败";
    if text_changed(&previous, next) {
        previous.clear();
        previous.push_str(next);
        changed = true;
    }
    assert!(changed);
    assert_eq!(previous, "失败");
}
