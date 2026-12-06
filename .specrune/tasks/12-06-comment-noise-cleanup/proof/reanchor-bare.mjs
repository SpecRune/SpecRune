#!/usr/bin/env node
// reanchor-bare.mjs —— 规范里「同一行先出现文件名、后面用 `:N` 裸行号」这类引用的重锚报告。
//
//   node reanchor-bare.mjs            只报告
//   node reanchor-bare.mjs --write    把偏了的裸行号写回（只改 `:N` 这一个 token）
//
// reanchor.mjs 只认 `path.go:N` 连写；规范里还有大量「见 `foo.go` 的 `:123`」写法。
// 这里对每个含代码文件名的规范行，取该行里其后出现的所有 `:N` / `:N-M` 裸引用，按该文件重算。
// 一行里出现多个不同文件时无法判定归属，标「歧义」交给人。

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
const changed = new Set(git('diff', '--name-only', base, '--', 'core', 'npm', 'plugins').trim().split('\n'));

const NAME = /(?<![\w./@-])([\w./@-]+\.(?:go|js|mjs|cjs|ts))(?![\w.-]*[/\\])/g;
const BARE = /`:(\d+)(?:[-–/](\d+))?`/g;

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
    const hit = cands.filter((c) => c.endsWith('/' + token));
    if (hit.length >= 1) return hit[0];
  }
  if (cands.length === 1) return cands[0];
  const text = readFileSync(path.join(root, spec), 'utf8');
  const dirs = [...text.matchAll(/([\w./-]+)\/[\w.-]+\.(?:go|js|mjs|cjs|ts)/g)].map((m) => m[1]);
  for (const d of dirs) {
    const hit = cands.find((c) => c.startsWith(d + '/'));
    if (hit) return hit;
  }
  return cands[0] ?? null;
}

const rows = [];
const ambiguous = [];
for (const spec of specFiles) {
  const text = readFileSync(path.join(root, spec), 'utf8');
  const lines = text.split('\n');
  lines.forEach((line, i) => {
    if (!line.includes('`:') || !/\.(go|js|mjs|cjs|ts)\b/.test(line)) return;
    const names = [...line.matchAll(NAME)].filter((m) => byBasename.has(path.basename(m[1])));
    if (!names.length) return;
    const pAt = (idx) => {
      // 裸行号属于它前面最近的那个文件名
      let owner = null;
      for (const m of names) {
        if (m.index < idx) owner = m[1];
      }
      return owner ? { token: owner, p: resolve(spec, owner) } : {};
    };
    for (const m of line.matchAll(BARE)) {
      const { token, p } = pAt(m.index);
      if (!p) continue;
      const a = +m[1], b = m[2] ? +m[2] : a;
      if (a < 1 || b > oldLines(p).length || a > b) continue;
      const olds = oldLines(p).slice(a - 1, b);
      const news = newLines(p);
      const found = olds.map((l, k) => {
        const guess = oldToNew(p, a + k);
        if (guess !== null && news[guess - 1] === l) return guess;
        const key = l.trim();
        if (key === '') return null;
        const idx = [];
        news.forEach((x, j) => { if (x.trim() === key) idx.push(j + 1); });
        return idx.length === 1 ? idx[0] : null;
      });
      const na = found[0], nb = found[found.length - 1];
      const contiguous = found.every((x, k) => x !== null && (k === 0 || x === found[k - 1] + 1));
      const status = na === null ? '悬空（被引行已被删或改写）' : contiguous && na === a && nb === b ? '未变' : contiguous ? '偏移' : '断开（被引行不再相邻）';
      rows.push({ spec, line: i + 1, whole: m[0], token, p, a, b, na, nb, status, olds, touched: changed.has(p) });
    }
  });
}

const pad = (s, n) => String(s.padEnd(n));
const shown = rows.filter((r) => r.touched);
let out = `规范裸行号引用 ${rows.length} 处，其中被引文件本轮有改动的 ${shown.length} 处（其余未变，不列）\n`;
out += `歧义行（同一行出现多个代码文件名）${ambiguous.length} 处，需人工看\n\n`;
for (const r of shown) {
  out += `${pad(r.spec + ':' + r.line, 50)} ${pad(r.whole, 12)} ${pad(r.token, 34)} → ${r.na === null ? '?' : r.nb === r.na ? String(r.na) : `${r.na}-${r.nb}`}  ${r.status}\n`;
  if (!r.status.startsWith('未变')) out += `    旧[${r.p}:${r.a}]: ${r.olds.map((l) => l.trim()).join(' ⏎ ').slice(0, 160)}\n` + (r.na === null ? '' : `    新[${r.na}]: ${newLines(r.p).slice(r.na - 1, r.nb).map((l) => l.trim()).join(' ⏎ ').slice(0, 160)}\n`);
}
if (ambiguous.length) {
  out += `\n歧义行：\n`;
  for (const x of ambiguous) out += `${pad(x.spec + ':' + x.line, 50)} ${x.names.join(' | ')}\n    ${x.text}\n`;
}

if (write) {
  const bySpec = new Map();
  for (const r of rows) {
    if (!r.status.startsWith('偏移') || !r.touched) continue;
    bySpec.set(r.spec, [...(bySpec.get(r.spec) ?? []), r]);
  }
  for (const [spec, list] of bySpec) {
    const lines = readFileSync(path.join(root, spec), 'utf8').split('\n');
    for (const r of list) {
      const to = '`:' + (r.na === r.nb ? r.na : `${r.na}-${r.nb}`) + '`';
      lines[r.line - 1] = lines[r.line - 1].replace(r.whole, to);
    }
    writeFileSync(path.join(root, spec), lines.join('\n'));
    out += `已写回 ${spec}（${list.length} 处）\n`;
  }
}
writeFileSync(path.join(here, 'reanchor-bare.log'), out);
console.log(out);
