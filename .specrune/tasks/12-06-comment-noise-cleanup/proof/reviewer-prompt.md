你是本任务的评审子代理（SpecRune 的 check 角色）。工作目录：C:\Users\jiasui\Documents\Repos\SpecRune（分支 feat/comment-noise-cleanup，改动已提交）。

先做三件事，按顺序：
1. 用 read 工具读 C:\Users\jiasui\Documents\Repos\SpecRune\.pi\agents\specrune-check.md（绝对路径），把它当你的角色定义照做。
2. 运行 `specrune context compile --role check --task .specrune/tasks/12-06-comment-noise-cleanup --json`，输出很长，先重定向到临时文件再读它的 context 字段。下结论「文件不存在」之前必须用 read 工具带绝对路径实际读过。
3. 用 read 读 .specrune/tasks/12-06-comment-noise-cleanup/prd.md 与 design.md（重点 §1「一条注释怎么判」的四步与留/删表）。

评审范围（只审这一件事）：本任务删掉了代码注释里约 840 行「废话」。你负责其中一份删除日志：
C:\Users\jiasui\Documents\Repos\SpecRune\.specrune\tasks\12-06-comment-noise-cleanup\proof\review\deletions-{PART}.log
逐段读完，一行都不要跳过。日志格式：每个文件一节（`## 路径（整行删 N，行内删 M）`），下面是 `git diff -U0` 的块，`-` 是 master 上的旧注释行，`+` 是改后行；只有 `-` 没有 `+` 就是整行删除。

对每一条删除判断：按 design.md §1 的判据——「删掉这行注释，读者会不会做出错误改动」。不会，就是该删；会，就是误删。重点抓这几类误删：
- 被删的文字带着别处没写的约束、理由、实测依据或取舍（同一个文件里、或注释的下一行、或被引用的测试里都找不到同样的信息）。
- 删了半句之后，剩下的半句读起来变了意思、或者成了假话。
- 删掉的是「刻意不做什么 / 刻意不测什么」的说明、空 catch 或空分支的原因、jscompat 例外的理由。
- 日志里出现了非注释的代码行改动（任何不是以 //、/*、*、# 开头、也不含 // 的 `-` 行或 `+` 行）——这是硬伤，单独列出。
- 被删的 doc 注释挂在导出的 Go 符号（大写开头）上。

看不懂上下文时用 `git show master:<路径>`（看旧文件）和 `git diff -U3 master -- <路径>`（看带上下文的改动），必要时读工作区里的文件。不要改任何文件，不要提交。

把发现写到 C:\Users\jiasui\Documents\Repos\SpecRune\.specrune\tasks\12-06-comment-noise-cleanup\proof\review\findings-{PART}.md，格式：
- 标题行写明审了多少个文件、多少条删除。
- 一张表：级别 | 路径 | master 行号 | 被删的文字 | 为什么不该删（或哪里不对）| 建议动作（还原整句 / 还原从句 / 只需改字）。级别只有三种：blocker（误删了约束或理由）、major（剩下的话不通或变味、非注释改动）、minor（两可，倾向保留）。
- 没有发现就写「无开项」，并写明你特别核对过哪几类（例如 req: 行、刻意不测的说明、导出符号 doc）。
- 表后写一段「评审重点」：哪几个文件的删除最值得主会话再看一眼。

最后在回复里给出同样的结论摘要（各级别条数 + 表格全文）。
