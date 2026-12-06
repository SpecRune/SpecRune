#!/usr/bin/env node
// codecites-fix.mjs —— 评审发现：35 处行号指针里有一批在 master 上就已经指错（被引代码
// 早就搬过家），按偏移平移只是把错地址跟着挪。这里逐条换成核对过内容的行号（只改数字）。
//
//   node codecites-fix.mjs           只报告每条能不能落
//   node codecites-fix.mjs --write   写回
//
// 每一项都写明「引用方文件 → 旧写法 ⇒ 新写法」和被引行的现内容，改完再用 codecites-audit.mjs 复核。

import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..', '..', '..');
const write = process.argv.includes('--write');

// [引用方文件, 旧写法, 新写法, 预期出现次数, 被引处现内容]
const fixes = [
  ['core/internal/cli/parity_test.go', 'cli.go:81-133', 'cli.go:105-173', 1, 'switch command { … }'],
  ['core/internal/cli/parity_test.go', 'help_test.go:43-44', 'help_test.go:45-46', 1, 'ponytail: 根治盲区需分发与帮助共用的命令注册表'],
  ['core/internal/cli/parity_test.go', 'task.go:44 / task.go:48', 'task.go:54 / task.go:58', 1, 'case "list", "ls": / case "show", "get":'],
  ['core/internal/cli/parity_test.go', 'session.go:26 的 record 别名', 'session.go:53 的 record 别名', 1, '"add": "record",'],
  ['core/internal/cli/parity_test.go', 'misc.go:324 / misc.go:354', 'misc.go:468 / misc.go:500', 1, 'case "list", "ls": / case "show", "get":'],
  ['core/internal/cli/session.go', 'task.go:44,49', 'task.go:54,58', 1, 'case "list", "ls": / case "show", "get":'],
  ['core/internal/cli/session.go', 'task.go:17-22', 'task.go:19-24', 1, 'var taskSubcommands = []string{ … }'],
  ['core/internal/cli/json_style_test.go', 'cli.go:365-378', 'cli.go:471-484', 1, 'func (s *argSet) boolFlag'],
  ['core/internal/cli/json_style_test.go', 'task.go:1154', 'task.go:1858', 1, 'flags.bools["note"]'],
  ['core/internal/cli/session_routing_test.go', 'active.go:1035', 'active.go:984', 1, 'ResolveActiveTaskFull: if contextKey != ""'],
  ['core/internal/cli/task_decompose_test.go', 'cli.go:49', 'cli.go:72', 2, 'func (a *App) uiErr()'],
  ['core/internal/cli/task_decompose_test.go', 'cli.go:42', 'cli.go:56', 2, 'func (a *App) ui()'],
  ['core/internal/cli/task_decompose_text_test.go', 'cli.go:49', 'cli.go:72', 1, 'func (a *App) uiErr()'],
  ['core/internal/cli/task_decompose_text_test.go', 'cli.go:42', 'cli.go:56', 1, 'func (a *App) ui()'],
  ['core/internal/cli/task_validate_test.go', 'cli.go:144-146', 'cli.go:186-188', 1, 'errors.AsType[*silentExit] → return se.code'],
  ['core/internal/cli/task_validate_test.go', 'task.go:59', 'task.go:30', 1, 'sub, rest := args[0], args[1:]'],
  ['core/internal/cli/usage_error_test.go', 'help_test.go:39-44', 'help_test.go:41-43', 1, 'rootCommands 的 doc'],
  ['core/internal/specrune/speccheck_gate_test.go', 'config.go:18', 'config.go:19', 1, 'DefaultContextInjectionMaxFileBytes = 24576'],
  ['core/internal/specrune/injection_host_contract_test.go', 'plugin.ts:536', 'plugin.ts:915', 1, 'debug(`跳过 STABLE：…${… ? `（…）` : ""}`)'],
  ['plugins/dsh/panel/lib/client.js', 'lifecycle.go:349', 'lifecycle.go:404', 1, 'if cmp == 0 { … return nil }（无事可做的提前返回）'],
  ['plugins/dsh/panel/test/source.test.mjs', 'updater.go:918', 'updater.go:1119', 1, 'versionSegments: strings.Index(trimmed, "-")'],
  ['plugins/dsh/panel/test/source.test.mjs', 'lifecycle.go:223', 'lifecycle.go:232', 1, 'if devBuild { …跳过降级判定'],
  ['plugins/dsh/panel/test/source.test.mjs', '（368/471）', '（408/576）', 1, 'if !dryRun && !devBuild / if !devBuild（写版本戳）'],
  ['plugins/dsh/panel/test/source.test.mjs', 'lifecycle.go:349', 'lifecycle.go:404', 1, '无事可做的提前返回'],
  ['plugins/dsh/panel/test/source.test.mjs', '（397）', '（437）', 1, 'backupDir, berr := specrune.CreateBackup(root)'],
];

let bad = 0;
for (const [file, from, to, expect] of fixes) {
  const p = path.join(root, file);
  const src = readFileSync(p, 'utf8');
  const parts = src.split(from);
  const n = parts.length - 1;
  if (n !== expect) {
    bad++;
    console.log(`× ${file}: 「${from}」出现 ${n} 次（预期 ${expect}）`);
    continue;
  }
  console.log(`✓ ${file}: 「${from}」⇒「${to}」×${n}`);
  if (write) writeFileSync(p, parts.join(to));
}
console.log(write ? `写回完成，异常 ${bad} 条` : `报告完成，异常 ${bad} 条（未写回）`);
process.exit(bad ? 1 : 0);
