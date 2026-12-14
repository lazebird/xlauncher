#!/usr/bin/env node
/*
 * 代码规模门禁：单文件行数上限检查（Rust）。
 *
 * 与「函数圈复杂度」门禁互补：圈复杂度只看单个函数的分支数，无法阻止把多个
 * 函数堆进同一文件；本门禁直接约束文件行数，补齐质量体系里缺失的一维。
 *
 * 严格门禁：任何超过 MAX_FILE_LINES 的文件都会失败，不设存量豁免。
 *
 * 用法：node scripts/check-file-size.cjs
 * 环境变量 MAX_FILE_LINES 覆盖阈值（默认 800）。
 */
const fs = require('node:fs');
const path = require('node:path');
const { red, green } = require('./color.cjs');

const ROOT = path.resolve(__dirname, '..');
const MAX_LINES = Number(process.env.MAX_FILE_LINES || 800);

const SKIP_DIRS = new Set([
  'node_modules',
  '.next',
  'coverage',
  '.git',
  'target',
  '.cargo-vendor',
  'dist',
  'build',
]);

const JS_EXTS = ['.ts', '.tsx', '.js', '.jsx', '.mjs', '.cjs'];
const ROOTS = [
  { dir: 'src', exts: ['.rs'] },
];

function collect(dir, exts, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) collect(full, exts, out);
    else if (exts.includes(path.extname(entry.name))) out.push(full);
  }
  return out;
}

/** 精确统计行数：换行符数 + 末行无换行时的 1。 */
function countLines(file) {
  const buf = fs.readFileSync(file);
  let lines = 0;
  for (const byte of buf) if (byte === 0x0a) lines += 1;
  if (buf.length > 0 && buf[buf.length - 1] !== 0x0a) lines += 1;
  return lines;
}

function relative(file) {
  return path.relative(ROOT, file).split(path.sep).join('/');
}

/**
 * 纯判定逻辑（导出供测试）：比对 current 与旧的基线快照。
 * 严格门禁主流程不再使用它，但保留供历史单元测试验证统计行为。
 */
function evaluateSizes(current, baselineFiles) {
  const entries =
    current instanceof Map ? current : new Map(Object.entries(current));
  const prior =
    baselineFiles instanceof Map
      ? baselineFiles
      : new Map(Object.entries(baselineFiles || {}));
  const fresh = [];
  const grown = [];
  const shrunk = [];
  for (const [file, lines] of entries) {
    const before = prior.get(file);
    if (before === undefined) fresh.push({ file, lines });
    else if (lines > before) grown.push({ file, from: before, to: lines });
    else if (lines < before) shrunk.push({ file, from: before, to: lines });
  }
  const removed = [...prior.keys()].filter((file) => !entries.has(file));
  return {
    fresh,
    grown,
    shrunk,
    removed,
    ok: fresh.length === 0 && grown.length === 0,
  };
}

function collectOversized() {
  const current = new Map();
  for (const { dir, exts } of ROOTS) {
    for (const file of collect(path.join(ROOT, dir), exts)) {
      const lines = countLines(file);
      if (lines > MAX_LINES) current.set(relative(file), lines);
    }
  }
  return new Map(
    [...current].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])),
  );
}

function main() {
  const current = collectOversized();
  if (current.size) {
    process.stderr.write(
      red(`发现 ${current.size} 个超大文件（>${MAX_LINES} 行）：\n`),
    );
    for (const [file, lines] of current) {
      process.stderr.write(red(`  ${file}: ${lines} 行\n`));
    }
    process.stderr.write(red('处理建议：拆分文件，不存在存量豁免。\n'));
    return 1;
  }
  process.stdout.write(
    green(`规模检查通过：0 个超大文件（单文件 <= ${MAX_LINES} 行）。\n`),
  );
  return 0;
}

if (require.main === module) {
  process.exitCode = main();
}

module.exports = {
  MAX_LINES,
  ROOT,
  collectOversized,
  countLines,
  evaluateSizes,
};
