# CLI 帮助面：help 短路缺失与根帮助漂移

## Goal

让每个命令的 `--help` 真的打印帮助（而不是开始执行），并让根帮助覆盖全部分发
switch 里的命令、别名与选项——根帮助是 agent 从零起步的**唯一入口**。

## 背景：三个独立缺陷，其中一个是实测出来的

### 缺陷 1（实测）：`specrune update --help` 会开始更新

```
$ specrune update --help --dry-run
SpecRune Update
════════
项目版本: v0.4.3-38-g943e2d8
工具版本: v0.4.3-46-g96e8726
扫描改动...
```

**没有打印任何帮助，直接进入更新流程。**（本次实测带 `--dry-run` 兜底，未写盘。）

根因：`lifecycle.go:104` 的 `parseArgs` 把 `--help` 当普通未知 flag 吞掉，
`cmdUpdate` 全程 `grep '"help"'` → 0 命中，没人读它。

全仓 help 短路只有 5 处（`cli.go:81` 根 / `mem.go:57` / `misc.go:296` /
`session.go:31` / `task.go:33`）。**缺失的 8 个**：
`update`、`uninstall`、`ablate`、`restore`、`init`、`context`、`inject`、
`packages`/`specs`。

`upgrade` / `platforms` / `workflow` 走 stdlib `flag` 包，情况略不同——
它们返回 `flag.ErrHelp`，但被当普通错误处理（退出码 1 而非 0）。

### 缺陷 2：根帮助漏 `session log`，而测试是单向覆盖

| 源 | 内容 |
|---|---|
| 实现 | `session.go:29-30` `case "log": return a.cmdSessionLog(args)` |
| 组帮助 | `session.go:36` 有，`session.go:62-72` 有完整选项段 |
| 资产 | `assets/commands/start.md:20`、`finish-work.md:93` 都在教用户用它 |
| **根帮助** | `cli.go:222-225` **只有 `session record`** |

**为何测试没红**：`help_test.go:38-43` 只断言 `"session"` 作为**子串**出现
——`"session record"` 已经满足。而 `help_test.go:178-182` 对 `task` 组恰恰做了
`strings.Contains(out, "task "+sub)` 的**前缀**精确比对。**同样的测试对 session 组没写。**

### 缺陷 3：根帮助的选项清单不完整

| 项 | 根帮助 | 实际 |
|---|---|---|
| `context --mode` | `default / record / packages / phase`（`cli.go:190`） | 还有 `stable / volatile / split`（`context.go:76-83`）——**恰是逐轮注入真正使用的三个** |
| `update` | 无 `--yes`/`-y`、无 `--json` | 有（`lifecycle.go:104`），且 `lifecycle.go:51-52` **明确建议用户加** |
| `uninstall` | 无 `--json` | 有（`lifecycle.go:574`） |
| `task finish` | 无 `--json` | 有（`task.go:382`） |

`--mode` 少列的三个不是可有可无的：`context.go:126-129` 注释指出只有
stable/split 会落快照——这是注入链的核心机制。

## Requirements

- **R1**：给缺失 help 短路的 8 个命令补 `--help`/`-h` 短路，打印该命令的用法后
  退出码 0。照 `task.go:33-35` 的既有写法，**不要引入新范式**。
- **R2**：`upgrade`/`platforms`/`workflow` 把 `flag.ErrHelp` 映射为退出码 0。
- **R3**：根帮助补 `session log`（含选项），并补上表 3 里的缺失项：
  `--mode` 的 `stable/volatile/split`、`update --yes`、`uninstall --json`、
  `task finish --json`。
- **R4**：给 `help_test.go` 的 session 组补**前缀**精确比对，照抄
  `help_test.go:178-182` 的 task 版写法。**这是本任务能防住复发的关键。**
- **R5**：R4 的测试须覆盖**全部**已实现 help 短路的命令组，
  而非只补 session 一组。

## 明确不做

- 不改 `platforms.go` 硬编码 `ConfiguredPlatformInfos(a.Cwd)` 的问题
  （子目录运行会拿到错误结果、不认 `--repo`）。**这是行为 bug 不是帮助面问题**，
  根帮助 `cli.go:256` 全局宣称「`--repo <路径>` 指定仓库根」那条不属本任务范围。
  若要修，另开任务。
- 不给 `mem` 输出接 `internal/ui` 样式出口（`cli/mem.go` 完全不 import ui）。
  那是**一致性缺陷**（与 `ui/env.go:4-6` 的硬约束冲突），不是帮助面问题。
- 不删 `workflow --marketplace`/`-m`（`workflow.go:32-33,41-43` 离线构建必报错，
  属功能性死代码）。删 flag 是产品决策，不在「修帮助面」范围内。
- 不把 `parity_test.go` 扩到 help 文本方向（属 `stale-asset-references` 任务）。

## Acceptance Criteria

- [ ] `specrune update --help` 打印用法且退出码 0，**不进入更新流程**（须实测证据）
- [ ] 8 个命令 + 3 个 stdlib `flag` 命令的 `--help` 行为一致（打印帮助、退出 0）
- [ ] 根帮助含 `session log` 及其选项
- [ ] 根帮助 `--mode` 列全 7 个值
- [ ] `help_test.go` 有 session 组的前缀精确比对，且**覆盖全部 help 短路组**（R5）
- [ ] 临时从 switch 删一个命令，R4/R5 的测试必红（反向验证，须留证据）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空

## Notes

- **R1 的风险点在写盘**：`update`/`uninstall`/`ablate`/`restore` 都有写盘副作用。
  补短路时必须确认**在进入任何副作用之前**返回，这是本任务最该测的一点。
- 缺陷 1 是本轮**实测**发现的（`update --help --dry-run` 直接进入扫描），
  不是静态审计推断。测试里建议直接断言「无副作用」而非仅断言退出码。
- 相关 spec：`cli-command-surface.md` §14（命令表与根帮助契约）、
  `error-handling.md`（`UsageError` 与退出码 0/1/2 的映射）。
