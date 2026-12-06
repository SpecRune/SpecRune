#!/usr/bin/env node
// reanchor.mjs —— 规范里 `path:N` / `path:N-M` 行号引用的重锚。
//
//   node reanchor.mjs            只报告：每处引用的旧行号 → 新行号，以及被引行是否还在
//   node reanchor.mjs --write    把偏了的行号写回规范文件（只改那一个 token）
//
// 做法：取 master 版本被引行的内容，到工作区文件里找同一内容；被引行本身被删或被改时标「悬空」，
// 交给人处理——行号重锚只负责「代码没变、只是行号挪了」的情况。

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const write = process.argv.includes('--write');
const argv = process.argv.slice(2);
const base = argv.includes('--base') ? argv[argv.indexOf('--base') + 1] : 'master';
const git = (...a) => execFileSync('git', a, { cwd: root, encoding: 'utf8', maxBuffer: 1 << 28 });

const specFiles = git('ls-files', '.specrune/spec').trim().split('\n').filter((f) => f.endsWith('.md'));
const tracked = new Set(git('ls-files', 'core', 'npm', 'plugins').trim().split('\n'));
const byBasename = new Map();
for (const f of tracked) {
  if (!/\.(go|js|mjs|cjs|ts)$/.test(f)) continue;
  const b = path.basename(f);
  byBasename.set(b, [...(byBasename.get(b) ?? []), f]);
}

const REF = /([\w./@-]+\.(?:go|js|mjs|cjs|ts)):([0-9]+)(?:[-–/]([0-9]+))?/g;
const oldCache = new Map();
const newCache = new Map();
const hunks = new Map();
const oldLines = (p) => {
  if (!oldCache.has(p)) oldCache.set(p, git('show', `${base}:${p}`).replace(/\r\n/g, '\n').split('\n'));
  return oldCache.get(p);
};
const newLines = (p) => {
  if (!newCache.has(p)) newCache.set(p, readFileSync(path.join(root, p), 'utf8').replace(/\r\n/g, '\n').split('\n'));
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
// 旧行 → 新行：按 hunk 的净增减逐段累加；落在删除段里的行得 null。
// 纯插入 hunk（b = 0）在 git 的记法里是「插在旧第 a 行之后」。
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
function resolve(spec, token) {
  if (tracked.has(token)) return token;
  const cands = byBasename.get(path.basename(token)) ?? [];
  if (token.includes('/')) {
    // 带目录的短路径（ui/prompt.go、cli/context.go）：按结尾匹配
    const hit = cands.filter((c) => c.endsWith('/' + token));
    if (hit.length >= 1) return hit[0];
  }
  if (cands.length === 1) return cands[0];
  // 短名有歧义：看规范文件里有没有同一目录下的完整路径，取目录一致的那个
  const text = readFileSync(path.join(root, spec), 'utf8');
  const dirs = [...text.matchAll(/([\w./-]+)\/[\w.-]+\.(?:go|js|mjs|cjs|ts)/g)].map((m) => m[1]);
  for (const d of dirs) {
    const hit = cands.find((c) => c.startsWith(d + '/'));
    if (hit) return hit;
  }
  return cands[0] ?? null;
}

const rows = [];
for (const spec of specFiles) {
  const text = readFileSync(path.join(root, spec), 'utf8');
  const lines = text.split('\n');
  lines.forEach((line, i) => {
    for (const m of line.matchAll(REF)) {
      const [whole, token, s, e] = m;
      const p = resolve(spec, token);
      if (!p) continue;
      const a = +s, b = e ? +e : +s;
      if (a < 1 || b > oldLines(p).length || a > b) continue;
      const olds = oldLines(p).slice(a - 1, b);
      const news = newLines(p);
      const found = olds.map((l, k) => {
        const guess = oldToNew(p, a + k);
        // 映射到的那一行内容逐字相同才算数（缩进也比较：`}`、`return out` 这类行全文件到处都是，靠内容搜会认错）
        if (guess !== null && news[guess - 1] === l) return guess;
        const key = l.trim();
        if (key === '') return null; // 空行只能靠映射
        const idx = [];
        news.forEach((x, j) => { if (x.trim() === key) idx.push(j + 1); });
        return idx.length === 1 ? idx[0] : null;
      });
      const na = found[0], nb = found[found.length - 1];
      const contiguous = found.every((x, k) => x !== null && (k === 0 || x === found[k - 1] + 1));
      const status = na === null ? '悬空（被引行已被删或改写）' : contiguous && na === a && nb === b ? '未变' : contiguous ? '偏移' : '断开（被引行不再相邻）';
      rows.push({ spec, line: i + 1, whole, p, a, b, na, nb, status, olds });
    }
  });
}

const pad = (s, n) => String(s).padEnd(n);
let out = `规范行号引用 ${rows.length} 处（基线 ${base} → 工作区）\n\n`;
for (const r of rows) {
  out += `${pad(r.spec + ':' + r.line, 52)} ${pad(r.whole, 30)} ${pad(r.p, 36)} → ${r.na === null ? '?' : r.nb === r.na || r.na === null ? String(r.na) : `${r.na}-${r.nb}`}  ${r.status}\n`;
  if (r.status.startsWith('悬空') || r.status.startsWith('断开')) out += `    旧内容：${r.olds.map((l) => l.trim()).join(' ⏎ ').slice(0, 200)}\n`;
}

if (write) {
  const changed = new Map();
  for (const r of rows) {
    if (!r.status.startsWith('偏移')) continue;
    const list = changed.get(r.spec) ?? [];
    list.push(r);
    changed.set(r.spec, list);
  }
  for (const [spec, list] of changed) {
    let text = readFileSync(path.join(root, spec), 'utf8');
    for (const r of list) {
      const from = r.whole;
      const to = `${r.whole.slice(0, r.whole.lastIndexOf(':'))}:${r.na === r.nb ? r.na : `${r.na}-${r.nb}`}`;
      // 只替换规范里这一行上的那一个 token
      const lines = text.split('\n');
      lines[r.line - 1] = lines[r.line - 1].replace(from, to);
      text = lines.join('\n');
    }
    writeFileSync(path.join(root, spec), text);
    out += `已写回 ${spec}（${list.length} 处）\n`;
  }
}
writeFileSync(path.join(here, 'reanchor.log'), out);
console.log(out);
