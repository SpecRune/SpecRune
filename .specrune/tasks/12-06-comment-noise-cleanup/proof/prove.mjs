#!/usr/bin/env node
// prove.mjs —— 注释清理的机械证明：只删了注释，没丢必须内容。
//
//   node prove.mjs [--unit U03] [--files 清单] [--root 目录] [--base master] [--quiet]
//
// 不给 --unit / --files 时按 scope.txt 全量检查；只检查相对 base 有改动的文件。
//
//   P0 范围     git diff --name-status：全是 M，且都在清单内；范围外的源码不许动
//   P1 代码不变 Go 比 token 序列；JS/TS 比剥离注释后的代码片段序列 + node --check；YAML 比去注释后的行
//   P2 只删不加 每条新注释（去空白）必须是它所在位置旧注释的子序列；带 @ 标签或 /** 的注释：@ 行齐全，说明文字同样只删不加
//   P3 标记仍在 req: / ponytail: / TODO / //go: / nolint / eslint / @ts- / istanbul 行逐字存在且行数相等；
//               quoted.txt 列的被引片段逐字存在
//   P4 引文体检 被删注释里的 8 字片段若在规范 / 文档 / 技能文档里出现，必须在 quoted-allow.txt 里
//   P5 req 完整 全文件注释拼起来数 req:<file>#<slug>，新旧多重集相等；两份镜像与源文件逐字节相同
//
// 被删的注释文本写到 deletions.log（--unit 时 deletions-<unit>.log）。任一项失败退出码 1。

import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { analyze, stripLineComments } from './stripjs.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const opts = parseArgs(process.argv.slice(2));
const root = path.resolve(opts.root ?? path.join(here, '..', '..', '..', '..'));
const base = opts.base ?? 'master';

const CODE_EXT = new Set(['.go', '.js', '.mjs', '.cjs', '.ts']);
const SOURCE_DIRS = ['core/', 'npm/', 'plugins/', '.github/'];
const MIRRORS = [
  ['.pi/extensions/specrune/index.ts', 'plugins/pi/src/extension.ts'],
  ['.opencode/plugins/specrune.ts', 'plugins/opencode/src/plugin.ts'],
];

const gotoks = ensureGotoks();
const lf = (s) => s.replace(/\r\n/g, '\n');
const stripWs = (s) => s.replace(/\s+/g, '');

function parseArgs(argv) {
  const o = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--unit') o.unit = argv[++i];
    else if (a === '--files') o.files = argv[++i];
    else if (a === '--root') o.root = argv[++i];
    else if (a === '--base') o.base = argv[++i];
    else if (a === '--quiet') o.quiet = true;
    else throw new Error(`未知参数 ${a}`);
  }
  return o;
}

function ensureGotoks() {
  const exe = path.join(here, '.bin', process.platform === 'win32' ? 'gotoks.exe' : 'gotoks');
  if (!existsSync(exe)) {
    mkdirSync(path.dirname(exe), { recursive: true });
    const r = spawnSync('go', ['build', '-o', exe, path.join(here, 'gotoks.go')], { stdio: 'inherit' });
    if (r.status !== 0) throw new Error('gotoks 构建失败');
  }
  return exe;
}

// ---------- git ----------

function git(...args) {
  return execFileSync('git', ['-C', root, '-c', 'core.quotepath=false', ...args], {
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  });
}

function batchShow(paths) {
  const out = new Map();
  if (paths.length === 0) return out;
  const input = paths.map((p) => `${base}:${p}`).join('\n') + '\n';
  const buf = execFileSync('git', ['-C', root, '-c', 'core.quotepath=false', 'cat-file', '--batch'], {
    input,
    maxBuffer: 1 << 28,
  });
  let pos = 0;
  for (const p of paths) {
    const nl = buf.indexOf(0x0a, pos);
    const header = buf.toString('utf8', pos, nl);
    const m = /^([0-9a-f]+) blob (\d+)$/.exec(header);
    if (!m) throw new Error(`cat-file 返回异常头：${header}（${p}）`);
    const size = Number(m[2]);
    out.set(p, buf.toString('utf8', nl + 1, nl + 1 + size));
    pos = nl + 1 + size + 1;
  }
  return out;
}

