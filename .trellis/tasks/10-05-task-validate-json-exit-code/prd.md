# task validate --json 有 problems 时返回退出码 1

## Goal

让 `task validate` 的退出码与输出形态无关：有 problems 时 `--json` 与文本路径**都**返回 1，
无 problems 都返回 0。对齐 `specs --check` 已有的契约（需求规格 §12.2 / `context.go:271-272`）。

## 背景：这不是「违反规格」，是「规格从未定义」

`docs/需求规格.md` 里 `rg "validate" | rg "退出码"` **零命中** —— `task validate` 的退出码
语义从未被写下来过。同族的 `specs --check` 在 §12.2 有明文：「有问题 = 1，无 = 0，
用法错 = 2」，且 `context.go:271-272` 的注释把理由写清楚了：**退出码与输出形态无关，
json 也不例外，否则 CI 里 `--json` 会让闸门静默失效**。

现状（`core/internal/cli/task.go:968-994`）：

| 路径 | 有 problems | 无 problems |
|------|-------------|-------------|
| `--json` | `return a.printJSON(...)` → **退出码 0** | 退出码 0 |
| 文本 | `&silentExit{code:1}` | 退出码 0 |

**故障形态要说准**：JSON 载荷里带着 `"ok": false`，判定信息**没被吞**。真实故障是
「退出码与载荷互相矛盾，看错通道的人得到错的结论」，不是「没人看得见的失败」。
因此这**不是当前在 CI 里静默失效的闸门** —— `.github/workflows/` 下没有任何步骤跑
`task validate`。但它是一个闸门命令的退出码语义无人定义，且与同族命令不一致。

## Requirements

- **R1**：`docs/需求规格.md` 追加 `§45`，定义 `task validate` 的退出码契约
  （追加新号，**不重排既有 §N**）。必须写明「退出码与输出形态无关」这条 house rule
  及其理由，并点明 `specs --check` 是同族先例。
- **R2**：`taskValidate` 先算出 `code`（`len(problems) > 0 ? 1 : 0`），`--json` 分支
  打印完载荷后 `if code != 0 { return &silentExit{code} }`。形状照 `specsCheck`
  （`context.go:273-284`）。
- **R3**：无 problems 时 `--json` 仍返回 `nil`（退出码 0）——不得把「有 JSON 输出」
  误当成「有退出码」。
- **R4**：补测试，**同一条 problem 集合下断言两侧退出码一致**（这是本任务的判据，
  不是「json 能跑」）。测试须表驱动覆盖「有 problems / 无 problems」两态 ×
  「json / 文本」两形态共 4 个格子 —— 按 `quality-guidelines.md` 的教训，
  一组同族断言漏改时只测其中一条的测试必然全绿。

## 明确不做

- 不改 `silentExit` 的语义（它「结果已输出、只需退出码」的定义不变）
- 不给 `task validate` 加新参数、新载荷字段
- 不动其他命令的退出码
- 不加 CI 步骤（`ci.yml` 只在 pull_request 触发、master 直推不被拦是**另一件事**，
  已记在 spec 的疑似缺陷表里，不在本任务范围）

## Acceptance Criteria

- [ ] `docs/需求规格.md` 有 §45，且既有 §N 编号未被重排
- [ ] `task validate --json` 在有 problems 时退出码为 1、载荷仍完整输出
- [ ] `task validate --json` 在无 problems 时退出码为 0
- [ ] 文本路径行为**逐字未变**（回归）
- [ ] 测试断言 4 个格子，且断言点是退出码而非输出形态
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空

## Notes

- 分支纪律：当前在 `feat/decision-writeback`，不是 master，可直接改（`quality-guidelines.md`
  「分支纪律」）。规范与代码变更跟随所在分支。
- `specrune spec check` 需通过（§45 新增后不得产生悬空引用）。