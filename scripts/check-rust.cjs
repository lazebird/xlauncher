#!/usr/bin/env node
const logError = (...args) =>
  process.stderr.write(`${args.map(String).join(' ')}\n`);

/**
 * Rust 质量门禁：cargo clippy（含 rustc unused/dead_code 与 clippy::pedantic）。
 *
 * 严格门禁：任何 clippy / unused / dead_code 告警都会失败，不设存量豁免。
 * 仅检查本仓库 src/ 下的代码；跨仓库依赖（如 fltk）的告警被过滤。
 *
 * 用法：
 *   node scripts/check-rust.cjs   # 检查
 * 环境变量：
 *   RUST_CLIPPY_ARGS  附加 clippy 参数（JSON 数组字符串，如 '["-A","clippy::doc_markdown"]'）
 *   LINT_TIMEOUT      单条命令超时秒数（默认 600）
 */
const fs = require('fs');
const path = require('path');
const { spawnSync } = require('child_process');
const { red } = require('./color.cjs');

const ROOT = path.resolve(__dirname, '..');
const CARGO_DIR = ROOT;
// 通过 String.fromCharCode 构造 ESC，避免在正则字面量中出现控制字符（no-control-regex）。
const ESC = String.fromCharCode(27);
const ansiEscape = new RegExp(`${ESC}\\[[0-9;]*m`, 'g');

function resolveCargo() {
  if (process.platform === 'win32') return 'cargo';
  const fallback = path.join(process.env.HOME || '', '.cargo', 'bin', 'cargo');
  if (fs.existsSync(fallback)) return fallback;
  return 'cargo';
}

function extraArgs() {
  const raw = process.env.RUST_CLIPPY_ARGS;
  if (!raw) return [];
  const parsed = JSON.parse(raw);
  if (!Array.isArray(parsed) || !parsed.every((x) => typeof x === 'string')) {
    throw new Error('RUST_CLIPPY_ARGS 必须是 JSON 数组字符串');
  }
  return parsed;
}

const timeoutMs = Number(process.env.LINT_TIMEOUT || 600) * 1000;
const args = [
  'clippy',
  '--workspace',
  '--all-targets',
  '--offline',
  '--message-format=json',
  '--',
  '-W',
  'clippy::pedantic',
  ...extraArgs(),
];

const result = spawnSync(resolveCargo(), args, {
  cwd: CARGO_DIR,
  encoding: 'utf8',
  maxBuffer: 64 * 1024 * 1024,
  timeout: timeoutMs,
  env: { ...process.env, CARGO_TERM_COLOR: 'never' },
});

const stdout = result.stdout || '';
const stderr = result.stderr || '';
const diagnostics = [];
const errors = [];

for (const line of stdout.split('\n')) {
  if (!line.trim()) continue;
  let entry;
  try {
    entry = JSON.parse(line);
  } catch {
    continue;
  }
  if (entry.reason !== 'compiler-message' || !entry.message) continue;
  const msg = entry.message;
  if (msg.level !== 'warning' && msg.level !== 'error') continue;

  const ownSpan = (msg.spans || []).find((s) => {
    const absolute = path.resolve(CARGO_DIR, s.file_name);
    return path
      .relative(ROOT, absolute)
      .replace(/\\/g, '/')
      .startsWith('src/');
  });
  if (!ownSpan) continue;

  const file = path
    .relative(ROOT, path.resolve(CARGO_DIR, ownSpan.file_name))
    .replace(/\\/g, '/');
  const lineNo = ownSpan.line_start || 0;
  const code = msg.code?.code || '(no code)';
  const text = String(msg.message || '').replace(ansiEscape, '');
  const item = {
    key: `${code}|${file}|${text}`,
    file,
    line: lineNo,
    code,
    text,
  };

  if (msg.level === 'error' || !msg.code) errors.push(item);
  else if (!diagnostics.some((d) => d.key === item.key)) diagnostics.push(item);
}

if (result.error || result.status !== 0) {
  logError(red(`cargo clippy 执行失败（status=${result.status}）：`));
  if (result.error) logError(red(`  ${result.error.message}`));
  if (stderr.trim())
    logError(red(stderr.trim().split('\n').slice(-30).join('\n')));
  errors
    .slice(0, 20)
    .forEach((e) =>
      logError(red(`  ${e.file}:${e.line} [${e.code}] ${e.text}`)),
    );
  process.exit(1);
}

if (errors.length) {
  logError(red(`cargo clippy 发现 ${errors.length} 条编译错误 / 无代码诊断：`));
  errors
    .slice(0, 30)
    .forEach((e) =>
      logError(red(`  ${e.file}:${e.line} [${e.code}] ${e.text}`)),
    );
  process.exit(1);
}

if (diagnostics.length) {
  logError(
    red(
      `发现 ${diagnostics.length} 条 Rust 告警（clippy / unused / dead_code）：`,
    ),
  );
  diagnostics
    .slice(0, 50)
    .forEach((d) =>
      logError(red(`  ${d.file}:${d.line} [${d.code}] ${d.text}`)),
    );
  if (diagnostics.length > 50)
    logError(red(`  ... 其余 ${diagnostics.length - 50} 条省略`));
  process.exit(1);
}
process.stdout.write('Rust clippy 检查通过：0 条告警。\n');
