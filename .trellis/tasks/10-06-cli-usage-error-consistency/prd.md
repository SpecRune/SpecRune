# CLI 用法错一致性：--mode 未知值与 session 子命令清单

## Goal

补两处「用法有误须一次自我纠正」的纪律缺口。agent 撞到这两处时，
当前既不报错、也不告诉它正确的用法，只能靠猜。

## 已核实的事实

**缺口 1——`context --mode` 未知值静默落 default。**
`core/internal/cli/context.go:27-29` 取 `mode` 后**无任何校验**，
直接进 `renderSessionMode` 的 `switch mode`，`default:` 分支按 default 渲染。
后果：白付一次 git 采集（本仓实测 `BuildSessionContext` 净成本约 372ms），
且用户拿到一个**看似正常实则错误**的结果。而退出码契约规定
「用法有误 = 2」，此路径返回 0。

**缺口 2——`session` 未知子命令不附清单。**
`core/internal/cli/session.go:35` 是 `usagef("未知的 session 子命令: %s", sub)`，
不带可用子命令列表。对照 `task.go:77`（附 `strings.Join(taskSubcommands, ...)`）
与 `misc.go:469`（附 `strings.Join(snapshotSubcommands, ...)`）——
后两者都遵循「一次报错完成自我纠正」纪律，`session` 没有。

## Requirements

- **R1**：`context --mode` 对未知值返回用法错（退出码 2）并列出全部 7 个合法值
  （`default` / `stable` / `volatile` / `split` / `record` / `packages` / `phase`）。
  校验位置须在 `requireRepo` **之前**（用法校验先于环境校验是本仓硬约束）。
- **R2**：`session` 未知子命令的报错须附全部子命令名，
  清单须**从生产代码派生**而非硬编码（照 `rootSubcommandGroups` 的做法——
  本会话刚在 `parity_test.go` 立过这条规矩：硬编码清单加漏一条就是静默盲区）。
- **R3**：两处都须有测试锁定「退出码是 2 而不是 0」——
  退出码是这个工具对 agent 的唯一机器可读契约。

## Acceptance Criteria

- [ ] `context --mode bogus` 返回退出码 2，报错列出全部 7 个合法值
- [ ] `context --mode stable` 等合法值行为不变（逐值实测）
- [ ] `context` 不带 `--mode` 仍正常落 default、退出 0
- [ ] `session bogus` 的报错含全部子命令名
- [ ] 用法校验发生在 `requireRepo` 之前（在无 `.trellis/` 的目录里
      `--mode bogus` 仍报用法错而非「不是 SpecRune 项目」）
- [ ] 反向验证：临时去掉 R1 的校验，用例必红
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`specrune spec check` 过

## 明确不做

- 不动 `ShouldSkipBreadcrumb` 的匹配语义（已归档 `cli-help-surface` 任务的明确边界）
- 不改 `--mode` 的渲染语义（`renderSessionMode` 是 split 渲染的唯一实现，
  已归档的 `trellis-internal-utils-dedup` 刚把它固化）
- 不扩到其他命令的未知子命令报错（task / mem / snapshot 已合规）

## Notes

- 本条已记入 `index.md` 的「本仓记录在案的疑似缺陷」表（两行），
  修复后应更新该表指向。
- `context --mode` 的 7 个合法值以 `renderSessionMode` 的 `switch` 为准——
  **从那里派生**，不要另抄一份。
- 证据行号以任务创建时为准，动手前重新 `rg` 核一遍。
- 相关 spec：`cli-command-surface.md` §3/§4（退出码映射、未知子命令纪律）、
  `injection-chain.md` §3（`--mode` 七个值）。