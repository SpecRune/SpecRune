// 列出代码注释里引用代码行号的指针（file.go:12 / a.js:10-12 / b.ts:12/34）。
// 用法：node codecites.mjs [--base master]
//   默认读工作区；--base <ref> 时读该提交的内容（用来取清理前的基准）。
// 只认注释行：Go 的 //，JS/TS 的 // 与 *，YAML 的 #。
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..');
const args = process.argv.slice(2);
const base = args.includes('--base') ? args[args.indexOf('--base') + 1] : null;

const scope = readFileSync(path.join(root, '.specrune/tasks/12-06-comment-noise-cleanup/proof/scope.txt'), 'utf8')
  .split(/\r?\n/).filter(Boolean);

const exts = new Set(['.go', '.js', '.mjs', '.cjs', '.ts']);
const citeRe = /([A-Za-z_][\w./-]*\.(?:go|js|mjs|cjs|ts))(?::|：)\s?([0-9]{1,5}(?:[-–/]([0-9]{1,5}))?)/g;

function commentish(line, file) {
  const t = line.trimStart();
  if (file.endsWith('.yml') || file.endsWith('.yaml')) return t.startsWith('#');
  const idx = line.search(/\/\/|\/\*|^\s*\*/);
  return idx >= 0;
}

function show(ref, file) {
  try {
    return execFileSync('git', ['show', `${ref}:${file}`], { cwd: root, encoding: 'utf8', maxBuffer: 64 << 20 });
  } catch {
    return null;
  }
}

const out = [];
for (const file of scope) {
  const text = base ? show(base, file) : (() => { try { return readFileSync(path.join(root, file), 'utf8'); } catch { return null; } })();
  if (!text) continue;
  const lines = text.split(/\r?\n/);
  lines.forEach((line, i) => {
    if (!commentish(line, file)) return;
    for (const m of line.matchAll(citeRe)) {
      const target = m[1];
      const [a, b] = m[2].split(/[-–/]/).map(Number);
      // 被引目标必须也是代码文件，且排除示例（speccheck 里的 file.go:12 之类）。
      if (/^(file|a|run|main|cmd\/server\/main|specrune\/scaffold|specrune\/ghost|frame)\./.test(target)) continue;
      if (file.endsWith('speccheck.go') || file.endsWith('speccheck_test.go')) continue;
      out.push({ from: file, line: i + 1, target, a, b: b ?? null });
    }
  });
}
for (const o of out) console.log(`${o.from}:${o.line}\t${o.target}:${o.a}${o.b ? '-' + o.b : ''}`);
console.error(`共 ${out.length} 处`);
