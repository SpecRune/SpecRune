# 插件 bin 无参默认安装

## Goal

让「装完 npm 包」和「装进宿主」之间不再需要用户记住第二条命令。用户执行
`npm i -g specrune-opencode && specrune-opencode` 即完成安装；`-h` / `--help`
仍是查看用法的唯一入口，不写盘。

## Confirmed Facts

- 无参数当前只打印帮助：`npm/cli/lib/installer-core.mjs:684` 把 `argv.length === 0`
  解析成 `help = true`，`main`（同文件 `:2195`）随后直接返回 0，不执行任何安装动作。
- 五个 adapter 都通过同一个 `createInstaller(adapter)` 复用解析与 `main`，因此一处
  改动对五个宿主同时生效：`plugins/opencode/src/install.mjs:236`、`plugins/pi/src/install.mjs:563`、
  `plugins/claude/src/install.mjs:870`、`plugins/codex/src/install.mjs:875`、`plugins/dsh/src/install.mjs:1230`。
- `defaultScope` 现状：opencode / pi / claude / codex 为 `project`，dsh 为 `global`
  （见各自 adapter 定义，行号同上）。
- 无参若走 `install`，会命中 `resolveAutoMode`（`npm/cli/lib/installer-core.mjs:942`）：
  project 已装则沿用 project，global 已装则沿用 global，两者都没装才落到
  `defaultScope`。这比「无参 = 强制 defaultScope」更安全，重复执行不会改变既有选择。
- `install` 已有完整的冲突检测（另一 scope 已安装时非 0 退出）、`--dry-run`
  只打印计划、`--force` 覆盖前备份、缺 `.specrune/` 自动 `init`，无参不需要另建路径。
- 现有测试只覆盖显式 `--help`（`npm/cli/test/installer-core.test.mjs:190`），
  没有任何断言锁住「无参数 = 帮助」这一行为，改动不会打破已有测试。
- 五个插件 README 与根 README 都把用法写成 `<命令> install`，需要同步。

## Requirements

- R1：无参数等价于 `install`，scope 由 `resolveAutoMode` 决定（而非硬编码
  `defaultScope`），其余可选项取默认值。
- R2：无参数安装前先输出一行计划提示，包含最终 scope 与目标目录，并提示
  `--dry-run` 可预览；提示不能替代正常安装输出。
- R3：`help` / `-h` / `--help` 行为不变：只打印用法、退出 0、不写任何文件。
- R4：无参数路径与显式 `install` 在所有守卫上一致：另一 scope 已安装 → 非 0 退出
  并给迁移指引；`--force` 语义不变；`--dry-run` 语义不变。
- R5：同步 `README.md` 与五个 `plugins/<adapter>/README.md` 的安装示例为
  `npm i -g <包> && <命令>`，并保留「显式 `install` 仍可用」的说明。
- R6：在 `.specrune/spec/backend/npm-distribution.md` 记录分界：Go 主 CLI 无参数 =
  打印帮助；Node 安装器无参数 = 执行默认安装。避免后续把两条规则混为一谈。

## Acceptance Criteria

- [x] `installer-core.test.mjs` 新增：`parse([])` 返回 `command === "install"`
- [x] `installer-core.test.mjs` 新增：`main([])` 在临时目录完成安装并返回 0，产出文件与显式 `install` 一致
- [x] `installer-core.test.mjs` 新增：`main([])` 在 project + global 同时存在时非 0 退出，错误文案与显式 `install` 相同
- [x] `installer-core.test.mjs` 新增：`main([])` 输出包含最终 scope 与目标目录，且提示 `--dry-run`
- [x] `main([])` 不写盘：用 `--help` / `-h` 两种入口断言目标目录仍为空
- [x] 至少一个真实 adapter（opencode）的测试覆盖 `main([])`，不只是 fake adapter
- [x] 五个插件 README 与根 README 的安装示例已同步，`doctor` 无新增告警
- [x] `task npm:test` 全绿

## Out of Scope

- 不改 Go 主 CLI 的无参数行为（`specrune` 无参数仍打印帮助）
- 不改任何 adapter 的 `defaultScope`，也不改 global / project 冲突语义
- 不加 `postinstall`（pnpm 10 默认禁脚本，且属于反模式）
- 不做 `specrune host install` 一键命令（独立子任务 `11-25-host-install-command`）
- 不改插件包与 CLI 的补装关系

## Open Questions

- 无参数安装的提示应该走 stdout 还是 stderr？建议 stdout，与安装报告同流，便于日志留存。
- 无参数是否允许额外透传参数（例如 `specrune-opencode --dry-run`）？建议允许：
  参数不以 `install` 开头但都是合法选项时，按无参 install 解析。
- DSH 无参安装是否沿用 `--home` / `--profile` 缺省值？建议沿用，不新增必填项。
