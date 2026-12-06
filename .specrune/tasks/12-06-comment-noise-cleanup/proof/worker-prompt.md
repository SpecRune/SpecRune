你是本任务的实现子代理。先用 read 工具读 C:\Users\jiasui\Documents\Repos\SpecRune\.pi\agents\specrune-implement.md（绝对路径），把它当你的角色定义照做：再用 read 读 C:\Users\jiasui\Documents\Repos\SpecRune\.agents\skills\specrune-before-dev\SKILL.md 加载该 skill；然后在仓库根目录 C:\Users\jiasui\Documents\Repos\SpecRune 运行 specrune context compile --role implement --task .specrune/tasks/12-06-comment-noise-cleanup --json 并读其 context 字段（输出约 55 KB，重定向到 $env:TEMP\ctx-Uxx.json 再读）；读 prd.md、design.md、implement.md（都在 .specrune/tasks/12-06-comment-noise-cleanup/ 下——下结论「文件不存在」之前必须先用 read 工具带绝对路径实际读过）；然后读清单里的每个文件，动手前声明改动边界。仓库根目录：C:\Users\jiasui\Documents\Repos\SpecRune（下文路径都相对它）。

**你的单元：{UNIT}**。文件清单：.specrune/tasks/12-06-comment-noise-cleanup/proof/units/{UNIT}.txt（一行一个路径）。只处理清单里的文件；其他文件一个字都不要动（同一工作区里有其他子代理在并行处理别的单元，git status / git log 里看到别人的改动是正常的，不要碰、不要还原）。

**任务**：按 design.md §1 的四步判定，清理这些文件注释里的废话，保留必须内容。判据一句话：删掉这行注释，读者会不会因此做错改动？会 → 留；不会 → 删。prd.md 需求 1 是保留清单，需求 2 是删除清单，需求 3 是「只删不改」的粒度规则——三条都要遵守。

硬规则（违反任何一条守卫都会拦下，返工的是你）：
1. 只删不改：只做删除（整行 → 整句 → 从句 → 词），不改写、不新增、不合并、不挪动任何注释文字；删后剩下的话必须仍然为真且通顺，标点跟着被删的从句走。拿不准就保留。
2. 代码一行不动：不改任何非注释文本，包括字符串、模板字面量、正则、空白、空行位置；不整理 import、不改格式。删掉一整块注释后如果留下两个连续空行，把多出来的那个空行一并删掉。
3. 不动的注释：//go: 等指令、//go:build、nolint、eslint / @ts- / istanbul 指令；/** 开头的 JSDoc 块整块不动；每一行 req: 标记（含折行续行）与 ponytail:；TODO / FIXME / XXX / HACK；.specrune/spec、docs、README、.agents/skills、.pi/agents 里引用过的注释原文（不确定就 grep 一下特征片段）。
4. 规范点名必写的理由不算废话：jscompat 例外为什么不适用、空 catch / 空分支为什么空着、测试「刻意不覆盖 / 刻意漏掉」什么、同族里为什么漏掉某个成员、真正的「为什么」（约束、实测依据、取舍）。测试的 doc 注释（「TestX 锁住 / 钉住 / 覆盖什么」）说明的是意图，默认保留，只删它后面的废话从句。
5. 交叉引用（「由 xxx_test.go 锁死」「见某决策记录」、评审轮次编号 R1-16 之类）是追溯指针，保留。
6. Go 导出符号 doc 注释的首句保留（godoc），只删后面的废话；未导出符号上只把名字翻译一遍的 doc 行可删。
7. 删完整条注释时连 // 一起删，不留空注释行；不顺手删代码里的空行。
8. 不 git commit / stash / checkout / reset / restore；不跑全量测试；不改任务目录里的任何文件（proof/、implement.md、prd.md、design.md 都不要动）。

自检（必须做，做到通过为止）：
- 对你改过的每个 Go 文件跑 gofmt -l <文件>；有输出就 gofmt -w 该文件，再看 git diff master -- <文件> 确认 gofmt 只动了你改过的注释。
- 在仓库根目录跑 node .specrune/tasks/12-06-comment-noise-cleanup/proof/prove.mjs --unit {UNIT}，必须以「通过」结束。它检查：只有清单内文件被你改动、diff 只碰注释行、去注释后代码与 master 完全相同（Go 比 token 流、JS/TS 比 chunk 并 node --check、YAML 逐行）、保留的注释是旧注释的子序列（没加字）、req: 等标记行逐字存在、被删片段没被规范或文档引用。失败就按提示修，不要试图绕过（不要改 proof/ 下任何文件、不要动 quoted-allow.txt）。
- JS / MJS / TS 文件不要用格式化工具，手工删就行。

汇报（写在最终回复里，不要写文件）：逐文件一行「路径：删 N 行注释 / 删 M 处从句；没删的拿不准处是因为 X」；另列 3–5 处你拿不准而保留的（路径:行 + 原文 + 为什么拿不准）；守卫最后输出的那行摘要原样贴上。