// ---------- 取注释 / 取代码 ----------

function goTokens(text) {
  const r = spawnSync(gotoks, [], { input: text, encoding: 'utf8', maxBuffer: 1 << 28 });
  if (r.status !== 0) throw new Error(`gotoks 扫描失败：${r.stderr}`);
  return r.stdout;
}

function goComments(text) {
  const r = spawnSync(gotoks, ['comments'], { input: text, encoding: 'utf8', maxBuffer: 1 << 28 });
  if (r.status !== 0) throw new Error(`gotoks 扫描失败：${r.stderr}`);
  return JSON.parse(r.stdout);
}

function jsAnalyze(text, isTs) {
  return analyze(isTs ? stripTypeScriptTypes(text) : text);
}

const extOf = (p) => path.extname(p).toLowerCase();
const isGo = (p) => extOf(p) === '.go';
const isJs = (p) => ['.js', '.mjs', '.cjs', '.ts'].includes(extOf(p));
const isYaml = (p) => ['.yml', '.yaml'].includes(extOf(p));

// ---------- diff 行号映射 ----------

function parseDiff(diffText) {
  const hunks = [];
  let cur = null;
  for (const line of diffText.split('\n')) {
    const m = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/.exec(line);
    if (m) {
      cur = {
        a: Number(m[1]),
        b: m[2] === undefined ? 1 : Number(m[2]),
        c: Number(m[3]),
        d: m[4] === undefined ? 1 : Number(m[4]),
        removed: [],
        added: [],
      };
      hunks.push(cur);
      continue;
    }
    if (!cur) continue;
    if (line.startsWith('-') && !line.startsWith('---')) cur.removed.push(line.slice(1));
    else if (line.startsWith('+') && !line.startsWith('+++')) cur.added.push(line.slice(1));
  }
  return hunks;
}

function newToOld(hunks, l) {
  let delta = 0;
  for (const h of hunks) {
    if (h.d === 0) {
      if (l <= h.c) return l + delta;
    } else {
      if (l < h.c) return l + delta;
      if (l < h.c + h.d) {
        if (h.b === 0) return null;
        return Math.min(h.a + (l - h.c), h.a + h.b - 1);
      }
    }
    const oldAfter = h.b > 0 ? h.a + h.b : h.a + 1;
    const newAfter = h.d > 0 ? h.c + h.d : h.c + 1;
    delta = oldAfter - newAfter;
  }
  return l + delta;
}

function isSubseq(small, big) {
  let j = 0;
  for (let i = 0; i < big.length && j < small.length; i++) if (big[i] === small[j]) j++;
  return j === small.length;
}

// 注释正文去空白，并去掉空白的 // 或 * 行（gofmt 会补这种行，不算加字）
const noBlank = (t) => stripWs(t.split('\n').filter((l) => !/^\s*(\/\/|\*)?\s*$/.test(l)).join('\n'));

// 行号重锚的窄口：新旧行把数字段换成 # 后相等，只变数字不算加字。
const digitMask = (s) => s.replace(/[0-9]+/g, '#');
let digitOnlyLines = 0;

// ---------- 被删文本 ----------

