# plugins 注释清理：删文件头大段说明、过时废话与 req: 引用标记

## Goal

把五个宿主插件的 17 个非测试源文件（12,865 行，约 2,800 行带注释）里的注释，按 `quality-guidelines#comment-doc-conventions` 清到只剩「删掉就会让人做错改动」的那部分：文件头说明块压到至多一句，复述代码、过程叙述、与代码对不上的句子删掉，注释里的 `req:` 引用标记全部摘除。全程只删注释不改代码，由机械证明兜底；两份安装产物镜像同步；规范里对被删句子的引用同批修订；经 PR 合入 master。

服务对象是下游仓库里要读、改这些插件源码的开发者与 Agent：他们打开文件应先看到代码，而不是一大段说明。

## Confirmed Facts

- 判据权威：`.specrune/spec/guides/quality-guidelines.md:240-255`——非必要不写注释；只解释为什么；「之前 / 原来 / 不再」的过程叙述不进注释；注释与代码对不上一定删，挂错位置但为真的搬回所属函数；规范引用了被删句子时同批改规范。
- 依赖面已在 master `b9c685e4` 上实测，见 `research/comment-deps.md`：
  - 17 个文件，注释里 `req:` 标记 89 处；文件头目前 2–18 句（`extension.ts` 18 句、`plugin.ts` 13 句、`plugin.js` 11 句）。
  - 测试按字面量取源码的只有 7 处锚点（`client.js` 6 处、`extension.ts` 1 处身份句）；全量剥掉注释后除这 7 处与镜像一致性外没有任何测试变红。
  - 安装器、构建、Go 侧都不消费这些注释；唯一硬依赖是两份必须逐字节同步的镜像（`core/internal/specrune/agents_consistency_test.go:451-454`）。
  - `.specrune/spec/injection-runtime.md:214`、`:334-335` 把 `plugins/opencode/src/plugin.ts` 文件头（清理前第 15-16 行）的声明句列为证据（写作「插件 `:20`」）。
- 上一个任务 `12-06-comment-noise-cleanup` 已用同一套做法清完 Go 侧注释：只删不改 + 证明脚本 + 评审只看删除日志。

## Requirements

- R1 只删不改：改动只落在注释里，字符串、模板字面量、正则、代码一个字符不动；注释里的最小删除单位是词，不新增词、不改写；删后剩下的句子通顺且为真，拿不准就保留。
- R2 文件头至多一句：第一条语句之前的注释块（shebang 之后）终态至多一句，留身份句或适配器分工句，可在留下的句子里删从句。其余句子逐句处置：为真、同文件代码旁没有、规范也没写的约束 / 实测依据 / 权衡，原文逐字搬到它约束的声明或语句旁；规范或 README 已写的删；复述代码、过程叙述、历史叙述、自证清白的删；与代码对不上的删，并记下代码实际怎样。
- R3 正文注释逐句判：复述下一行代码、变更历史、向评审者自证、测试过程复述、与代码对不上的删；解释为什么且删掉会让人做错改动的留。`ponytail:` 段、TODO / FIXME、lint 指令不碰；带 `@` 标签的 JSDoc 行只许删描述里与代码对不上的括号夹注（标签和其余描述不动）；函数 doc 的首句保留。
- R4 `req:` 标记归零：89 处全删，连同只为它存在的括号、并列的 ` / `、前导的「见 / 的 / 依据」；整行或整句只是指针的删整行整句；承载约束的句子只摘标记。
- R5 测试锚点与硬标记逐字保留：`research/comment-deps.md` A 表 7 处字面量、全部 `#region` / `#endregion` 标记。
- R6 镜像同步：`.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts` 清理后与源文件逐字节相同。
- R7 规范同批修订：证明脚本 P6 列出的 `plugins/...:行号` 引用逐条重锚，只改数字；`injection-runtime.md:214`、`:334-335` 按声明句的去向重锚或改证据表述；`specrune specs check` 通过。
- R8 机械证明与可审查的删除日志：每个单元交付前跑 `node .specrune/.runtime/comment-cleanup/prove.mjs --files <文件…>` 全绿；每个被删片段在删除日志里带旧行号、原文、处置类别，搬移记起止位置；评审只看日志与 diff。日志与脚本不入库。
- R9 测试全过：Go 全量（`-count=1`）、npm 单测、插件测试、WSL 下单独跑的 `wizard-chain.test.mjs`、lint。

