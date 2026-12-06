# 设计：第二轮注释清理

> 归档说明（2026-12-06）：`proof/…` 指的脚本、清单与登记簿随任务过程产生，按用户裁定不入库；下文这些路径是过程记录，不是可打开的文件。

## 1. 一条注释怎么判

对每条注释按顺序过四步：

0. 命中保留清单的硬标记（`req:`、`ponytail:`、TODO、指令、JSDoc 的 `@` 行）→ 该行不动。带 `@` 的 JSDoc：`@` 行逐字保留，说明文字只删不加（追加范围放宽，2026-12-06）。
1. 取候选删除句的特征片段（8–12 个连续汉字或标识符，不含标点），grep `.specrune/spec`、`docs`、`README.md`、`plugins/*/README.md`、`npm/cli/README.md`、`.agents/skills` → 命中则不动。
2. 问「删掉它，下一个读者会做错什么改动？」答得出具体错误 → 保留；答不出 → 进删除清单。
3. 删除粒度取能删的最大者：整行 → 整句 → 从句 → 词。删后剩余的话仍然为真且通顺，标点跟着被删的从句走（不剩「；。」）。拿不准就保留。

三类长注释的典型处理：

| 注释类型 | 留 | 删 |
|---|---|---|
| 包注释 / 文件头 | 约束、实测依据、策略 | 「此前如何、某任务改成了什么」的来历 |
| 函数 doc | 导出符号首句；边界条件、副作用、出错条件 | 过程复述、向评审者自证的说理 |
| 测试 doc | 锁住什么行为、对应哪条 `req:`、刻意不覆盖什么、防的是哪个 bug | 夹具 → 调用 → 断言的流程复述、评审轮次经过 |

追加范围（用户 2026-12-06：「和代码对不上的注释也还不如废话，一定要删掉」）另加一步：把注释的声称逐句对照代码——说反了、点了不存在的名字、描述了已退役的对照物、挂在错的函数上，都算对不上。对不上的句子删（粒度同上，只删不改）；只是不够精确、在调用方取值范围内成立的，留。挂错位置但内容为真的 doc 不算废话，原文搬到所属函数旁（`moves.jsonl`）。注释与代码冲突而注释更像对的，是代码缺陷：注释照删，代码不动，进「疑似代码缺陷」清单交用户裁决。

## 2. 证明工具（`proof/`）

| 文件 | 做什么 |
|---|---|
| `gen-units.mjs` → `scope.txt`、`units/U01..U41.txt`、`units.md` | 按大小装箱生成范围清单与派单清单；单元之间文件不重叠 |
| `gotoks.go` | stdin 读 Go 源，输出 (tok, lit) 序列（跳过注释）；带 `comments` 参数导出注释区间。按需编译到 `proof/.bin/`（不入库） |
| `stripjs.mjs` | 自写 JS/TS 剥离器：代码态按空白切 chunk（字符串、模板字面量内部空白原样保留），切出注释区间；另供 YAML 去注释。`stripjs.test.mjs` 11 个用例 |
| `prove.mjs` | 一条命令跑全部检查并产出删除日志：`node prove.mjs --unit Uxx`（只查该单元里改动过的文件） |
| `mutate.mjs` | 守卫自检：在 master 的临时 worktree 上逐个施加变异，证明该红的红、该绿的绿；结果写 `mutation-report.md` |
| `quoted.txt` / `quoted-allow.txt` | 被规范、文档引用的注释原文清单 / P4 放行清单 |
| `p1-allow.txt` / `p3-allow.txt` | 追加范围开的两条窄口：跨行并句（P1 逐行配对表达不了，P2 仍验）、`req:` 行内删掉一句假话（标记集合必须逐字不变） |
| `move-comment.mjs` + `moves.jsonl` | 挂错位置但内容为真的 doc 原文搬到所属函数旁（`--edit` 允许删减，`--tail` 允许在块末补回本文件别处被删、为真的整行，登记为 `extra`）；守卫按登记簿验证「master 那几行确实是注释、附加行是本文件某条被删注释的删减、现在逐字落在锚点旁」，日志里记成搬移而不是删除 |
| `codecites-shift.mjs` | 第二轮以后用的行号指针重算：以指定提交为基线（`--base`），`reanchor.mjs` / `reanchor-bare.mjs` 同样接了 `--base` |

`prove.mjs` 的检查项：

