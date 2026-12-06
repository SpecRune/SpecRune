#!/usr/bin/env node
// mutate.mjs —— 守卫自检：在 master 的临时 worktree 上逐个施加变异，确认 prove.mjs 该红的红、该绿的绿。
//
//   node mutate.mjs → mutation-report.md
//
// 预期失败的变异必须失败，且输出里出现它该触发的检查项；预期通过的必须通过。任一不符退出码 1。

import { execFileSync, spawnSync } from 'node:child_process';
import { readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const wt = path.join(tmpdir(), `sr-mut-${Date.now()}`);
const listFile = path.join(wt, '..', `sr-mut-list-${Date.now()}.txt`);
const prove = path.join(here, 'prove.mjs');

const MARKER = /req:|ponytail:|\b(TODO|FIXME|XXX|HACK)\b|\/\/go:|nolint/;
const firstCommentLine = (text) => text.split('\n').find((l) => /^\s*\/\//.test(l) && !MARKER.test(l));
const deleteLine = (text, line) => text.replace(line + '\n', '');

const mutations = [
  {
    name: 'M0a 删一整行普通注释', file: 'core/internal/ui/env.go', expect: 'pass',
    apply: (t) => deleteLine(t, firstCommentLine(t)),
  },
  {
    name: 'M0b 删注释里的第一句', file: 'core/internal/specrune/io.go', expect: 'pass',
    apply: (t) => {
      const line = t.split('\n').find((l) => /^\s*\/\//.test(l) && !MARKER.test(l) && l.split('。').length >= 3);
      return t.replace(line, line.slice(0, line.indexOf('//') + 2) + ' ' + line.slice(line.indexOf('。') + 1));
    },
  },
  {
    name: 'M1 改一个代码 token（nil → false）', file: 'core/internal/ui/env.go', expect: 'P1',
    apply: (t) => t.replace(/\bnil\b/, 'false'),
  },
  {
    name: 'M2 改一个字符串字面量', file: 'plugins/dsh/locate.js', expect: 'P1',
    apply: (t) => t.replace(/"([^"\n]+)"/, (_, s) => `"${s}x"`),
  },
  {
    name: 'M3 往注释里加字', file: 'core/internal/specrune/io.go', expect: 'P2',
    apply: (t) => t.replace(firstCommentLine(t), firstCommentLine(t) + ' 额外说明。'),
  },
  {
    name: 'M4 删一行 req:', file: 'core/internal/specrune/io.go', expect: 'P3',
    apply: (t) => deleteLine(t, t.split('\n').find((l) => /req:[\w-]+#[\w-]+/.test(l) && /^\s*\/\//.test(l))),
  },
  {
    name: 'M5 改模板字面量内容', file: 'plugins/dsh/panel/lib/client.js', expect: 'P1',
    apply: (t) => t.replace(/`([^`\n]{4,})`/, (_, s) => '`' + s.slice(0, 2) + ' ' + s.slice(2) + '`'),
  },
  {
    name: 'M6 删 isolateHome 的理由行（被引原文）', file: 'core/internal/mem/api_test.go', expect: 'P3',
    apply: (t) => deleteLine(t, t.split('\n').find((l) => l.includes('必须显式清掉每一个覆盖变量'))),
  },
  {
    name: 'M7 函数体内多一个空行', file: 'core/internal/ui/env.go', expect: 'P1',
    apply: (t) => t.replace(/(\n\t[^\n{}]+\n)(\treturn )/, '$1\n$2'),
  },
  {
    name: 'M8 把注释里的字换掉（删一个词再加一个词）', file: 'core/internal/specrune/io.go', expect: 'P2',
    apply: (t) => {
      const line = firstCommentLine(t);
      const m = /\/\/\s*(.)(.)/.exec(line);
      return t.replace(line, line.replace(m[0], `// ${m[1]}改${m[2]}`));
    },
  },
];

execFileSync('git', ['-C', root, 'worktree', 'add', '--detach', wt, 'master'], { stdio: 'ignore' });
const rows = [];
let bad = 0;
try {
  for (const m of mutations) {
    const abs = path.join(wt, m.file);
    const orig = readFileSync(abs, 'utf8');
    const next = orig == null ? orig : m.apply(orig);
    if (next === orig) {
      rows.push(`| ${m.name} | ${m.file} | ${m.expect} | 变异未生效 | ✘ |`);
      bad++;
      continue;
    }
    writeFileSync(abs, next);
    writeFileSync(listFile, m.file + '\n');
    const r = spawnSync(process.execPath, [prove, '--root', wt, '--base', 'master', '--files', listFile, '--quiet'], {
      encoding: 'utf8',
      cwd: root,
    });
    const out = `${r.stdout}${r.stderr}`;
    const hit = m.expect === 'pass' ? r.status === 0 : r.status !== 0 && out.includes(`✘ ${m.expect} `);
    if (!hit) bad++;
    const seen = [...new Set(out.match(/✘ (P\d) /g) ?? [])].map((s) => s.trim()).join(' ');
    rows.push(`| ${m.name} | ${m.file} | ${m.expect === 'pass' ? '通过' : `失败（${m.expect}）`} | ${r.status === 0 ? '通过' : `失败（${seen || '无检查项标号'}）`} | ${hit ? '✔' : '✘'} |`);
    if (!hit) rows.push(`\n<pre>${out.split('\n').slice(0, 12).join('\n')}</pre>\n`);
    writeFileSync(abs, orig);
  }
} finally {
  execFileSync('git', ['-C', root, 'worktree', 'remove', '--force', wt], { stdio: 'ignore' });
  rmSync(listFile, { force: true });
}

const md = [
  '# 守卫自检报告（mutate.mjs 生成）', '',
  `基线 master，${mutations.length} 个变异，${bad === 0 ? '全部符合预期' : `${bad} 个不符`}。`, '',
  '| 变异 | 文件 | 预期 | 实际 | |', '|---|---|---|---|---|',
  ...rows, '',
];
writeFileSync(path.join(here, 'mutation-report.md'), md.join('\n'));
console.log(md.join('\n'));
process.exit(bad === 0 ? 0 : 1);
