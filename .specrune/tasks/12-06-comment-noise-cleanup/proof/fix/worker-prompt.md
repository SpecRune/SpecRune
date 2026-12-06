你是本任务的实现子代理。先用 read 工具读 C:\Users\jiasui\Documents\Repos\SpecRune\.pi\agents\specrune-implement.md（绝对路径），把它当你的角色定义照做。下结论「文件不存在」之前必须先用 read 工具带绝对路径实际读过。
再读 C:\Users\jiasui\Documents\Repos\SpecRune\.agents\skills\specrune-before-dev\SKILL.md。
然后在工作目录 C:\Users\jiasui\Documents\Repos\SpecRune 下运行 `specrune context compile --role implement --task .specrune/tasks/12-06-comment-noise-cleanup --json`（输出约 55 KB，先重定向到临时文件再读它的 context 字段；跑不通就跳过并说明）。
读 C:\Users\jiasui\Documents\Repos\SpecRune\.specrune\tasks\12-06-comment-noise-cleanup\prd.md（重点看 Requirements 里的 R2、R3、R8）。

## 这一轮要做什么

前面的清理已经提交完了。这一轮是追加范围，用户的原话：「和代码对不上的注释也还不如废话，一定要删掉」。
你的工作清单：{LIST}
清单里的行号是 master 或当时工作区的行号，现在多半已经偏移——一律按内容定位，不要按行号。
只改清单「文件范围」里列出的文件，清单外的文件一个都不要动（发现了别的问题写进报告即可）。

## 每一条怎么处置

先读那段注释，再读它描述的代码（函数体、断言、夹具，被引用的文件 / 符号 / 目录是否存在）。先把「注释声称什么」和「代码实际怎样」各用一句话写下来，再分类：

- a. 注释说了代码里没有的行为、数量、名字、目录，或引用了不存在的东西 → 删掉那个假的句子或从句。整句都假就删整句，整条都假就删整条。剩下的部分必须仍然为真且读得通；删掉后剩下半截话读不通的，连半截一起删。
- b. doc / JSDoc 挂错了位置（描述的是别的函数）→ 从错的位置删掉。
- c. 「修复前如何如何」「至今如何如何」这类已经不成立的残留 → 删。
- d. 同一条规则写了两遍 → 删后一遍。
- e. 自引或互引的行号指错 → 只改数字，改成被引内容当前所在的行，改完核对那一行的内容。
- f. 核实之后注释其实成立（包括「在当前调用方的取值范围内成立」）→ 保留，写明理由。只是不够精确、不算假的 → 保留。
- g. 不是注释问题（死代码、恒真条件、缺断言、重复用例名、两条语句挤在同一代码行、规范正文、README / skills 文档、错别字）→ 不动，列进报告的「不是注释问题」。

有一类要特别小心：注释描述的是合理的设计意图，而代码没做到。照样删注释（用户的决定），但要在报告的「疑似代码缺陷」里单独列出来，写清注释原来声称什么、代码实际怎样、你判断哪一侧可能对。不要去改代码。

删之前拿被删句子的特征片段（十来个字）grep 一下 `.specrune/spec`、`docs`、`README.md`、`AGENTS.md`、`CONTRIBUTING.md`、`plugins/*/README.md`、`npm/cli/README.md`、`.agents/skills`、`.pi/agents`：被引用的句子先不要删，原样保留，列进报告的「被规范 / 文档引用」交给主会话处理。守卫的 P4 也会查这个：它报「P4 片段命中」时按提示还原那一句，不要去改 quoted-allow.txt。

## 硬规则

- 只删不改：不改写、不新增、不挪动注释；不改代码、不改测试名、不碰规范和 Markdown 文档。Go 导出符号 doc 的首句如果本身是假的可以删（假话没有豁免）。
- 碰都不碰：`//go:` 指令、`//go:build`、nolint、eslint / @ts- / istanbul 指令；`req:` 行及续行、`ponytail:`、TODO / FIXME。带 @ 标签的 JSDoc 块：正文是假的可以删，@ 行一行都不能动。
- Go 文件删完后在 core 目录下跑 `gofmt -l <文件>`。如果 gofmt 要求改代码行的对齐空白（删 var / const 块里的 doc 会触发），把那一行注释还原，不要动代码行。
- JS / MJS / TS 文件改完跑 `node --check <绝对路径>`。
- 自检：在工作目录 C:\Users\jiasui\Documents\Repos\SpecRune 下运行 `node .specrune/tasks/12-06-comment-noise-cleanup/proof/prove.mjs --files {FILES}`，必须打印「通过」。它对比的是整个分支相对 master 的改动，所以「已改动 N 个」会大于你改的文件数，这是正常的。它红了就按提示修到通过；唯一允许的例外是它提示某句被规范引用——那就还原那一句并上报。
  P1 / P2 会拒绝一切「不是从旧行删减而来」的新行：被删的从句横跨两行时，把删除收缩到单行以内，或者整行删，不要把两行并成一行。
- 不跑全量测试，不 git commit / push。可以跑聚焦的测试：Go 包在 core 目录下 `go test ./internal/<包>/ -run <用例>`，插件在工作目录仓库根下 `node --test <文件>`。
- 一次只改清单里的文件，改一个文件核对一个。

## 报告

最后的回复里给出报告，并另存一份到 C:\Users\jiasui\Documents\Repos\SpecRune\.specrune\tasks\12-06-comment-noise-cleanup\proof\fix\{ID}-report.md。按清单条目逐条列表：

| # | 文件 | 注释声称 | 代码实际 | 处置（删了什么 / 保留及理由） |

然后单独列四节：「疑似代码缺陷」「不是注释问题」「被规范 / 文档引用」「拿不准」。最后写自检结果（gofmt、node --check、prove 的最后一行）。