| 项 | 查什么 | 判定 |
|---|---|---|
| P0 范围 | `git diff --name-status master` 对照 `scope.txt` | 全是 `M` 且在清单内；`core/ npm/ plugins/ .github/` 下不得出现范围外的改动或新文件 |
| P1 逐行 | diff 里每个被删行是注释行（或是跟着注释一起删的空行）；每个新增行是从同一 hunk 的某个旧行删减而来 | 全部符合 |
| P1 代码等价 | Go：(tok, lit) 序列相同且 `gofmt -l` 无输出。JS/TS：chunk 序列相同（`.ts` 先 `stripTypeScriptTypes`）且 `node --check` 通过。YAML：去注释后逐行相同 | 全部相同 |
| P2 只删不加 | 按 hunk 把新注释配回旧注释；每条新注释（去空白、去空 `//` 行）必须是对应旧注释并集的子序列；带 `/**` 或 `@tag` 的注释：`@` 行齐全，说明文字同样必须是旧注释的子序列 | 全部配对且为子序列 |
| P3 硬标记 | `req:`、`ponytail:`、`TODO|FIXME|XXX|HACK`、`//go:`、`nolint`、`eslint|@ts-|istanbul` 的每一旧行在新文件逐字存在且行数相等；`quoted.txt` 的每条片段逐字存在 | 全部存在 |
| P4 引文体检 | 每个被删片段切成 8 字 gram，查 `.specrune/spec`、`docs`、`README.md`、`AGENTS.md`、`CONTRIBUTING.md`、`plugins/*/README.md`、`npm/cli/README.md`、`.agents/skills`、`.pi/agents` | 命中即失败，除非列入 `quoted-allow.txt` |
| P5 标记集合 | 两版本全部 `req:<file>#<slug>`、`ponytail:<x>` 的多重集相同（抓被拆断的折行 `req:`）；两份镜像与源文件字节相同 | 相同（镜像不同只警告） |

产出 `deletions-<unit>.log`：按文件列出被删的注释文本，是评审的阅读材料。

剥离器的状态机：代码 / 行注释 / 块注释 / 单引号 / 双引号 / 模板字面量（`${}` 进代码态，用深度栈支持嵌套）/ 正则字面量（由前一个有效 token 决定 `/` 是除号还是正则起始）。文件首行 `#!` 算代码。

守卫的变异验证（`mutation-report.md`，开工前在 master 的临时 worktree 上跑）：

| 变异 | 预期 | 结果 |
|---|---|---|
| 删一整行普通注释、删注释里的第一句 | 通过 | 通过 |
| 改一个代码 token、改一个字符串字面量、改模板字面量内容、函数体内多一个空行 | P1 失败 | P1 失败 |
| 往注释里加字、换掉注释里一个词 | P2 失败 | P1 + P2 失败 |
| 删一行 `req:` | P3 失败 | P3 + P5 失败 |
| 删 `isolateHome` 的理由行（被引原文） | P3 失败 | P3 失败 |

## 3. 分区

41 个单元，清单以 `proof/units.md` 为准（`gen-units.mjs` 按大小装箱：约 4,500 行一箱、注释行不超过 1,300，超过 1,500 行的文件单独成单元）。

| 单元 | 内容 |
|---|---|
| U01–U07 | `core/internal/specrune` 非测试 |
| U08–U15 | `core/internal/specrune` 测试 |
| U16–U20 | `core/internal/cli` 非测试 |
| U21–U25 | `core/internal/cli` 测试 |
| U26–U28 | `core/internal/mem` 全部 |
| U29–U31 | `plugins/dsh` 非测试 |
| U32–U33 | `plugins/dsh` 测试 |
| U34–U35 | `plugins/{pi,opencode,claude,codex}` 非测试 |
| U36–U39 | 四个插件的测试 + `npm/**` |
| U40 | `core/internal/{ui,jscompat,tracker,ipc}` + `core/cmd` |
| U41（主会话） | 五个 YAML + 镜像同步 |

单元之间文件不重叠，可并行。

## 4. 执行顺序

1. 开分支，写证明脚本，跑变异验证。
2. 分波派单，每波 7 个 worker 并行（`acp_delegate` → `worker`，读 `.pi/agents/specrune-implement.md` 与本任务的 prd / design / implement）。一波回来主会话逐单元跑 `prove.mjs --unit Uxx`，不过的单元退回修；通过的单元一个提交。
3. 全部落地后：镜像同步、`task pr`、规范行号重锚 + 修正两处与代码不一致的引文（`docs(spec):`）、`specrune specs --check` 前后对比。
4. 评审：`reviewer` 读 `deletions.log`（只有被删文本），按判据挑不该删的，抽样回看上下文；开项回修，直至清零。

worker 的自检 = 对自己改过的 Go 文件跑 `gofmt -l` + `node prove.mjs --unit Uxx`，不跑全量测试——全量门禁由主会话在每波之后统一跑。

## 5. 行号重锚

对 29 处引用：`git diff -U0 master -- <文件>` 得到每个 hunk 的旧行 → 新行偏移；取 master 版本被引行的内容，在工作区定位同一内容（被引的是代码行，清理不会改它）；写回新行号。`specs --check` 前后对比，错误与警告数不得增加。

## 6. 备选方案

- 用 linter（revive、godot 之类）自动找废话：否——查的是形式（句号、首词），不是「读者会不会做错改动」。
- 引 acorn / typescript 解析 JS：否——仓库零依赖，自写剥离器 + 语法检查 + 变异自测足够，脚本随任务入库可复用。
- 沿用 PR #140 的整条删除粒度：否——剩下的废话主要在从句里，整条删会连约束一起删。
- 测试文件不进范围：由用户裁定（见 prd Open Questions）。
