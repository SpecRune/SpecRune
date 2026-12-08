# implement — plugins 注释清理

## 前置

- 分支 `feature/plugins-comment-cleanup`，基于 master `b9c685e4`。
- `node .specrune/.runtime/comment-cleanup/prove.mjs --selftest` 21 例全 ok；不带参数全量跑 GREEN。
- 删除日志写 `.specrune/.runtime/comment-cleanup/log-<单元>.md`，不入库。
- 依赖面（测试锚点、规范引用、验证陷阱）在 `research/comment-deps.md`。

## 顺序

| 步 | 动作 | 产出 |
|---|---|---|
| 0 | `specrune task start 12-07-plugins-comment-cleanup` | 任务激活 |
| 1 | 第一波：U1、U2、U3、U5、U6 各一个 worker 并行 | 5 个单元改完，各自单单元证明 GREEN，各有删除日志 |
| 2 | 第一波评审：specrune-check 只看日志与 diff | major 以上逐字还原后复评，清零 |
| 3 | 提交第一波：每单元一个 `refactor(comments):` 提交 | 5 个提交 |
| 4 | 第二波：U4、U7 | 同上 |
| 5 | 第二波评审 → 清零 → 提交 | 2 个提交 |
| 6 | 全量证明（不带 `--files`），按 P6 报告重锚规范与代码里的行号引用；改 `injection-runtime.md:214`、`:334-335` 的证据表述；`specrune specs check` | `docs(spec):` 提交 |
| 7 | 全量验证（下面「验证命令」五组） | 全绿 |
| 8 | specrune-check 终审 → `review.md` → 开 PR | PR |

波内某个 worker 超时或失败：读它的日志与 `git diff`，用 `resumeFrom` 续跑，不重头再来。并发触发 429 就把这一波降到 3 个。

## 每个单元的交付动作（worker）

1. 跑 `specrune context compile --role implement --task 12-07-plugins-comment-cleanup --json`，读 context；通读本单元文件。
2. 按 `design.md`「清理对象与规则」1–4 改：
   - 文件头压到至多一句；其余句子逐句判：搬（原文逐字，落到它约束的声明或语句的紧邻上方）、删、或记「对不上」。
   - 正文逐句判，函数 doc 首句留。
   - `req:` 连同连接成分摘干净；注释里 `req:` 计数归零。
3. 碰都不碰：代码、字符串、模板字面量、正则、测试文件、`.specrune/` 下任何文件、git（不 add / commit / stash / checkout / restore）。
4. U5、U6：改完把源文件整文件拷到镜像路径（`.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts`）。
5. `node .specrune/.runtime/comment-cleanup/prove.mjs --files <本单元文件，逗号分隔>` 必须 GREEN。红了修到绿，不带病交付。
6. 写删除日志 `log-<单元>.md`，一条一行：`旧行号 | 原文（逐字） | 处置`，处置只有四种——`删`、`搬到 L<新行号>`、`对不上：<代码实际怎样>`、`留（拿不准）`。同一句只写一次。
7. 汇报：改了哪些文件、证明输出末行、`留（拿不准）` 清单、搬移条数。

上一轮（12-06）评审抓到的三类错，这次开工前先记住：

- 把真话当废话删：说「对不上」之前先读代码核实，核实不了就留。
- 删出悬空句：删了列表项、先行词、被指向的那句之后，检查剩下的「这三条」「见上」「同理」还指不指得到东西。
- 搬移时带走了列表序号和分号：搬到新位置后序号从零开始，句末标点跟着新位置走。

## 验证命令

```powershell
cd core; go test -count=1 ./...; cd ..        # 缓存不跟踪 plugins/，必须 -count=1；偶发 Access is denied 单独重跑
task npm:test
task plugins:test                               # Windows 原生跑各宿主 package / install 测试
task lint
wsl.exe -e bash -c 'cd /mnt/c/Users/jiasui/Documents/Repos/SpecRune && env -i HOME="$HOME" PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin node --test plugins/dsh/panel/test/*.test.mjs plugins/dsh/test/wizard-chain.test.mjs'
node .specrune/.runtime/comment-cleanup/prove.mjs   # 全量，含 P5 镜像、P6 行号引用、P0 范围
```

DSH 面板测试依赖 `#!/bin/sh` 假命令，只能在上面的 WSL 干净 PATH 里跑；`wizard-chain.test.mjs` 不在 `task plugins:test` 里，所以并在同一条命令里。