## Acceptance Criteria

- [x] AC1（R1、R4）`node .specrune/.runtime/comment-cleanup/prove.mjs --selftest` 全部用例 ok（评审过程中从 21 例加到 37 例）；`node .specrune/.runtime/comment-cleanup/prove.mjs --tree-based .specrune/tasks/12-07-plugins-comment-cleanup/review.md` 全量跑输出 GREEN（评审台账按工作树计行号，`--tree-based` 是终审加的；其余文档仍按 master 基线重锚）。（Round 5 复核 2026-12-08 14:28：selftest 37 ok / 0 FAIL；全量 193 行 RED 0，P6 统计 已重锚 8 / 随句删除 2 / 重锚后新写 8 / 按工作树计 37；四个变异在仓库外副本上各自变红）
- [x] AC2（R2）17 个文件文件头至多一句（证明脚本 P7）。（P7：17 个文件文件头合计 90 句 → 17 句，每个文件一句）
- [x] AC3（R4）17 个文件注释里 `req:` 计数均为 0（证明脚本 P3）。（P3：注释里 `req:` 82 行、89 处 → 0；两份镜像同样为 0）
- [x] AC4（R5）7 处锚点字面量与全部 `#region` 标记逐字在；`ponytail:`、TODO / FIXME、`@` 标签行无丢失。（P0 硬标记与测试锚点逐字在；Round 2 另用独立脚本抠掉注释后逐字节比较「新 = 旧删片段」，15 个文件全同）
- [x] AC5（R6）两份镜像与源文件逐字节相同（证明脚本 P5），`agents_consistency_test` 绿。（P5 ok ×2；`cd core && go test -count=1 ./...` exit 0，2026-12-08 14:41）
- [x] AC6（R9）`cd core && go test -count=1 ./...`、`task npm:test`、`task plugins:test`（在 WSL 干净 PATH 下跑：面板测试依赖 `#!/bin/sh` 假命令，Windows 原生必败）、WSL 干净 PATH 下 `node --test plugins/dsh/test/wizard-chain.test.mjs`、`task lint` 全过。（终稿提交前在最终树上重跑，2026-12-08 14:35–14:42：go test exit 0；npm:test 161 例 160 过 1 跳过；plugins:test opencode 40、pi 70、dsh 94/97、面板 107/107、claude 46、codex 51，0 失败；wizard-chain 12/12；lint 0 issues）
- [x] AC7（R7）P6 列出的行号引用全部重锚，`injection-runtime.md:214`、`:334-335` 的证据表述按句子去向改好，`specrune specs check` 通过。（P6 ok；两处规范改动随本提交；`specrune specs check` exit 0，2026-12-08 14:32）
- [x] AC8（R8）specrune-check 评审只看删除日志与 diff，blocker / major 清零。（五轮：Round 1 red → Round 2 red → Round 3 green → Round 4 超时未完成 → Round 5 green；台账 `review.md` F1–F73，5 条 major 全部 fixed 并复核）
- [ ] AC9 PR 里没有 `.specrune/.runtime/` 路径（日志与脚本不入库）；PR 合入 master。（前半已核：`.runtime/` 在 `.specrune/.gitignore:10`，改动路径里没有它；后半「合入 master」随 PR 合并完成，归档时还没发生）

## Out of Scope

- 测试文件里的注释；`plugins/` 下的 README、skills、agents 说明、prompts；`npm/`、`core/` 源码（Go 注释已在 `12-06-comment-noise-cleanup` 清理）。
- 改写、精简、新增注释；借机改格式、改代码、改测试。
- 给 Taskfile 补 `wizard-chain.test.mjs`；加守卫测试禁止 `plugins/` 再写 `req:`——收尾时作为建议提给用户。
- `.specrune/tasks/archive/` 历史文档里的行号引用。

## Open Questions

无。文件头留下的那一句偏长时，按 R1「拿不准就保留」处理，评审不因此打 major。
