#!/usr/bin/env node
/**
 * 统一终端配色：告警橙色、错误红色、通过绿色、步骤标题青色。
 *
 * 尊重 NO_COLOR / FORCE_COLOR 与 TTY 检测：
 * - NO_COLOR 非空 或 FORCE_COLOR=0 -> 关闭颜色（CI / 日志重定向）。
 * - FORCE_COLOR=1 -> 强制开启颜色（非 TTY 场景也可预览）。
 * - 其余情况仅在 stdout 或 stderr 是 TTY 时开启。
 */

const enabled =
  !process.env.NO_COLOR &&
  process.env.FORCE_COLOR !== '0' &&
  (process.env.FORCE_COLOR === '1' ||
    Boolean(process.stdout.isTTY) ||
    Boolean(process.stderr.isTTY));

// 橙色使用 24-bit 真彩 #ff8c00，兼顾浅色/深色终端的可读性。
const wrap = (code) => (text) =>
  enabled ? `${code}${String(text)}\x1b[0m` : String(text);

const color = {
  red: wrap('\x1b[31m'),
  green: wrap('\x1b[32m'),
  orange: wrap('\x1b[38;2;255;140;0m'),
  cyan: wrap('\x1b[36m'),
  bold: wrap('\x1b[1m'),
  dim: wrap('\x1b[2m'),
};

module.exports = { ...color, enabled };