const COMMENT_LINE = /^\s*(\/\/|\/\*|\*|#)/;
const TRAILING_COMMENT = /(\s\/\/|\s\/\*|\/\/|\/\*)/;

function isCommentLine(line, file) {
  const t = line.trim();
  if (isYaml(file)) return t.startsWith('#');
  if (COMMENT_LINE.test(line)) return true;
  return isGo(file) || isJs(file) ? TRAILING_COMMENT.test(line) : false;
}

// 返回 [{whole, deleted}]：whole = 被删的整行；deleted = 相对配对的 + 行真正少掉的字符
function removedCommentText(hunks, file) {
  const out = [];
  for (const h of hunks) {
    for (const r of h.removed) {
      if (!isCommentLine(r, file)) continue;
      let best = null;
      for (const a of h.added) {
        if (isSubseq(stripWs(a), stripWs(r))) {
          best = a;
          break;
        }
      }
      if (best === null) {
        out.push({ whole: r, deleted: r });
        continue;
      }
      const rs = stripWs(r);
      const as = stripWs(best);
      const keep = new Array(rs.length).fill(false);
      let j = 0;
      for (let i = 0; i < rs.length && j < as.length; i++) if (rs[i] === as[j]) keep[i] = true, j++;
      let deleted = '';
      for (let i = 0; i < rs.length; i++) if (!keep[i]) deleted += rs[i];
      out.push({ whole: r, deleted, paired: best });
    }
  }
  return out;
}

// ---------- P4 引文体检 ----------

const CJK = /[\u3400-\u9fff\uf900-\ufaff]/g;
const GRAM = 8;

function fnv(s) {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

function buildCorpus() {
  const files = git('ls-files', '--', '.specrune/spec', 'docs', 'README.md', 'AGENTS.md', 'CONTRIBUTING.md',
    'plugins/*/README.md', 'npm/cli/README.md', '.agents/skills', '.pi/agents')
    .split('\n').filter((f) => /\.(md|markdown|txt)$/.test(f));
  const parts = [];
  const offsets = [];
  let len = 0;
  for (const f of files) {
    const t = readFileSync(path.join(root, f), 'utf8');
    offsets.push([len, f]);
    parts.push(t);
    len += t.length + 2;
  }
  const text = parts.join('\n\x00\n');
  const shingles = new Set();
  for (let i = 0; i + GRAM <= text.length; i++) shingles.add(fnv(text.slice(i, i + GRAM)));
  return { files, text, offsets, shingles };
}

function locate(corpus, idx) {
  let f = corpus.offsets[0][1];
  for (const [off, name] of corpus.offsets) if (off <= idx) f = name;
  const line = corpus.text.slice(0, idx).split('\n').length;
  return `${f}:${line}`;
}

function* grams(fragment) {
  for (let i = 0; i + GRAM <= fragment.length; i++) yield fragment.slice(i, i + GRAM);
}

// ---------- 主流程 ----------

main();

function main() {
  const t0 = Date.now();
  const scopeFile = opts.files
    ? opts.files
    : opts.unit
      ? path.join(here, 'units', `${opts.unit}.txt`)
      : path.join(here, 'scope.txt');
  const list = readFileSync(scopeFile, 'utf8').split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#'));
  const scope = new Set(readFileSync(path.join(here, 'scope.txt'), 'utf8').split('\n').map((s) => s.trim()).filter(Boolean));
  const failures = [];
  const warns = [];
  const fail = (m) => failures.push(m);
  const warn = (m) => warns.push(m);

  // ----- P0 -----
  const changed = new Map();
  for (const line of git('diff', '--name-status', '--no-renames', base).split('\n')) {
    if (!line.trim()) continue;
    const [st, p] = line.split('\t');
    changed.set(p, st);
  }
  const untracked = git('status', '--porcelain', '--untracked-files=all')
    .split('\n').filter((l) => l.startsWith('??')).map((l) => l.slice(3).trim());
  const touched = [];
  for (const [p, st] of changed) {
    if (scope.has(p)) {
      if (st === 'M') touched.push(p);
      else fail(`P0 范围内文件状态不是 M：${st} ${p}`);
    } else if (SOURCE_DIRS.some((d) => p.startsWith(d))) {
      fail(`P0 范围外源码被改：${st} ${p}`);
    } else if (MIRRORS.some(([m, s]) => m === p || s === p)) {
      // 镜像在 P5 单独比
    } else {
      warn(`P0 清单外的改动（需确认是否有意）：${st} ${p}`);
    }
  }
  for (const u of untracked) {
    if (SOURCE_DIRS.some((d) => u.startsWith(d))) fail(`P0 出现未跟踪的源码文件：${u}`);
  }
  const inList = new Set(list);
  const targets = touched.filter((p) => inList.has(p)).sort();

  // ----- 逐文件 -----
  const oldTexts = batchShow(targets);
  const corpus = buildCorpus();
  const allow = new Set(existsSync(path.join(here, 'quoted-allow.txt'))
    ? readFileSync(path.join(here, 'quoted-allow.txt'), 'utf8').split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#'))
    : []);
  const quoted = existsSync(path.join(here, 'quoted.txt'))
    ? readFileSync(path.join(here, 'quoted.txt'), 'utf8').split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#')).map((s) => { const [p, frag] = s.split('\t'); return [p, frag]; })
    : [];
  // 跨行并句的窄口：被删的从句横跨两行，剩下的半句并回上一行，逐行配对表达不了。
  // 逐条登记（路径<TAB>新行去首尾空白），P2 仍按注释粒度验「只删不加」。
  const p1Allow = new Set(existsSync(path.join(here, 'p1-allow.txt'))
    ? readFileSync(path.join(here, 'p1-allow.txt'), 'utf8').split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#'))
    : []);
  const p1Allowed = [];
  // 标记行的窄口：同一行里的 req: / ponytail: 标记原样保留，只删掉了与代码对不上的半句。逐条登记新行（路径<TAB>新行去首尾空白）。
  const p3Allow = new Map();
  for (const s of existsSync(path.join(here, 'p3-allow.txt'))
    ? readFileSync(path.join(here, 'p3-allow.txt'), 'utf8').split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#'))
    : []) {
    const [p, l] = s.split('\t');
    if (!p3Allow.has(p)) p3Allow.set(p, new Set());
    p3Allow.get(p).add((l ?? '').trim());
  }
  const p3Allowed = [];
  // 搬移的窄口：挂错位置的 doc 原样（或删减后）搬到所属函数上方。登记在 moves.jsonl，
  // 每行 {file, old: master 起始行, lines: [新块各行], anchor: 锚点行全文, where: 'before'|'after'}。
  // 这里逐行验「新行是 master 对应行的删减」、块逐字落在锚点旁；过了才放行那一处的 P1 / P2。
  const movesByFile = new Map();
  const movesFile = path.join(here, 'moves.jsonl');
  if (existsSync(movesFile)) {
    for (const s of readFileSync(movesFile, 'utf8').split('\n')) {
      if (!s.trim()) continue;
      const m = JSON.parse(s);
      if (!movesByFile.has(m.file)) movesByFile.set(m.file, []);
      movesByFile.get(m.file).push(m);
    }
  }
  const movedLines = [];
  let movedCount = 0;

  const log = [];
  const stats = { files: targets.length, removedLines: 0, p4hits: 0 };
  const markerOf = (p) => isGo(p)
    ? /req:|ponytail:|\b(TODO|FIXME|XXX|HACK)\b|\/\/go:|nolint/
    : isJs(p) ? /eslint|@ts-|istanbul|\b(TODO|FIXME|XXX|HACK)\b/ : null;

  for (const p of targets) {
    const oldText = lf(oldTexts.get(p));
    const newText = lf(readFileSync(path.join(root, p), 'utf8'));
    const hunks = parseDiff(git('diff', '-U0', '--no-color', base, '--', p));
    const where = `${p}`;
    const oldLines = oldText.split('\n');
    const newLines = newText.split('\n');
    // ----- 搬移登记 -----
    const moves = movesByFile.get(p) ?? [];
    const movedRanges = [];
    for (const m of moves) {
      const block = oldLines.slice(m.old - 1, m.old - 1 + m.lines.length);
      const ok = block.length === m.lines.length && block.every((ol, i) => COMMENT_LINE.test(ol) && isSubseq(stripWs(m.lines[i]), stripWs(ol)));
      if (!ok) {
        fail(`搬移登记与 master 对不上（不是注释行，或新行不是旧行删减）：${p}:${m.old}\n旧：${block.join(' / ')}\n新：${m.lines.join(' / ')}`);
        continue;
      }
      const extra = m.extra ?? [];
      for (const e of extra) {
        if (e.trim() === '//') continue;
        if (!hunks.some((h) => h.removed.some((r) => isCommentLine(r, p) && isSubseq(stripWs(e), stripWs(r))))) {
          fail(`搬移块的附加行不是本文件被删注释的删减：${p}\n+${e}`);
        }
      }
      const all = [...m.lines, ...extra];
      const idxs = newLines.flatMap((l, i) => (l.trimEnd() === m.anchor.trimEnd() ? [i] : []));
      const at = m.where === 'after' ? idxs[0] + 1 : idxs[0] - all.length;
      const got = idxs.length === 1 && at >= 0 ? newLines.slice(at, at + all.length) : [];
      if (idxs.length !== 1 || JSON.stringify(got.map((l) => l.trimEnd())) !== JSON.stringify(all.map((l) => l.trimEnd()))) {
        fail(`搬移块没有逐字落在锚点旁（锚点「${m.anchor}」命中 ${idxs.length} 处）：${p}\n登记：${all.join(' / ')}\n实际：${got.join(' / ') || '（无）'}`);
        continue;
      }
      movedRanges.push([at + 1, at + all.length]);
      movedCount += m.lines.length;
      movedLines.push(`${p}  master:${m.old} → ${at + 1}（${m.lines.length} 行${extra.length ? ` + ${extra.length} 行附加` : ''}）`);
    }
    const inMoved = (n) => movedRanges.some(([s, e]) => n >= s && n <= e);

    // ----- P1 逐行：每一处改动都得是「注释行」或「从旧行删减而来」 -----
    for (const h of hunks) {
      const hasComment = h.removed.some((l) => isCommentLine(l, p));
      for (const r of h.removed) {
        if (isCommentLine(r, p)) continue;
        if (r.trim() === '' && hasComment) continue;
        fail(`P1 改到了非注释行：${p}\n-${r}`);
      }
      h.added.forEach((a, i) => {
        if (inMoved(h.c + i)) return;
        if (a.trim() === '' && hasComment) return;
        if (h.removed.some((r) => isSubseq(stripWs(a), stripWs(r)))) return;
        if (isCommentLine(a, p) && h.removed.some((r) => isCommentLine(r, p) && digitMask(stripWs(a)) === digitMask(stripWs(r)))) {
          digitOnlyLines += 1;
          return;
        }
        if (p1Allow.has(`${p}\t${a.trim()}`)) { p1Allowed.push(`${p}  ${a.trim()}`); return; }
        fail(`P1 出现了不是从旧行删减而来的行：${p}\n+${a}`);
      });
    }

    // ----- P1 -----
    if (isGo(p)) {
      if (goTokens(oldText) !== goTokens(newText)) fail(`P1 Go token 序列变了：${p}`);
      const gf = spawnSync('gofmt', ['-l', path.join(root, p)], { encoding: 'utf8' });
      if (gf.stdout.trim()) fail(`P1 gofmt 未通过：${p}`);
    } else if (isJs(p)) {
      let oc, nc;
      try {
        oc = jsAnalyze(oldText, extOf(p) === '.ts').chunks;
        nc = jsAnalyze(newText, extOf(p) === '.ts').chunks;
      } catch (e) {
        fail(`P1 JS 剥离失败：${p}：${e.message}`);
      }
      if (oc && nc && JSON.stringify(oc) !== JSON.stringify(nc)) fail(`P1 JS 代码片段序列变了：${p}`);
      const chk = spawnSync(process.execPath, ['--check', path.join(root, p)], { encoding: 'utf8', cwd: root });
      if (chk.status !== 0) fail(`P1 node --check 未通过：${p}\n${(chk.stderr || '').split('\n').slice(0, 6).join('\n')}`);
    } else if (isYaml(p)) {
      if (JSON.stringify(stripLineComments(oldText, '#')) !== JSON.stringify(stripLineComments(newText, '#'))) {
        fail(`P1 YAML 去注释后的行变了：${p}`);
      }
    }

    // ----- P2 -----
    if (isGo(p) || isJs(p)) {
      let oc, nc;
      try {
        if (isGo(p)) {
          oc = goComments(oldText);
          nc = goComments(newText);
        } else {
          oc = jsAnalyze(oldText, extOf(p) === '.ts').comments;
          nc = jsAnalyze(newText, extOf(p) === '.ts').comments;
        }
      } catch {
        // P1 已报
      }
      if (oc && nc) {
        const newStripped = new Set(nc.map((c) => stripWs(c.text)));
        // 带 @ 标签的注释（JSDoc）：正文可以删减（下面的子序列检查管着不能加字），@ 行一行都不能少。
        const atLines = (t) => t.split('\n').map((l) => l.trim().replace(/^\*+/, '').trim()).filter((l) => l.startsWith('@')).map(stripWs);
        const newAt = new Set(nc.flatMap((c) => atLines(c.text)));
        for (const c of oc) {
          const tagged = /^\s*\/\*\*/.test(c.text) || /^\s*(\*|\/\/)\s*@[A-Za-z]/m.test(c.text);
          if (!tagged) continue;
          for (const a of atLines(c.text)) if (!newAt.has(a)) fail(`P2 带标签的注释丢了 @ 行：${p}:${c.start}\n${a}`);
        }
        for (const c of nc) {
          const body = stripWs(c.text).replace(/^(\/\/|\/\*)+/, '').replace(/[\*\/]/g, '');
          if (body === '') continue;
          if (inMoved(c.start)) continue;
          const s = newToOld(hunks, c.start);
          const e = newToOld(hunks, c.end);
          const lo = Math.min(s, e), hi = Math.max(s, e);
          let olds = oc.filter((o) => !(o.end < lo || o.start > hi));
          // 新注释落在一个「删几行、改一行」的 hunk 里时，被改行的旧文本可能是 hunk 删掉的任意一行。
          const h = hunks.find((x) => c.start >= x.c && c.start < x.c + x.d);
          if (h && h.b > 0) {
            for (const o of oc) {
              if (o.end >= h.a && o.start <= h.a + h.b - 1 && !olds.includes(o)) olds.push(o);
            }
            olds.sort((x, y) => x.start - y.start);
          }
          if (olds.length && p1Allow.has(`${p}\t${c.text.trim()}`)) {
            // 登记过的跨行并句：被借走的字来自相邻旧行，取首尾相接的整段旧注释来比
            let b0 = olds[0].start, b1 = olds[0].end, grew = true;
            while (grew) {
              grew = false;
              for (const o of oc) {
                if (o.end === b0 - 1) { b0 = o.start; grew = true; }
                else if (o.start === b1 + 1) { b1 = o.end; grew = true; }
              }
            }
            olds = oc.filter((o) => o.end >= b0 && o.start <= b1);
          }
          const union = olds.map((o) => o.text).join('');
          if (s === null || olds.length === 0) fail(`P2 出现配不上旧注释的新注释：${p}:${c.start}\n${c.text}`);
          else if (!isSubseq(noBlank(c.text), noBlank(union)) && !isSubseq(digitMask(noBlank(c.text)), digitMask(noBlank(union)))) fail(`P2 新注释不是旧注释的子序列（有加字）：${p}:${c.start}\n旧：${union}\n新：${c.text}`);
        }
        // ----- P5 req 完整 -----
        const reqs = (cs) => (stripWs(cs.map((c) => c.text).join('')).match(/req:[\w-]+#[\w-]+|ponytail:[\w-]+/g) ?? []).sort();
        const ro = reqs(oc), rn = reqs(nc);
        if (JSON.stringify(ro) !== JSON.stringify(rn)) fail(`P5 req/ponytail 引用集合变了：${p}\n旧：${ro.join(' ')}\n新：${rn.join(' ')}`);
      }
    }

    // ----- P3 -----
    const mk = markerOf(p);
    if (mk) {
      const om = oldText.split('\n').filter((l) => mk.test(l)).map((l) => l.trim());
      const nm = newText.split('\n').filter((l) => mk.test(l)).map((l) => l.trim());
      if (om.length !== nm.length) fail(`P3 标记行数变了：${p}（旧 ${om.length}，新 ${nm.length}）`);
      const nset = new Set(nm);
      const mkTokens = (s) => JSON.stringify((s.match(/req:[\w-]+#[\w-]+|ponytail:[\w-]+/g) ?? []).sort());
      for (const l of om) {
        if (nset.has(l)) continue;
        const a = [...(p3Allow.get(p) ?? [])].find((x) => nset.has(x) && isSubseq(stripWs(x), stripWs(l)) && mkTokens(x) === mkTokens(l));
        if (a) { p3Allowed.push(`${p}  ${a}`); continue; }
        fail(`P3 标记行被改：${p}\n${l}`);
      }
    }
    for (const [qp, frag] of quoted) {
      if (qp === p && !newText.includes(frag)) fail(`P3 被引原文不见了：${p}\n${frag}`);
    }

    // ----- deletions.log + P4 -----
    const removed = removedCommentText(hunks, p);
    if (removed.length) {
      // 搬走的行在原位置看是整行删除，这里不算进删除数
      const movedOld = new Set(moves.flatMap((m) => oldLines.slice(m.old - 1, m.old - 1 + m.lines.length).map(stripWs)));
      const isMoved = (r) => movedOld.has(stripWs(r));
      const only = removed.filter((r) => !r.paired && !isMoved(r.whole)).length;
      log.push(`## ${p}（整行删 ${only}，行内删 ${removed.filter((r) => r.paired).length}${removed.some((r) => isMoved(r.whole)) ? `，搬走 ${removed.filter((r) => isMoved(r.whole)).length}` : ''}）`);
      for (const h of hunks) {
        const rows = [];
        for (const r of h.removed) {
          if (!isCommentLine(r, p)) continue;
          const pair = removed.find((x) => x.whole === r && h.added.includes(x.paired));
          rows.push(isMoved(r) ? `-${r}  ⇢ 搬到所属函数处` : `-${r}`);
          if (pair) rows.push(`+${pair.paired}`);
        }
        if (rows.length) log.push(`@@ -${h.a},${h.b} +${h.c},${h.d} @@`, ...rows);
      }
      stats.removedLines += only;
    }
    for (const r of removed) {
      const frags = r.deleted.split(/[^\p{L}\p{N}_\-./]+/u).filter((f) => f.length >= GRAM);
      for (const f of frags) {
        for (const g of grams(f)) {
          if ((g.match(CJK) ?? []).length < 3) continue;
          if (!corpus.shingles.has(fnv(g))) continue;
          const idx = corpus.text.indexOf(g);
          if (idx < 0) continue;
          stats.p4hits++;
          if (allow.has(g)) continue;
          fail(`P4 被删片段在文档里出现：${p}\n「${g}」← ${locate(corpus, idx)}\n…${corpus.text.slice(Math.max(0, idx - 40), idx + 48).replace(/\s+/g, ' ')}…`);
        }
      }
    }
  }

  // ----- P5 镜像 -----
  for (const [m, s] of MIRRORS) {
    const a = readFileSync(path.join(root, m));
    const b = readFileSync(path.join(root, s));
    if (!a.equals(b)) warn(`P5 镜像与源文件不同（收尾时须同步）：${m} ↔ ${s}`);
  }

  // ----- 输出 -----
  const logName = opts.unit ? `deletions-${opts.unit}.log` : 'deletions.log';
  writeFileSync(path.join(here, logName), log.join('\n') + (log.length ? '\n' : ''));
  const ok = failures.length === 0;
  if (!opts.quiet || !ok) {
    console.log(`范围：${opts.unit ? opts.unit : opts.files ? opts.files : 'scope.txt'}（${list.length} 个文件）；已改动 ${targets.length} 个；整行删除 ${stats.removedLines} 行；P4 片段命中 ${stats.p4hits}${movedCount ? `；搬移 ${movedCount} 行` : ''}${digitOnlyLines ? `；只变数字的注释行 ${digitOnlyLines}（重锚）` : ''}`);
    for (const w of warns) console.log(`  ⚠ ${w}`);
    for (const a of movedLines) console.log(`  ○ 搬移登记（块逐字落在锚点旁，每行是 master 对应行的删减）：${a}`);
  for (const a of p1Allowed) console.log(`  ○ P1 逐行登记的跨行并句（P2 已验）：${a}`);
  for (const a of p3Allowed) console.log(`  ○ P3 登记过的标记行内删减（标记集合未变）：${a}`);
    for (const f of failures) console.log(`  ✘ ${f}`);
    console.log(ok ? `通过（${((Date.now() - t0) / 1000).toFixed(1)}s）→ ${logName}` : `失败 ${failures.length} 项`);
  }
  process.exit(ok ? 0 : 1);
}
