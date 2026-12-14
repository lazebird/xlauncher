//! 按钮图标（UI 规范 v1.5）：与 Go/Fyne 内置主题图标语义一一对应。
//!
//! SVG 路径取自 Fyne 2.7 的主题资源（播放 / 停止 / 重播 / 右箭头 / 主页 /
//! 文件夹 / 关闭），颜色改为深色以适配 FLTK 的浅色标准按钮；不引入外部资源。

use fltk::image::SvgImage;

const SVG_PREFIX: &str = r##"<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24"><path fill="#2f2f2f" d=""##;
const SVG_SUFFIX: &str = "\"/></svg>";

fn svg_data(path: &str) -> String {
    format!("{SVG_PREFIX}{path}{SVG_SUFFIX}")
}

fn icon(path: &str) -> Option<SvgImage> {
    SvgImage::from_data(&svg_data(path)).ok()
}

pub(crate) fn start() -> Option<SvgImage> {
    icon("M8 5v14l11-7z")
}

pub(crate) fn stop() -> Option<SvgImage> {
    icon("M6 6h12v12H6V6z")
}

pub(crate) fn restart() -> Option<SvgImage> {
    icon("M12 5V1L7 6l5 5V7c3.31 0 6 2.69 6 6s-2.69 6-6 6-6-2.69-6-6H4c0 4.42 3.58 8 8 8s8-3.58 8-8-3.58-8-8-8z")
}

pub(crate) fn open() -> Option<SvgImage> {
    icon("M12 4l-1.41 1.41L16.17 11H4v2h12.17l-5.58 5.59L12 20l8-8z")
}

pub(crate) fn home() -> Option<SvgImage> {
    icon("M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8z")
}

pub(crate) fn logs() -> Option<SvgImage> {
    icon("M19,20H4C2.89,20 2,19.1 2,18V6C2,4.89 2.89,4 4,4H10L12,6H19A2,2 0 0,1 21,8H21L4,8V18L6.14,10H23.21L20.93,18.5C20.7,19.37 19.92,20 19,20Z")
}

pub(crate) fn quit() -> Option<SvgImage> {
    icon("M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn icon_svg_is_well_formed() {
        let svg = svg_data("M8 5v14l11-7z");
        assert!(svg.starts_with("<svg "));
        assert!(svg.contains("viewBox=\"0 0 24 24\""));
        assert!(svg.contains("fill=\"#2f2f2f\""));
        assert!(svg.contains("M8 5v14l11-7z"));
        assert!(svg.ends_with("</svg>"));
    }

    #[test]
    fn all_button_icons_have_distinct_paths() {
        // 语义一一对应，七个按钮不得共用同一图标。
        let paths = [
            "M8 5v14l11-7z",
            "M6 6h12v12H6V6z",
            "M12 5V1L7 6l5 5V7c3.31 0 6 2.69 6 6s-2.69 6-6 6-6-2.69-6-6H4c0 4.42 3.58 8 8 8s8-3.58 8-8-3.58-8-8-8z",
            "M12 4l-1.41 1.41L16.17 11H4v2h12.17l-5.58 5.59L12 20l8-8z",
            "M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8z",
            "M19,20H4C2.89,20 2,19.1 2,18V6C2,4.89 2.89,4 4,4H10L12,6H19A2,2 0 0,1 21,8H21L4,8V18L6.14,10H23.21L20.93,18.5C20.7,19.37 19.92,20 19,20Z",
            "M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z",
        ];
        let mut unique = std::collections::BTreeSet::new();
        for path in paths {
            assert!(unique.insert(path), "重复图标路径: {path}");
        }
        assert_eq!(unique.len(), 7);
    }
}
