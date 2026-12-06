#!/usr/bin/env node
// codecites-audit.mjs —— 把代码注释里的行号指针连同「被引的那几行到底是什么」并排打出来，
// 供人逐条核对：数字平移对了不等于指对了，master 上本来就指错的指针平移后还是错的。
//
//   node codecites-audit.mjs            全部
//   node codecites-audit.mjs 12 18      只看第 12、18 条

import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const git = (...a) => execFileSync('git', [...a], { cwd: root, encoding: 'utf8', maxBuffer: 1 << 28 });
const tracked = new Set(git('ls-files', 'core', 'npm', 'plugins').trim().split('\n'));
const byBasename = new Map();
for (const f of tracked) {
  if (!/\.(go|js|mjs|cjs|ts)$/.test(f)) continue;
  byBasename.set(path.basename(f), [...(byBasename.get(path.basename(f)) ?? []), f]);
}
function resolveTarget(token, from) {
  if (tracked.has(token)) return token;
  const dir = path.dirname(from);
  const same = (byBasename.get(path.basename(token)) ?? []).filter((c) => path.dirname(c) === dir);
  if (same.length === 1) return same[0];
  const cands = byBasename.get(path.basename(token)) ?? [];
  return cands.length === 1 ? cands[0] : cands.find((c) => c.endsWith('/' + token)) ?? null;
}
const hunks = new Map();
const getHunks = (p) => {
  if (hunks.has(p)) return hunks.get(p);
  const out = git('diff', '-U0', '--no-color', 'master', '--no-color', '--', p);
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
const lines = (p) => readFileSync(path.join(root, p), 'utf8').replace(/\r\n/g, '\n').split('\n');
const show = (ls, n) => (n === null || n < 1 || n > ls.length) ? '〈已删〉' : `${n}: ${ls[n - 1].trim()}`;
const isComment = (s) => /^\s*(\/\/|#|\*|\/\*)/.test(s);

const want = new Set(process.argv.slice(2).filter((a) => /^\d+$/.test(a)));
const base = readFileSync(path.join(here, 'codecites-master.txt'), 'utf8').replace(/\r\n/g, '\n').trim().split('\n');
base.forEach((row, i) => {
  const n = i + 1;
  if (want.size && !want.has(String(n))) return;
  const tab = row.indexOf('\t');
  const [from, oldLine] = row.slice(0, tab).split(':');
  const [target, range] = row.slice(tab + 1).split(':');
  const fl = lines(from);
  const headFrom = oldToNew(from, +oldLine);
  console.log(`\n## ${n}. ${from}:${headFrom ?? '〈已删〉'}   →   ${target}:${range}`);
  // 引用方所在的注释块：往上收到注释块开头（最多 4 行），往下 1 行。
  const s = [];
  for (let l = headFrom - 1; l >= Math.max(1, headFrom - 4) && l >= 1 && isComment(fl[l - 1]); l--) s.unshift(`    ^ ${l}: ${fl[l - 1].trim()}`);
  console.log(s.join('\n'));
  console.log(`    > ${show(fl, headFrom)}`);
  const nxt = fl[headFrom];
  if (nxt !== undefined && isComment(nxt)) console.log(`    v ${headFrom + 1}: ${nxt.trim()}`);
  const tp = resolveTarget(target, from);
  if (!tp) { console.log('    （目标文件解析不到）'); return; }
  const tl = lines(tp);
  const [a0, b0] = range.split('-');
  const a = oldToNew(tp, +a0);
  const b = b0 === undefined ? a : oldToNew(tp, +b0);
  console.log(`    T ${tp}:${a}${b === a ? '' : '-' + b}`);
  for (let l = a; l <= Math.min(b, a + 7); l++) console.log(`      ${show(tl, l)}`);
});
