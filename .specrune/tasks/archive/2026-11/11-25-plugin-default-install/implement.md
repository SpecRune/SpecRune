# Implement — 宿主安装器无参数等价 install

前置：`prd.md` 已确认；分支 `feat/plugin-default-install`。改动集中在共享安装核心
`npm/cli/lib/installer-core.mjs`，五个 adapter 只动 USAGE 文案与 README，不碰各自落点逻辑。

## 顺序清单

### 1. 共享安装核心（`npm/cli/lib/installer-core.mjs`）
- [x] `parseArgs`（`:656`）的 opts 新增 `defaultCommand: false`，只标记「子命令是补出来的 install」。
- [x] 替换原 `if (argv.length === 0) { opts.help = true; return opts; }`：
  - 空 argv → `args = ["install"]`，`defaultCommand = true`；
  - 首参以 `-` 开头且不是 `-h` / `--help` → `args = ["install", ...args]`，同样置标记；
  - 之后统一 `const [command, ...rest] = args;`，`help` / `-h` / `--help` 分支保持原义。
- [x] `install()` 在 `targets.scope` 补齐与 `correctedFrom` 告警之后、互斥检测之前打印一行计划提示：
  `未指定子命令，按 install 执行（scope=…，目标 …）。加 --dry-run 可先看计划。`
  放在互斥检测之前，保证冲突退出时用户也看到本次 scope 与目标。
- [x] `commandUsage()` 在「选项」段后补两句，说明无子命令等价 install。

关键代码（`npm/cli/lib/installer-core.mjs:687-701`）：

```js
let args = argv;
if (args.length === 0) {
  args = ["install"];
  opts.defaultCommand = true;
} else if (args[0].startsWith("-") && args[0] !== "-h" && args[0] !== "--help") {
  args = ["install", ...args];
  opts.defaultCommand = true;
}
const [command, ...rest] = args;
```

### 2. 五个 adapter 的 USAGE
- [x] `plugins/opencode/src/install.mjs`、`plugins/pi/src/install.mjs`、`plugins/claude/src/install.mjs`、
  `plugins/codex/src/install.mjs`、`plugins/dsh/src/install.mjs` 的 `USAGE` 各加一句
  「不带子命令时等价 install，先打印本次 scope 与目标目录」。
- [x] 五个 `bin/*.mjs` 未改：仍只 `main(process.argv.slice(2))`，默认行为由共享 parse 决定。

### 3. 测试
- [x] `npm/cli/test/installer-core.test.mjs` 新增 4 个用例：
  - parse 层：`[]` → install/`defaultCommand`；`["--dry-run"]` 仍带 dryRun；`help`/`-h`/`--help` 三者仍是只读帮助。
  - main 层：无参完整安装（写盘、state、stdout 提示）；显式 install 不打印提示。
  - main 层：另一 scope 已装时无参仍以非 0 退出，且不写宿主文件、不触发技能安装。
  - main 层：`--help` 与 `-h` 都不创建宿主目录。
- [x] `plugins/opencode/test/install.test.mjs` 新增真实 adapter 端到端：`run([], { cwd: project })`
  一条命令装上并自动 `init` 项目。

### 4. 文档
- [x] `.specrune/spec/backend/npm-distribution.md` §package-model 记录「Go 主 CLI 无参=帮助 /
  宿主安装器无参=安装」的分界与理由。
- [x] `README.md` 安装命令改为 `npm i -g <npm 包> && <安装器>`。
- [x] 五个 `plugins/*/README.md` 示例改为一条链，并补一句无参等价 install。

## 验证命令与结果

首轮实现后（Round 1 check 之前）：

```bash
node --test npm/cli/test/installer-core.test.mjs                       # 40 pass
node --test plugins/opencode/test/install.test.mjs                     # 35 pass
node --test plugins/pi plugins/claude plugins/codex 三个 install.test # 127 pass
node --test plugins/dsh/test/install.test.mjs                          # 54 pass
task npm:test                                                          # 106 tests, 105 pass, 1 skipped（既有 Windows 信号跳过）
```

修完 Round 1 的 F1–F6 之后（当前状态）：

```bash
node --check npm/cli/lib/installer-core.mjs + 五个 adapter + 两个测试文件  # 全部通过
node --test npm/cli/test/installer-core.test.mjs                       # 41 pass
node --test plugins/dsh/test/install.test.mjs                          # 55 pass
node --test 五个 plugins/*/test/install.test.mjs 合并                   # 217 tests / 217 pass
task npm:test                                                          # 107 tests, 106 pass, 1 skipped（既有 Windows 信号跳过）
task lint                                                              # 0 issues
cd core; go run ./cmd/specrune specs --check                            # 通过
```

均为真实执行，无跳过新增（那 1 条是既有的 Windows 无 POSIX 信号语义跳过）。

## 风险文件 / 回滚点

- `npm/cli/lib/installer-core.mjs` 的 `parseArgs`：归一化后 `rest` 语义必须与显式 install 完全一致，
  否则 `--developer` / `-g` / adapter 专属选项会错位。已由 parse 与 main 两层测试覆盖。
- 提示行位置在互斥检测之前，属于刻意——冲突时也要看到 scope 与目标目录。
- 回滚：整任务单分支 revert；文档四处随代码一起回退。

## 偏差记录

- 原计划用 `specrune-implement` 子代理执行，子代理启动即报 `Failed to execute statement` 且未产出改动；
  改为主会话直接实现，测试由主会话亲自执行。
