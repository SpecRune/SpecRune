#!/usr/bin/env node
// gen-units.mjs —— 生成 scope.txt（清理范围）与 units/Uxx.txt（派单清单）。
//
//   node gen-units.mjs           写 scope.txt、units/*.txt、units.md
//
// 分区规则见 design.md §3：先按包分组，组内按文件大小装箱；
// 超过 1,500 行的文件单独成单元；其余按「注释行 ≤ 1,300 且总行 ≤ 4,500」装箱。

import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const UNIT_MAX_COMMENTS = 1300;
const UNIT_MAX_LINES = 4500;
const BIG_FILE_LINES = 1500;

const EXCLUDED = /(^|\/)(node_modules|dist|\.tmp|testdata)\//;
const YAML = ['Taskfile.yml', 'core/.golangci.yml', '.github/workflows/ci.yml', '.github/workflows/release.yml', '.github/actions/setup/action.yml'];

const isTest = (p) => /_test\.go$/.test(p) || /\.test\.(js|mjs|cjs|ts)$/.test(p) || /(^|\/)(test|tests)\//.test(p);
const countLines = (t) => t.split('\n').length - (t.endsWith('\n') ? 1 : 0);
const commentLines = (t, p) => {
  const marker = p.endsWith('.yml') ? '#' : null;
  return t.split('\n').filter((l) => {
    const s = l.trim();
    return marker ? s.startsWith(marker) : s.startsWith('//') || s.startsWith('/*') || s.startsWith('*');
  }).length;
};

const tracked = execFileSync('git', ['-C', root, 'ls-files'], { encoding: 'utf8' }).split('\n').filter(Boolean);
const code = tracked.filter((p) => !EXCLUDED.test(p) && (
  (p.startsWith('core/') && p.endsWith('.go')) ||
  (p.startsWith('npm/') && /\.(js|mjs|cjs)$/.test(p)) ||
  (p.startsWith('plugins/') && /\.(js|mjs|cjs|ts)$/.test(p))
)).sort();
const scope = [...code, ...YAML.filter((y) => tracked.includes(y))].sort();
writeFileSync(path.join(here, 'scope.txt'), scope.join('\n') + '\n');

const info = scope.map((p) => {
  const t = readFileSync(path.join(root, p), 'utf8');
  return { p, lines: countLines(t), comments: commentLines(t, p), test: isTest(p) };
});

const under = (dir) => (f) => f.p.startsWith(dir);
const groups = [
  ['specrune 非测试', (f) => under('core/internal/specrune/')(f) && !f.test],
  ['specrune 测试', (f) => under('core/internal/specrune/')(f) && f.test],
  ['cli 非测试', (f) => under('core/internal/cli/')(f) && !f.test],
  ['cli 测试', (f) => under('core/internal/cli/')(f) && f.test],
  ['mem 全部', under('core/internal/mem/')],
  ['plugins/dsh 非测试', (f) => under('plugins/dsh/')(f) && !f.test],
  ['plugins/dsh 测试', (f) => under('plugins/dsh/')(f) && f.test],
  ['pi/opencode/claude/codex 非测试', (f) => /^plugins\/(pi|opencode|claude|codex)\//.test(f.p) && !f.test],
  ['四插件测试 + npm', (f) => (/^plugins\/(pi|opencode|claude|codex)\//.test(f.p) && f.test) || f.p.startsWith('npm/')],
  ['ui/jscompat/tracker/ipc + cmd', (f) => /^core\/internal\/(ui|jscompat|tracker|ipc)\//.test(f.p) || f.p.startsWith('core/cmd/')],
  ['YAML（主会话）', (f) => f.p.endsWith('.yml')],
];

rmSync(path.join(here, 'units'), { recursive: true, force: true });
mkdirSync(path.join(here, 'units'));
const assigned = new Set();
const rows = [];
let n = 0;
for (const [label, pred] of groups) {
  const files = info.filter((f) => pred(f) && !assigned.has(f.p));
  for (const f of files) assigned.add(f.p);
  files.sort((x, y) => y.lines - x.lines);
  const boxes = [];
  for (const f of files) {
    if (f.lines > BIG_FILE_LINES) {
      boxes.push({ files: [f], lines: f.lines, comments: f.comments, solo: true });
      continue;
    }
    const box = boxes.find((b) => !b.solo && b.lines + f.lines <= UNIT_MAX_LINES && b.comments + f.comments <= UNIT_MAX_COMMENTS);
    if (box) {
      box.files.push(f);
      box.lines += f.lines;
      box.comments += f.comments;
    } else {
      boxes.push({ files: [f], lines: f.lines, comments: f.comments });
    }
  }
  // 箱子装完后把零头（< 400 行）并进同组还有余量的箱子
  const merged = [];
  for (const b of boxes) {
    if (!b.solo && b.lines < 400) {
      const host = boxes.find((o) => o !== b && !o.solo && !o.gone && o.lines + b.lines <= UNIT_MAX_LINES * 1.1 && o.comments + b.comments <= UNIT_MAX_COMMENTS * 1.1);
      if (host) {
        host.files.push(...b.files);
        host.lines += b.lines;
        host.comments += b.comments;
        b.gone = true;
        continue;
      }
    }
    merged.push(b);
  }
  for (const b of merged) {
    n++;
    const id = `U${String(n).padStart(2, '0')}`;
    b.files.sort((x, y) => x.p.localeCompare(y.p));
    writeFileSync(path.join(here, 'units', `${id}.txt`), b.files.map((f) => f.p).join('\n') + '\n');
    rows.push({ id, label: label + (b.solo ? '（大文件单独成单元）' : ''), files: b.files.length, lines: b.lines, comments: b.comments });
  }
}
const missing = info.filter((f) => !assigned.has(f.p));

const md = [
  '# 派单清单（gen-units.mjs 生成，勿手改）', '',
  `范围 ${scope.length} 个文件；${rows.length} 个单元。`, '',
  '| 单元 | 内容 | 文件 | 总行 | 注释行 |', '|---|---|---|---|---|',
  ...rows.map((r) => `| ${r.id} | ${r.label} | ${r.files} | ${r.lines} | ${r.comments} |`),
  '',
];
writeFileSync(path.join(here, 'units.md'), md.join('\n'));
console.log(md.join('\n'));
if (missing.length) console.log('未归组的文件：', missing.map((f) => f.p));
