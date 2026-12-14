#!/usr/bin/env node
const log = (...args) =>
  process.stdout.write(`${args.map(String).join(' ')}\n`);
const logError = (...args) =>
  process.stderr.write(`${args.map(String).join(' ')}\n`);

/**
 * Rust 函数圈复杂度扫描（不依赖额外工具链，基于轻量词法屏蔽 + 花括号配对）。
 *
 * 复杂度 = 1 + 函数体内 if / for / while / loop / match / && / || 的出现次数。
 * 注释、字符串与字符字面量会被屏蔽，避免误计。严格门禁：任何超过阈值的
 * 函数都会失败，不设存量豁免。
 *
 * 用法：
 *   node scripts/check-rust-complexity.cjs
 * 环境变量：MAX_RUST_COMPLEXITY（默认 20）
 */
const fs = require('fs');
const path = require('path');
const { red, green } = require('./color.cjs');

const ROOT = path.resolve(__dirname, '..');
const CRATES = path.join(ROOT, 'src');
const MAX = Number(process.env.MAX_RUST_COMPLEXITY || 20);

/** 将区间内的内容替换为空格（保留换行），使行号不变。 */
function maskRange(out, from, to) {
  for (let k = from; k < to; k += 1) {
    if (out[k] !== '\n' && out[k] !== '\r') out[k] = ' ';
  }
}

function maskLineComment(src, out, i) {
  if (!src.startsWith('//', i)) return -1;
  let end = src.indexOf('\n', i);
  if (end < 0) end = src.length;
  maskRange(out, i, end);
  return end;
}

function maskBlockComment(src, out, i) {
  if (!src.startsWith('/*', i)) return -1;
  let depth = 1;
  let end = i + 2;
  while (end < src.length && depth > 0) {
    if (src.startsWith('/*', end)) {
      depth += 1;
      end += 2;
    } else if (src.startsWith('*/', end)) {
      depth -= 1;
      end += 2;
    } else end += 1;
  }
  maskRange(out, i, end);
  return end;
}

function maskRawString(src, out, i) {
  const raw = /^(?:b?r(#+)?"|br?"|r")/.exec(src.slice(i));
  if (!raw) return -1;
  const closing = '"' + (raw[1] || '');
  const start = i + raw[0].length;
  const closeAt = src.indexOf(closing, start);
  const end = closeAt < 0 ? src.length : closeAt + closing.length;
  maskRange(out, i, end);
  return end;
}

function maskQuotedString(src, out, i) {
  if (!src.startsWith('"', i) && !src.startsWith('b"', i)) return -1;
  let end = i + (src[i] === 'b' ? 2 : 1);
  while (end < src.length) {
    if (src[end] === '\\') end += 2;
    else if (src[end] === '"') {
      end += 1;
      break;
    } else end += 1;
  }
  maskRange(out, i, end);
  return end;
}

function maskCharLiteral(src, out, i) {
  if (src[i] !== "'") return -1;
  const rest = src.slice(i);
  const literal =
    /^'(\\[\s\S]|[^\\'])'/.exec(rest) || /^'\\u\{[0-9a-fA-F_]+\}'/.exec(rest);
  if (!literal) return -1;
  const end = i + literal[0].length;
  maskRange(out, i, end);
  return end;
}

const MASKERS = [
  maskLineComment,
  maskBlockComment,
  maskRawString,
  maskQuotedString,
  maskCharLiteral,
];

/** 将注释与字面量替换为空格（保留换行），使行号不变。 */
function mask(src) {
  const out = src.split('');
  let i = 0;
  while (i < src.length) {
    const maskedAt = MASKERS.map((fn) => fn(src, out, i)).find(
      (end) => end > 0,
    );
    if (maskedAt !== undefined) {
      i = maskedAt;
      continue;
    }
    i += 1;
  }
  return out.join('');
}

function collect(dir, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['target', 'node_modules', '.git'].includes(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) collect(full, out);
    else if (entry.name.endsWith('.rs')) out.push(full);
  }
  return out;
}

function findBody(text, from) {
  let paren = 0;
  let bracket = 0;
  for (let j = from; j < text.length; j += 1) {
    const c = text[j];
    if (c === '(') paren += 1;
    else if (c === ')') paren -= 1;
    else if (c === '[') bracket += 1;
    else if (c === ']') bracket -= 1;
    else if (paren === 0 && bracket === 0 && c === '{') return j;
    else if (paren === 0 && bracket === 0 && (c === ';' || c === '}'))
      return -1;
  }
  return -1;
}

function findBodyEnd(text, start) {
  let depth = 0;
  for (let j = start; j < text.length; j += 1) {
    if (text[j] === '{') depth += 1;
    else if (text[j] === '}') {
      depth -= 1;
      if (depth === 0) return j + 1;
    }
  }
  return text.length;
}

function violationsOf(file) {
  const src = fs.readFileSync(file, 'utf8');
  const text = mask(src);
  const regex = /\bfn\s+([A-Za-z_]\w*)/g;
  const found = [];
  const ordinals = new Map();
  let match;
  while ((match = regex.exec(text)) !== null) {
    const name = match[1];
    const bodyStart = findBody(text, regex.lastIndex);
    if (bodyStart < 0) continue;
    const bodyEnd = findBodyEnd(text, bodyStart);
    regex.lastIndex = bodyEnd;
    const hits =
      text
        .slice(bodyStart, bodyEnd)
        .match(/\b(?:if|for|while|loop|match)\b|&&|\|\|/g) || [];
    const score = 1 + hits.length;
    if (score <= MAX) continue;

    const ordinal = (ordinals.get(name) || 0) + 1;
    ordinals.set(name, ordinal);
    const rel = path.relative(ROOT, file).replace(/\\/g, '/');
    const line = src.slice(0, match.index).split('\n').length;
    found.push({
      key: `${rel}::${name}#${ordinal}`,
      label: `${rel}:${line} 函数 ${name} 圈复杂度 ${score} > ${MAX}`,
    });
  }
  return found;
}

const violations = collect(CRATES).flatMap(violationsOf);
if (violations.length) {
  logError(red(`发现 ${violations.length} 个高复杂度 Rust 函数：`));
  violations.slice(0, 50).forEach((v) => logError(red(`  ${v.label}`)));
  if (violations.length > 50)
    logError(red(`  ... 其余 ${violations.length - 50} 个省略`));
  process.exit(1);
}
log(green('Rust 复杂度检查通过：0 个超标函数。'));
