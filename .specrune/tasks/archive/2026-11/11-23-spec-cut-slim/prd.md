# 本仓减重：抽掉事实清单、合并拆分文件、符号名改路径

## Goal

按「只写源码答不了的东西」的新写法清理本仓 `spec/`：把 L3 源码事实（命令表、签名、字段清单、
计数、测试名）改成指路径；把因触达预算上限而拆出的「纯搬运」文件并回；把注入单文件预算降到
能长期自限的水平。目标不是一次性瘦到某个数字，而是让「再写一条源码事实」这件事在门禁上立刻
付代价。

## Confirmed Facts

- 现状 48 文件 / 713.5 KB / 10,642 行；21 份超过 16 KB，11 份超过 24 KB（最大
  `consistency.md` 31.7 KB，贴着 32,768 B 的默认预算）。
- 表格型内容占比最高：`backend/cli-command-surface.md` 126 行表格、`backend/ipc-protocol.md` 85
  行、`backend/injection-chain-impl.md` 93 行、`backend/jscompat-primitives.md` 94 行、
  `backend/memory-guidelines.md` 72 行、`backend/agent-plugin-contract.md` 67 行。
- 早前实测：1,321 处反引号标识符引用里 57 处（4.3%）指向不存在的符号；35 个 Go 代码块只有
  4 个逐字存在于源码——「抄签名」这件事早就在漂移。
- 门禁只能查到 `file:line` 越界与路径悬空，查不到符号名（`specs --check` 只认反引号路径与
  `req:` 锚点）。这就是「禁止写符号名」的理由。

## Requirements

- 已删除的一刀：`guides/cli-command-inventory.md` 的签名块与根命令表（11,853 → 8,288 B）、
  `cli-commands.md` 里「同步为 21 个」这类计数。
- 每一刀只做一类内容，可单独 review：① 表格型清单退场 ② 纯搬运文件合并 ③ 符号名改路径 ④
  重复段落删除。
- 每刀之后 `specs --check` 与 `go test ./internal/specrune/` 必须绿；引用的锚点一个不许丢
  （删块前先 grep `req:<file>#<slug>`）。
- 预算下调只在全树都达标之后做，且与 CI 同步，不能留一条常红断言。

## Acceptance Criteria

- [x] 第一批：命令清单退场（`guides/cli-command-inventory.md`、`cli-commands.md` 的计数）。
- [ ] 第二批：`backend/injection-chain-impl.md`（31,986 B / 93 行表格）与 `cli-command-surface.md`
      的表格型清单退场。**收尾判定（2026-11-23）：一半成立。** `injection-chain-impl.md` 已降到
      24,675 B（附录搬运后 23,097 B 正文），`cli-command-surface.md` 仍 23,222 B、126 行表格
      （退出码全表、输出体积表等）。另一半要么补做，要么改判为契约留正文——见父任务
      `11-23-spec-subtraction` 收尾记录的遗留表。
- [ ] 第三批：`quality-guidelines.md` 与 `npm-distribution.md` 之间的 4 处重复删除（review
      `del_mwsorytg_j672` 已列明行号）。**收尾判定（2026-11-23）：仓里已无重复，但无复核记录。**
      PR #128 正文写「已删」；按标题比对与 40 字以上整行比对，两文件现为 0 重复。未勾是因为
      找不到针对这 4 处的复核记录，下次动这两份文件时顺手确认。
- [ ] 第四批：14 份「纯搬运」拆分文件按内容边界并回主文件。**已裁决不做（PR #128 正文「已知未做」）：**
      合并会把父文件顶回 24 KB 预算之上。留着未勾是提醒「不做」也需要一个显式决定；
      若将来要翻案，先重测合并后父文件的体积。
- [x] 第五批：`DefaultContextInjectionMaxFileBytes` 32768 → 24576（已裁：24 KB）。

## Out of Scope

- 通用方法论类文档（testing/thinking guides）——它们在 `11-23-spec-cut-guides` 里已经删或并。
- 自动分类哪些内容该删：三版启发式分类器都立不住（「其他」始终吞掉 68%），这一刀只能人读。

## Open Questions

- ~~预算钉 16 KB 还是 24 KB？~~ **已裁 24 KB（2026-11-23）**：16 KB 要求 21 份文件全部重写，
  而 11 份超 24 KB 里能被判为「源码能答的事实」的部分清掉后，剩下的多是判断（green 判定、
  豁免判据、写入纪律）——再压只能删判断。四个超限主题按主题边界拆成独立文件解掉。
