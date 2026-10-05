# --json 绕过 internal/ui 加测试锁

## Goal

给「`--json` 输出不接触样式层」这条纪律加测试锁。`cli-command-surface.md` §3
明记它**无任何测试锁**——纪律存在，机制不存在。

## 已核实的事实

`internal/ui` 的硬约束是：含样式的输出必须经 `Env` 出口，业务代码不得手写
ANSI 转义、不得 `fmt.Print` 到原始流——**降级剥离发生在出口处**，绕过它就会
把转义序列漏进管道。

实测：`internal/cli` 下 `boolFlag("json")` 的检查点共 **34 个**，
相关测试 **0 条**。每个检查点都在自己的 `return` 分支里 `printJSON` 或原始
`Fprintln`，全靠作者记得。

后果：`--json` 输出被 ANSI 染色后，下游解析器拿到的是脏数据——
而 `--json` 的用途正是给 agent / CI 消费。

## Requirements

- **R1**：加测试锁住「`--json` 路径的输出不含 ANSI 转义序列」。
- **R2**：覆盖须**表驱动列全**同族形态（34 个检查点逐一断言），
  不是抽一两个代表。漏掉的检查点等于没锁。
- **R3**：断言点是**实际输出**（跑命令看字节），不是「某分支调用了 printJSON」。
- **R4**：若某检查点当前确实漏了样式出口，本任务修它——
  测试会先红，那正是本任务要暴露的。

## Acceptance Criteria

- [ ] 新测试覆盖全部 `--json` 检查点（数量与实测的 34 一致或说明差异原因）
- [ ] 反向验证：临时让某个 `--json` 分支走样式出口，对应用例必红
- [ ] 测试断言实际输出无 ANSI，不是断言函数调用
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`specrune spec check` 过

## 明确不做

- 不给 `mem` 接 `internal/ui` 样式出口（那是**一致性缺陷**，
  已归档的 `cli-help-surface` 任务明确划出范围；本任务只锁 `--json` 不带样式）
- 不改 `internal/ui` 的实现
- 不减少检查点数量

## Notes

- 本条已记入 `index.md` 的疑似缺陷表，修复后应更新该表指向。
- 检查点数量以动手时重新 `rg` 的结果为准——**34 这个数字本身可能已变**。
- 相关 spec：`cli-command-surface.md` §3、`ui-guidelines.md`（`Env` 出口契约）。