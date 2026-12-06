// 主会话还原工具：把 worker 删掉的某一行注释原样放回去。
// 用法：node restore-comment.mjs <file> <注释行全文> [<file> <注释行全文> …]
// 原理：在 master 版本里找到该注释行，取它的下一行，在工作区版本里把注释插回那一行之前。
// 同一文件给出多条时自下而上处理：下一行有多处命中时，取位于上一条已还原行之前的最后一处。
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = execFileSync('git', ['rev-parse', '--show-toplevel'], { encoding: 'utf8', cwd: path.dirname(fileURLToPath(import.meta.url)) }).trim();
const pairs = [];
const args = process.argv.slice(2);
for (let i = 0; i + 1 < args.length; i += 2) pairs.push([args[i], args[i + 1]]);
const upper = new Map();
for (const [file, label] of pairs.reverse()) {
  const master = execFileSync('git', ['show', `master:${file}`], { cwd: root, encoding: 'utf8' }).split('\n');
  const mi = master.findIndex((l) => l.trim() === label.trim());
  if (mi < 0) { console.log(`× ${file}: master 里没有 ${JSON.stringify(label)}`); continue; }
  const next = master[mi + 1];
  const abs = path.join(root, file);
  const cur = readFileSync(abs, 'utf8').split('\n');
  if (cur.some((l) => l.trim() === label.trim())) { console.log(`= ${file}: 已在`); continue; }
  const bound = upper.get(file) ?? Infinity;
  const hits = cur.map((l, k) => (l === next && k < bound ? k : -1)).filter((k) => k >= 0);
  if (hits.length < 1) { console.log(`× ${file}: 下一行在第 ${bound} 行之前命中 0 处`); continue; }
  const at = hits[hits.length - 1];
  cur.splice(at, 0, master[mi]);
  writeFileSync(abs, cur.join('\n'));
  upper.set(file, at);
  console.log(`✓ ${file}: 还原到第 ${at + 1} 行`);
}
