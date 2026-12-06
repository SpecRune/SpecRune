#!/usr/bin/env node
// codecites-write.mjs —— 代码注释里引用别的代码行号的指针，按「被引行内容不变」重算并写回。
//
//   node codecites-shift.mjs --base <ref>  只报告：每处指针 基线提交 → 工作区（含悬空的）
//   node codecites-shift.mjs --base <ref> --write    把偏了的数字写回注释（只改数字）
//
// 输入清单由 `codecites.mjs --base <ref>` 生成（`from:line<TAB>target:a[-b]`），默认 codecites-prev.txt。
// 目标文件先按「与引用方同目录」解析，解析不到再按全仓库唯一文件名。
// 被引行本身被删（映射得 null）时标「悬空」交给人；引用方那一行注释若已被本轮清理改写或删除，也只报告。

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const write = process.argv.includes('--write');
const argv = process.argv.slice(2);
const base = argv.includes('--base') ? argv[argv.indexOf('--base') + 1] : 'master';
const listName = argv.includes('--list') ? argv[argv.indexOf('--list') + 1] : (base === 'master' ? 'codecites-master.txt' : 'codecites-prev.txt');
const git = (...a) => execFileSync('git', a, { cwd: root, encoding: 'utf8', maxBuffer: 1 << 28 });

const tracked = new Set(git('ls-files', 'core', 'npm', 'plugins').trim().split('\n'));
const byBasename = new Map();
for (const f of tracked) {
  if (!/\.(go|js|mjs|cjs|ts)$/.test(f)) continue;
  const b = path.basename(f);
  byBasename.set(b, [...(byBasename.get(b) ?? []), f]);
}
function resolveTarget(token, from) {
  if (tracked.has(token)) return token;
  const dir = path.dirname(from);
  const same = (byBasename.get(path.basename(token)) ?? []).filter((c) => path.dirname(c) === dir);
  if (same.length === 1) return same[0];
  const cands = byBasename.get(path.basename(token)) ?? [];
  return cands.length === 1 ? cands[0] : cands.find((c) => c.endsWith('/' + token)) ?? null;
}

const oldCache = new Map();
const newCache = new Map();
const hunks = new Map();
const norm = (s) => s.replace(/\r\n/g, '\n');
const oldLines = (p) => {
  if (!oldCache.has(p)) oldCache.set(p, norm(git('show', `${base}:${p}`)).split('\n'));
  return oldCache.get(p);
};
const newLines = (p) => {
  if (!newCache.has(p)) newCache.set(p, norm(readFileSync(path.join(root, p), 'utf8')).split('\n'));
  return newCache.get(p);
};
const getHunks = (p) => {
  if (hunks.has(p)) return hunks.get(p);
  const out = git('diff', '-U0', '--no-color', base, '--', p);
  const hs = [];
  for (const m of out.matchAll(/^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/gm)) {
    hs.push({ a: +m[1], b: m[2] === undefined ? 1 : +m[2], c: +m[3], d: m[4] === undefined ? 1 : +m[4] });
  }
  hunks.set(p, hs);
  return hs;
};
function oldToNew(p, old) {
  let delta = 0;
  for (const h of getHunks(p)) {
    if (h.b === 0) {
      if (old > h.a) delta += h.d;
      continue;
    }
    if (old < h.a) return old + delta;
    if (old <= h.a + h.b - 1) {
      if (h.d === 0) return null;
      return Math.min(h.c + h.d - 1, h.c + (old - h.a));
    }
    delta += h.d - h.b;
  }
  return old + delta;
}

const rows = [];
for (const raw of readFileSync(path.join(here, listName), 'utf8').replace(/\r\n/g, '\n').split('\n')) {
  if (!raw.trim()) continue;
  const [fromPart, ref] = raw.split('\t');
  const [from, lineStr] = fromPart.split(':');
  const line = +lineStr;
  const [token, nums] = ref.split(':');
  const [aStr, bStr] = nums.split('-');
  const a = +aStr, b = bStr ? +bStr : a;
  const target = resolveTarget(token, from);
  if (!target) {
    rows.push({ from, line, ref, status: '目标文件解析不到' });
    continue;
  }
  let na = oldToNew(target, a);
  let nb = null;
  for (let m = b; m >= a && nb === null; m--) nb = oldToNew(target, m);
  if (a === b) nb = na;
  const olds = oldLines(target).slice(a - 1, b);
  if (na === null) {
    rows.push({ from, line, ref, target, status: '悬空（被引行已被删）', olds });
    continue;
  }
  // 被引行内容变了（不是纯粹挪位）：也交给人
  const news = newLines(target);
  const same = news[na - 1] === olds[0] && news[nb - 1] === olds[olds.length - 1];
  const newRef = `${token}:${na === nb ? na : `${na}-${nb}`}`;
  rows.push({ from, line, ref, target, na, nb, newRef, status: na === a && nb === b ? '未变' : same ? '偏移' : '偏移？（被引行首尾内容不同）', olds });
}

let out = `代码注释里的行号指针 ${rows.length} 处（基线 ${base} → 工作区）\n\n`;
for (const r of rows) {
  out += `${(r.from + ':' + r.line).padEnd(62)} ${r.ref.padEnd(18)} ${(r.target ?? '?').padEnd(44)} → ${r.newRef ?? '?'}  ${r.status}\n`;
  if (r.olds && r.status.startsWith('悬空') || (r.status && r.status.startsWith('偏移？'))) out += `    旧内容：${r.olds.map((l) => l.trim()).join(' ⏎ ').slice(0, 180)}\n`;
}

if (write) {
  const touched = new Map();
  let n = 0;
  for (const r of rows) {
    if (r.status !== '偏移') continue;
    const lines = touched.get(r.from) ?? newLines(r.from);
    const oldText = oldLines(r.from)[r.line - 1];
    const key = oldText.trim();
    let idx = lines.findIndex((l) => l.trim() === key);
    if (idx < 0) {
      // 引用方那行注释被本轮改写过：在原位置附近找含同一 token 的行
      const guess = oldToNew(r.from, r.line);
      const cands = [];
      lines.forEach((l, i) => { if (l.includes(r.ref)) cands.push(i); });
      idx = cands.length === 1 ? cands[0] : cands.find((i) => guess !== null && Math.abs(i + 1 - guess) <= 3) ?? -1;
    }
    if (idx < 0 || !lines[idx].includes(r.ref)) {
      out += `× ${r.from}:${r.line} 找不到含 ${r.ref} 的注释行，跳过\n`;
      continue;
    }
    lines[idx] = lines[idx].replace(r.ref, r.newRef);
    touched.set(r.from, lines);
    n++;
  }
  for (const [f, lines] of touched) writeFileSync(path.join(root, f), lines.join('\n'));
  out += `\n已写回 ${n} 处，涉及 ${touched.size} 个文件\n`;
}
writeFileSync(path.join(here, listName.replace('.txt', '') + '-shift.log'), out);
console.log(out);
