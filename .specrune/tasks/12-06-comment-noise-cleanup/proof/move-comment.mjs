#!/usr/bin/env node
// 把挂错位置的 doc 搬回所属函数上方（原样，或只做删减）。
//
//   node move-comment.mjs <file> <master 起始行> <行数> <before|after> <锚点行全文> [--edit "<旧子串>" "<新子串>"]... [--tail "<附加行>"]...
//
// 块取自 master 的对应行；锚点行在当前文件里必须唯一。--tail 追加在本文件别处被删、且为真的整行
// （prove 逐行验它是本文件某条被删注释的删减）。搬完把新块登记进 moves.jsonl，
// prove.mjs 据此放行新位置的新增行，并逐行验「新行是 master 对应行的删减」。
import { readFileSync, writeFileSync, appendFileSync, existsSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const stripWs = (s) => s.replace(/\s+/g, '');
const isSubseq = (small, big) => {
  let j = 0;
  for (let i = 0; i < big.length && j < small.length; i++) if (big[i] === small[j]) j++;
  return j === small.length;
};

const args = process.argv.slice(2);
const edits = [];
while (args.includes('--edit')) {
  const i = args.indexOf('--edit');
  edits.push([args[i + 1], args[i + 2]]);
  args.splice(i, 3);
}
const extra = [];
while (args.includes('--tail')) {
  const i = args.indexOf('--tail');
  extra.push(args[i + 1]);
  args.splice(i, 2);
}
const [file, startS, countS, where, anchor] = args;
if (!file || !startS || !countS || !anchor || !['before', 'after'].includes(where)) {
  console.error('用法：move-comment.mjs <file> <master 起始行> <行数> <before|after> <锚点行全文> [--edit "<旧>" "<新>"]...');
  process.exit(2);
}
const start = Number(startS);
const count = Number(countS);

const master = execFileSync('git', ['show', `master:${file}`], { cwd: root, encoding: 'utf8', maxBuffer: 1 << 26 })
  .replace(/\r\n/g, '\n').split('\n');
const lines = master.slice(start - 1, start - 1 + count).map((l) => l.replace(/\s+$/, ''));
if (lines.length !== count) { console.error(`× master 只有 ${master.length} 行，取不到 ${start}+${count}`); process.exit(1); }
for (const l of lines) {
  if (!/^\s*(\/\/|\/\*|\*|#)/.test(l)) { console.error(`× 要搬的不是注释行：${l}`); process.exit(1); }
}
for (const [o, n] of edits) {
  const hits = lines.flatMap((l, i) => (l.includes(o) ? [i] : []));
  if (hits.length !== 1) { console.error(`× 「${o}」命中 ${hits.length} 行，要求恰好 1 行`); process.exit(1); }
  const t = lines[hits[0]].replace(o, n);
  if (!isSubseq(stripWs(t), stripWs(lines[hits[0]]))) { console.error(`× 改写后不是原行的删减：${lines[hits[0]]} → ${t}`); process.exit(1); }
  lines[hits[0]] = t;
}

const abs = path.join(root, file);
const cur = readFileSync(abs, 'utf8');
const eol = cur.includes('\r\n') ? '\r\n' : '\n';
const work = cur.replace(/\r\n/g, '\n').split('\n');
const idxs = work.flatMap((l, i) => (l.trimEnd() === anchor.trimEnd() ? [i] : []));
if (idxs.length !== 1) { console.error(`× 锚点命中 ${idxs.length} 处，要求唯一：${anchor}`); process.exit(1); }
const at = where === 'after' ? idxs[0] + 1 : idxs[0];
work.splice(at, 0, ...lines, ...extra);
writeFileSync(abs, work.join(eol));

const reg = path.join(here, 'moves.jsonl');
appendFileSync(reg, JSON.stringify({ file, old: start, lines, anchor: anchor.trimEnd(), where, ...(extra.length ? { extra } : {}) }) + '\n');
console.log(`✓ ${file}: master:${start} 的 ${count} 行搬到第 ${at + 1} 行（${where} ${idxs[0] + 1}: ${anchor.trim().slice(0, 60)}）${edits.length ? `，改写 ${edits.length} 处` : ''}${extra.length ? `，附加 ${extra.length} 行` : ''}`);
