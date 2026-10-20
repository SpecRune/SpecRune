# 清掉硬约束速览的 §N 章节号引用，换成 req: 锚点

## Goal

index.md 硬约束速览里的跨文件位置引用用「§N」章节号——纯文本、`specs --check` 校验不到，
已实测漂移（第 5 条差一）。全部换成 `req:<file>#<slug>` 锚点，让机器校验可达性，一次清完。

## Confirmed Facts

五处 §N 引用逐一核实过的真实指向：

| 速览条 | 现文 | 真身（已核） | 改为 |
|---|---|---|---|
| 第 5 条 | memory-guidelines.md §5 | 写禁令在 `## SQLite 只读读取器 {#sqlite-reader}`（memory-guidelines.md:139，§5 实为 JSONL 解析节——差一） | req:backend/memory-guidelines#sqlite-reader |
| 第 6 条 | ipc-protocol.md §7 | 微缓存/熔断数字在 `## 微缓存与熔断数字在 TS 侧，不在 Go 侧 {#cache-breaker-numbers}`（ipc-protocol.md:211，§7 实为帧循环节——同样差一，登记时的猜测被证实） | req:backend/ipc-protocol#cache-breaker-numbers |
| 第 8 条 | cli-command-surface.md §3 | json 测试锁在 `## --json 绕过样式层 {#json-bypass-discipline}`（cli-command-surface.md:24） | req:backend/cli-command-surface#json-bypass-discipline |
| 第 9 条 | cli-command-surface.md §5 | 退出码表在 `## 退出码映射全表 {#exit-code-table}`（cli-command-surface.md:64） | req:backend/cli-command-surface#exit-code-table |
| 清单行 16 | platform-registry「契约 §3.6」 | DSH 受管块契约是 `## 契约 {#contracts}` 的第 6 条（platform-registry.md:54/71），无更细锚点 | req:backend/platform-registry#contracts |

- 同文引用纪律（2026-10-20 追加于本文件「贯穿全文要求」第 1 条）：跨文件位置引用用 `req:` 锚点，不用 §N。
- 疑似缺陷节（#suspected-defects）首条登记的正是这笔账，含「修复后此行需同步更新」的预告。
- core/ 的 Go 注释零 §N 引用（前一轮已核）。

## Requirements

- R1 上表五处引用改为 `req:` 锚点；行文里锚点前保留一句「在哪」的语义（如「写禁令」），
  不裸放 `req:` token——读者不点进去也该知道指向什么。
- R2 疑似缺陷节首条改写：缺陷已清，登记行改为一句话墓碑（清于何任务、§N 类引用为何禁用），
  「当前无未修」状态恢复成立。
- R3 不动任何目标文件的锚点与正文；本任务只改 index.md 一个文件。

## Acceptance Criteria

- [x] index.md 中 `§` 引用只剩墓碑历史引述与规则句本身（check 逐处核过），速览与清单正文零 §N 跨文件引用
- [x] 五处新 `req:` 引用全部被 `specs --check` 解析（真错误 0，30 条均为 path-example 提示类）
- [x] `TestSpecCheckGateSpecFilesFitMaxFileBytes` 通过；index.md 改后 15797 B < 30720 B

## 执行记录

- 实施代理按 PRD 表逐处替换 + 墓碑改写，只动 index.md。
- check 代理复核全过，并修复一处实施残留：第 5 条替换时旧行「……数据损失。见」未删净形成重复句，已改为干净收尾文本（L132–135）。
- 第 6 条登记时的「疑似差一」被证实：ipc-protocol §7 实为帧循环节，微缓存/熔断数字在 §8（#cache-breaker-numbers）。

## Out of Scope

- 不修 memory-guidelines / ipc-protocol 等目标文件自身的任何内容。
- 不清理 `.specrune/tasks/` 与会话记录里的历史 §N 引述（历史记录不追改）。

## Open Questions

- 无——五处映射都已逐一对过目标文件的实际锚点，无猜测。
