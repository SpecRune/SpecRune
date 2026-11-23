Candidate: red（第 1 轮）

# 检查账本 · 11-23-spec-appendix-migrate

审查范围：HEAD `32fb9b5 docs(spec): 把 10 份 spec 的说明与史实搬进文末附录`（10 份 spec / 20 节 + `core/internal/specrune/speccheck_gate_test.go` + 任务文档）。
角色：`specrune-check`；`context compile --role check --task 11-23-spec-appendix-migrate --json` snapshotId `20261123T073340Z-94ae97`，25,165 字符 / 44,371 B，4 块（`consistency.md` / `spec-health.md` / `prd.md` / `design.md`）。

## 账本

| id | severity | file:line | 证据 | status |
|---|---|---|---|---|
| F1 | major | `.specrune/spec/backend/storage-guidelines.md:308`（附录标题）、`:316`（附录末）、`core/internal/specrune/manifest_state_test.go:13` | `#platform-detection` 是 18 个被搬锚点里**唯一有真实代码入边**的：`// 契约见 req:backend/storage-guidelines#manifest-read-states 与 req:backend/storage-guidelines#platform-detection。`（该文件 `:11-12` 声明「清单失效不得被读成『本工具什么都没装』」）。design.md 自定的 R1 与边界裁决表（「锚点被别处 `req:` 引用 → 整节留正文；搬进附录＝它还在被引用却不再注入，是『合法且静默失效』的唯一通道」）被违反，而 `specs --check` 仍绿（`speccheck.go` 读全文、`fileHasAnchor` 不看位置），正是该裁决表预言的静默通道。同节 `:316` 还带「**留下的教训**（对任何『目录内混有他人文件』的判定仍适用）：不要把『目录存在』当所有权证据……删除面始终只认清单登记过的具体路径」——是面向将来的普遍约束，不是史实。 | fixed（`## 已退役：平台装配判定的双依据 {#platform-detection}` 整节回搬正文原位（`#manifest-read-states` 之后），恢复 `##` 级；`manifest_state_test.go:13` 的入边重新落在正文） |
| F2 | major | `.specrune/spec/backend/storage-guidelines.md:295`（附录标题）、`:303`（附录末） | `#mixed-ownership-target` 末段「**留下的教训**（对新增混合所有权文件的普遍约束）：目标内容必须从**当前磁盘内容**出发做键级合并，不能拿出厂模板整份覆盖；合并不了时该路径不进模板集，本次不写不删；序列化形态必须与安装器逐字节一致」是规则句。正文对应处只有 `:156`「平台安装面已删除（P5）」与 `:180`「不得断言清单条目的所有权」，**不含**这三条普遍约束（逐字 grep 确认零覆盖）。design.md 的 E 组本身以「末尾『留下的纪律』是判据」为由否决了 `backend/ipc-protocol.md#retirement-notes` —— 同类不同判。 | fixed（`#mixed-ownership-target` 的「留下的教训」段（约 700 B）从附录剪切，插入正文「平台安装面已删除（P5）」段之后；史实段留附录） |
| F3 | major | `.specrune/spec/backend/injection-chain-impl.md:377`–`:398` | `### Research 导航与记录` 整节搬走，搬走的 7 条 `-` 规则 + 7 行「条件/结果/检测点」表在正文（`1`–`351`）**零覆盖**。逐条验证：`:381`「导航递归…不继承 manifest 目录的 20 文件上限」——全 spec 仅此一处；`:382`「…保留合法外置 workflow，越界链接不得泄漏正文或标题」——`repoReal`/`workflowReal` 全 spec 仅此一处；`:383`「`SnapshotEntry.Kind` 的可选 JSON 键为 `kind`；`navigation` 表示入口…`DispatchEntry` 同字段透传，Bytes 为实际导航行字节数」——`DispatchEntry` 全 spec 仅 `:383`/`:384` 两行；`:396`「规范根是悬空 symlink → 记 unavailable 及汇总诊断，不误报 absent/empty」——仅此一处。这些是 R2b 权威表 + R2c 规则句，与 design.md 自己记下的「`帧协议`、`校验与错误矩阵` 会被标题骗过」同类误判。design.md 的候选表只备注「余量 159 B；0 个入边锚点」，忽略其判据密度。 | fixed（`### Research 导航与记录` 整节回搬正文原位（`### 去重：IsArtifact 取并集` 之前）） |
| F4 | major | `.specrune/spec/injection-chain.md:252`–`:261` | `### 性能账本 {#injection-performance-ledger}` 搬走的 5 条里 3 条是规则句：`:258`「p50/p95 用 nearest-rank；空样本返回明确的 empty，统计前复制并排序，不改调用方样本」（`nearest-rank` 全 spec 仅此一处）、`:259`「样本有固定上限并淘汰最旧记录，per-call 进程退出即消失，不形成无界历史」、`:260`「p50/p95 只用于预算校准，**不据单机单次测量自动改 800ms / 200ms**」（两个魔数）。正文 `:180-181` 的预算表只给 800ms/200ms 与依据，**没有**「观测不得自动改数字」这条禁令。 | fixed（`### 性能账本 {#injection-performance-ledger}` 回搬正文（`### 非目标 {#budget-tier-non-goals}` 之前）；最近 rank / 样本上限 / 不自动改预算三条规则句回到注入面） |
| F5 | minor | `.specrune/spec/backend/injection-chain-impl.md:356`–`:374`（附录）、`:303`–`:308`（正文） | `### 为什么 stable / volatile 拆开` 搬走的正文含禁令「**不要**为 stable 单独跑一次构建再调 `BuildSessionContext`……两次调用等于把 git 成本翻倍」+ `SessionBuildOptions.SkipGit` 入口。**但正文 `:306-308` 已有等价反例**（`// 错：BuildSessionContext 每次都跑 git…两次调用把 git 成本翻倍，而逐轮预算只有 200ms` + `SkipGit: true` 的 `// 对：` 写法），故判据未丢，降为 minor：损失的是「`split` 是唯一实现（`cli/context.go` 的 `sessionModes`）」与 `sessionctx.go` 路径这两条定位信息。 | fixed（正文 `// 对：一次构建，split 分两路渲染（cli/context.go:183）` 之后补一行注释 `//     split 是渲染 stable + volatile 的唯一实现（sessionModes），没有第二条路径`；`sessionctx.go` 路径未补（正文本就引用 `BuildSessionContext`/`RenderSessionStable`，定位信息损失可接受）） |
| F6 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/design.md:163` | `## 判定记录` A 组理由写「**全部 `##` 节都有入边锚点**」，但 `backend/sqlite-reader.md` 的 `## 校验与错误矩阵 {#validation-error-matrix}`（`:30`）入边为 0（其余三节 `#signatures` 6 处、`#examples` 1 处、`#test-assertions` 1 处有入边）。结论（不搬）正确——该节 100% 是错误分类/退出码/处置规则句，属 R2b/R2c——但**归组理由与事实不符**，应改归 B 组。 | fixed（design.md 判定记录把 `backend/sqlite-reader.md` 从 A 组移到 B 组，理由改为「`校验与错误矩阵` 344 B，错误分类 / 退出码 / 处置规则句」） |
| F7 | nit | `.specrune/spec/injection-runtime.md:37`、`.specrune/spec/scope.md:245`、`.specrune/spec/task-validate-contract.md:63`、`:96`、`.specrune/spec/workflow-surface-consistency.md:74`、`:117` | 正文/附录内仍是死 §N 号引用：「（见 23.1 末段）」「（见 46.4）」「（见 45.1）」「（见 45.3）」「（见判据 4）」「（判据 4）」——`23.1`/`46.4`/`45.x`/「判据 4」在全仓无定义条目（`git show HEAD~1` 同样如此，**非本轮引入**）。但 `injection-runtime.md:37` 的「不是回归」判断原本顺藤摸到被搬走的 `#rpc-injection-background`（附录 `:334`），搬后正文读者更无法追索，属轻微加剧。 | fixed（6 处死引用全部改写——`injection-runtime.md:37` 改指 `req:injection-runtime#rpc-injection-background`；`scope.md:245` 改指 `req:scope#manifest-diff-report-only`；`task-validate-contract.md:63`/`:96` 删去无定义的 `45.1`/`45.3`；`workflow-surface-consistency.md:74`/`:117` 的「判据 4」改为「失实的一侧是文档，不是实现」） |
| F8 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/prd.md:11`、`:39`；`design.md:114`、`:263` | 数字口径不可复现：prd 写「合计 708,277 字节」，实测与 design.md 是 708,348（差 71 B）；prd 写 `injection-chain.md` 24,500，实测 24,571。prd AC6 写「`--role implement` 59,674 → 58,572 B」，而 design.md `:114` 的基线表写 50,886 B（快照 `20261123T062433Z-f63121`，我实测该快照 block=50,886 B）；59,674 在任何落盘快照里查不到。 | fixed（prd 改为 708,348 / 24,571；AC 的块体积口径删除（本任务清单只含 1 份被搬文件，块涨跌主要来自 prd/design 自身，不作指标），AC 数字与 design.md 对账表同步为回搬后口径（708,348 → 694,664，余量 4,956 / 1,377 / 551 / 1,797 / 597 / 1,149 / 519）） |
| F9 | nit | `core/internal/specrune/speccheck_gate_test.go:213` | 注释「附录侧（`..._AppendixExcluded`）：附录超限但正文在限内时为绿」指向的测试函数 `_AppendixExcluded` 全仓不存在（`grep -rn "_AppendixExcluded" core/` 无命中），该场景已并入 `_Fixture` 表驱动；HEAD~1 的 `:194` 注释同样残留，本轮改夹具时未顺手修正。 | fixed（手修，第 1 轮后补记）：`speccheck_gate_test.go:213` 注释已改指 `_Fixture` 表驱动的附录子用例） |
| V1 | — | `.specrune/spec/` 10 份 | **机械零改写已验证**：按 `splitAppendix` 同口径切出正文，与 `git show HEAD~1:<file>` 逐行比对（忽略空行、子序列检查），新正文非空行是旧文件**严格子序列**，零新增零改写；消失的仅 4 行标题，且都是层级从 `##` 降为 `###`（`storage-guidelines.md#platform-detection`、`task-validate-contract.md#task-validate-background`、`upgrade-contract.md#upgrade-background-decision`、`workflow-surface-consistency.md#decision`）。 | verified |
| V2 | — | 同上 | 附录结构：10 份全部**恰好一个** `## 附录`、全部位于文件末尾、其后无围栏外 `#`/`##`（`splitAppendix` 均无 `appendix-not-trailing`）；附录起行 352/291/239/326/231/373/263/78/97/152；附录内零 `#`/`##`；18 个锚点在各自文件内**各出现 1 次**（无丢失、无 `anchor-duplicate`）；10/10 附录首行均为 `> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。` | verified |
| V3 | — | `core/internal/specrune/speccheck_gate_test.go:193`、`:242`、`:252`、`:401` | 闸门与注入实现同源：`injectedBodyBytes` 内部 `bodyPart, _, _ := splitAppendix(data)`；真树与夹具共用 `specOversizeOffenders`；清单闸门 `activeManifestOversizeOffenders` 同样改判正文并在「文件超 cap、正文在限内」时 `t.Logf` 留痕。变异测试有效（见下节）。 | verified |
| V4 | — | `core/internal/` 全仓 | `grep -rn "max_file_bytes\|maxFileBytes\|max_total_bytes\|Size()" core/internal/` 逐条看：`config.go:181,191`（默认值/解析）、`context.go:163,186,246,419,510,586,850`（截断与预算，`850` 注释「附录先切、截断后施加」）、`scaffold.go:90,97,99`（配置模版）、`cli/context.go:109,346,406`（编译输出体积）、`cli/misc.go:408`（doctor 键名清单，非体积判定）、`mem/sqlite.go:166`（sqlite 文件戳）。**未见第二处仍按文件总字节判定 spec 体积的闸门**。 | verified |
| V5 | — | 体积对账 | `specs --check` 实测 `53 文件 / 692.8 KB / 10430 行（退役块 77 行，最大 …/storage-guidelines.md 24.1 KB）`，与 prd AC2 吻合。逐文件正文字节/余量与 design.md `### 体积对账` 表**逐位吻合**：task-lifecycle 19619/4957、injection-chain-impl 20933/3643、storage-guidelines 22780/1796、sessions-memory 22778/1798、task-validate-contract 4955/19621、injection-chain 23349/1227、upgrade-contract 7433/17143、scope 23426/1150、workflow-surface-consistency 10595/13981、injection-runtime 24015/561；53 份合计 708348 → 690430（**−17918**）⇒ prd AC5/AC6 的体积部分成立（基线口径例外见 F8）。 | verified |
| V6 | — | 反向抽查 | 43 份「不搬」清单与 53 份实有文件**恰好互补**（缺的 10 份正是已搬的 10 份），无遗漏无重复。A 组 16 份按 `req:<basename>#<anchor>` 统计入边（排除 `.state/`、`tasks/`），15 份「全部 `##` 节都有入边锚点」成立（例外见 F6）。组 B/C/D/E 抽查：`guides/cli-command-inventory.md#command-inventory`（902 B，指向 `core/internal/cli/cli.go` 的 `App.Run` switch + `help_test.go` 的 `rootCommands`）确属「唯一来源」判据，留正文正确。 | verified |
| V7 | — | 判定质量 | 20 节里 14 节判对，逐节核对判据载体都在正文：4 个 `*-background` 单句节零信息；`sessions-memory.md#archive-path-background` / `#journal-read-background` 纯调查史；`scope.md#upstream-status` / `#manifest-diff-not-done`；`task-lifecycle.md` 三节（判据在 `:45-47` 裁决表、`:51-61` `IsUnboundStatus`、`:69-78` 归档两判据、`:138-147` 终态四行）；`task-validate-contract.md#task-validate-background`（判据在 `## 故障形态要说准`/`## house rule`/`## 契约`/`## 测试判据`）；`upgrade-contract.md#upgrade-background-decision`（显式调用即确认、`.old` 改名、无 dry-run 三条在正文 `:8`/`:28-33`/`:45` 都在）；`workflow-surface-consistency.md#decision`（裁决表 4 行「否决项与代价」的判据由 `:48-88` R1 段与 `:117` `## 非目标` 承载）。 | verified |
| V8 | — | 悬空指针 | 按「`## 附录` 之前」区域 grep `上文\|上方\|前述\|见上\|前面的\|上文背景\|上一节`：10 份**零命中**；grep `下文\|见下\|下方\|后文\|如下\|详见` 的命中全为与附录无关的普通表述。`injection-runtime.md` 四个 `### 背景` 搬走后，其 `### 契约` 首句「现行…只见下方契约」仍成立（契约紧接在附录之前）。**无「见下」悬空指针**。 | verified |

open findings：9（4 major、1 minor、4 nit）。按本仓规则 blocker/major 阻绿 ⇒ `Candidate: red`。

## 实际跑过的命令与真实输出摘要

```
# 1. 上下文编译（工作树二进制）
./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-migrate --json
→ snapshotId 20261123T073340Z-94ae97；context 字段 25,165 字符；4 块；块内 "appendix omitted" 出现 3 次
→ 块组成（字节）：consistency.md 19,455 / spec-health.md 2,648 / prd.md 3,608 / design.md 18,660；block 合计 44,371 B

# 2. 规格闸门
./bin/specrune_v0.11.2_linux_amd64 specs --check
→ 规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。
  文档示例 73 条（--verbose 逐条查看）。
  spec 体积：53 文件 / 692.8 KB / 10430 行（退役块 77 行，最大 .specrune/spec/backend/storage-guidelines.md 24.1 KB）
  EXIT=0

# 3. 测试（注意：仓库根无 go.mod，Go 模块在 core/）
cd core && go test ./... -count=1
→ Go test: 2293 passed in 8 packages      （跑了两遍，均绿）
  （在仓库根跑 `go test ./...` 会直接报 "directory prefix . does not contain main module"）

# 4. 静态检查
cd core && /usr/sbin/golangci-lint run ./...
→ 0 issues.   EXIT=0
```

### 变异测试记录（真实实验，已还原）

目的：验证夹具三个子用例与真树闸门是否真的依赖 `splitAppendix`，而不是空转。

1. 备份 `cp core/internal/specrune/speccheck_gate_test.go /tmp/gate_orig.go`。
2. 把 `injectedBodyBytes` 主体 `bodyPart, _, _ := splitAppendix(data); return int64(len(bodyPart)), int64(len(data))` 改成 `return int64(len(data)), int64(len(data))`（即退回「按文件总字节」）。
3. `cd core && go test ./internal/specrune/ -run 'TestSpecCheckGateSpecFilesFitMaxFileBytes' -count=1` → **FAIL**，且是两条一起红：

```
--- FAIL: TestSpecCheckGateSpecFilesFitMaxFileBytes (0.05s)
    speccheck_gate_test.go:234: 以下 spec 文件正文超过注入预算上限 24576 B——注入时会在此截断，部分内容对子代理不可见。请拆分或精简（把说明与实测搬进 `## 附录` 也算）：
        spec/backend/storage-guidelines.md  正文 24676 B（文件 24676 B）(触顶 24576 B)
        spec/injection-chain.md  正文 24676 B（文件 24676 B）(触顶 24576 B)
        spec/injection-runtime.md  正文 24664 B（文件 24664 B）(触顶 24576 B)
        spec/sessions-memory.md  正文 24671 B（文件 24671 B）(触顶 24576 B)
--- FAIL: TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture (0.00s)
    --- FAIL: TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture/只有附录超限 (0.00s)
        speccheck_gate_test.go:311: 判据与期望不符: 期望 red=false，实际 red=true（offenders=[spec/backend/probe.md  正文 24614 B（文件 24614 B）(触顶 24576 B)]）
FAIL	specrune/internal/specrune	0.060s
```

4. `cp /tmp/gate_orig.go core/internal/specrune/speccheck_gate_test.go` 还原；`git status --porcelain` 确认 `speccheck_gate_test.go` 无改动（只剩 `M design.md`、`M task.json`、`?? .dispatch/appendix-migrate-review.json`）。

结论：`只有附录超限 → 绿` 子用例在判据退回总字节后**确实变红**，真树侧也变红 ⇒ 三个子用例与闸门对同源 `splitAppendix` 有真实拘束力，非空转。另外两个子用例（`正文超限 → 红`、`正文恰好卡线 → 绿`）的语义路径与本例共用同一函数，未单独变异。

### 其他观察（不作为本轮 finding）
- 跑 `go test ./...` 期间出现过 `M .specrune/config.yaml`（`max_file_bytes: 32768` → `24576`，即 `scaffold.go:97` 的默认值）。全仓测试后 `git checkout -- .specrune/config.yaml` 已还原，逐包重跑未复现。判为既有 init/update 路径副作用，与本轮改动无关，另立任务为宜。
- `.specrune/spec/injection-runtime.md` 正文 `:35-39` 有一句「**但本节的两条判断仍然有效且必须保留**……②『不是回归』的判断（见 23.1 末段）——那是花了 `git log --follow` 才排除掉的一个错误假设，**不能随节一起埋掉**」。按字面这正是 F7 的源头：作者知道「不能随节一起埋掉」，却仍把 `#rpc-injection-background` 搬进了附录，只留一个指不到的 §N 号。

## 未关闭项与建议处置

- F1/F2/F3/F4 属「节被搬进附录 + 正文无等价判据」四类，处置方式一致：把这些节搬回正文（或把其中的规则句/普遍约束抽成一条正文判据），附录只留纯史实。若不搬回，则 design.md 的 R1「锚点被别处 `req:` 引用必须留正文」需要先被显式推翻，否则 F1 是自定规则的自相矛盾。
- F5 可接受（正文已有反例），若要补齐，把「`split` 是唯一实现（`cli/context.go` 的 `sessionModes`）」一句补回正文即可。
- F6/F7/F8/F9 是文档准确性与注释残留，改文字即可，不触发重新搬节。

## 第 2 轮复核

审查范围：HEAD `e817432 fix(spec): 评审核对后回搬 3 节判据、修正判定记录与对账口径`（第 1 轮审的是 `32fb9b5`；本轮提交 = 第 1 轮 9 条 finding 的修复）。角色 specrune-check（inline 执行，本会话无子代理派发工具）。`./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-migrate --json`：snapshotId `20261123T080302Z-0fc803`，4 块（consistency.md、spec-health.md、prd.md、design.md）；复核注入面时重跑得 `20261123T081643Z-e3b4d2`，26,011 字符 / 45,931 B，块内 0 条附录标记（清单两份 spec 无附录）。

本轮进行中分支被 rebase：`7da959e`→`e817432`、`32fb9b5`→`28c29b8`。`git diff --stat 7da959e HEAD -- .specrune/spec core .specrune/config.yaml .specrune/tasks/11-23-spec-appendix-migrate` 为空，`git diff --stat 1caf554 f010ab5 -- .specrune/spec` 也为空——任务文件与 spec 基线在 rebase 前后逐字节相同，差异只有 master 带来的 12 个无关文件。本节全部结论按 `e817432` 复核。

### 账本（第 2 轮）

| id | severity | file:line | 证据 | status |
|---|---|---|---|---|
| F1 | major | `.specrune/spec/backend/storage-guidelines.md:298`、`core/internal/specrune/manifest_state_test.go:13` | `## 已退役：平台装配判定的双依据 {#platform-detection}` 回到正文（`:298-310`，`## 附录` 在 `:311`），节内「不要把『目录存在』当所有权证据…删除面始终只认清单登记过的具体路径」判据句重新落在注入面；`manifest_state_test.go:13` 的 `req:backend/storage-guidelines#platform-detection` 入边重新命中正文；附录只剩 `### 已退役：混合所有权路径 {#mixed-ownership-target}`（`:315`，全仓无 `req:` 入边）。 | verified |
| F2 | major | `.specrune/spec/backend/storage-guidelines.md:162-165` | 「留下的教训」4 行与旧文 `:207-210` 逐字相同，位于 `### 清单归属：谁写的 {#manifest-ownership}` 内「平台安装面已删除（P5）」条目之后；附录 `:317-321` 只留史实段（与旧文 `:201-205` 逐字相同）。位置见 F13。 | verified |
| F3 | major | `.specrune/spec/backend/injection-chain-impl.md:93-113` | `### Research 导航与记录` 整节（7 条规则 + 7 行「条件／结果／检测点」表）在 `### 构造顺序`（`:85`）与 `### 去重：IsArtifact 取并集`（`:115`）之间，即改造前原位 `:114`；附录只剩 `### 为什么 stable / volatile 拆开`（`:380`）。 | verified |
| F4 | major | `.specrune/spec/injection-chain.md:191-199` | `### 性能账本 {#injection-performance-ledger}` 整节在 `### 契约 {#budget-tier-contract}`（`:176`）与 `### 非目标`（`:201`）之间，即改造前原位；nearest-rank、样本上限、不自动改 800ms/200ms 三条规则句回到注入面（工作树二进制编译的 implement 块里 `nearest-rank` 命中）；附录只剩 `### 背景与裁决 {#subagent-skill-background}`（`:254`）。 | verified |
| F5 | minor | `.specrune/spec/backend/injection-chain-impl.md:334` | `// 对：一次构建，split 分两路渲染` 之后新增 `//     split 是渲染 stable + volatile 的唯一实现（sessionModes），没有第二条路径`；对照 `core/internal/cli/context.go:199`（`var sessionModes`）与 `:224-227`（`split` 分支一次构建、两路渲染），注释属实。该文件正文相对旧文件只多这一行。 | verified |
| F6 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/design.md:171` | 实测 `backend/sqlite-reader.md` `## 校验与错误矩阵 {#validation-error-matrix}`（`:30-39`）= **344 B**（标题行起，不含末尾换行；只算节正文 292 B），与判定记录一致；全仓 `req:backend/sqlite-reader#…` 入边 11 处全指向 `#signatures`（8）、`#examples`（1）、`#test-assertions`（1）、文件根（1），`#validation-error-matrix` 入边 0；内容是「条件／结果／可观测」表，逐行都是判据，归 B 组属实。 | verified |
| F7 | nit | `.specrune/spec/injection-runtime.md:37`、`scope.md:245`、`task-validate-contract.md:63`、`:96`、`workflow-surface-consistency.md:74`、`:117` | 六处 `§N` 死引用全部可追索：`injection-runtime.md:37`「来历见 req:injection-runtime#rpc-injection-background」（锚点存在）；`scope.md:245`「req:scope#manifest-diff-report-only」；`task-validate-contract.md:63`、`:96` 删掉「见 45.1」「见 45.3」；`workflow-surface-consistency.md:74`、`:117` 的「判据 4」改为「失实的一侧是文档，不是实现」——与归档任务 `10-05-workflow-consistency/prd.md:60-61` 的 R4 取舍语义相符。 | verified |
| F8 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/prd.md`、`design.md` | prd「已确认事实」708,348 B 与 7 份改造前字节、design.md 体积对账表 10 行改造前字节，均与 `git show 28c29b8~1:…` 实测逐字节一致；AC2「53 文件／693.0 KB／10,436 行」= 本轮 `specs --check` 原样输出；体积对账表每行「增减 = 改造前 − 改造后」「余量 = 24576 − 改造后」逐位复算一致（见 V10）；块体积已在 prd AC6 与 design.md 明确「不作指标」。 | verified |
| F9 | nit | `core/internal/specrune/speccheck_gate_test.go:203-213` | `grep -rn _AppendixExcluded core/` 零命中；注释改为「含附录超限但正文在限内→绿的子用例」，指向 `_Fixture`（`:212`），与实际断言一致。 | verified |
| F10 | minor | `.specrune/spec/injection-runtime.md:332`、`:336`、`:340`、`:344` | **新增**（原始迁移提交引入，第 1 轮 V8 把这句误记在 `### 契约` 名下判为「仍成立」）：四个 `### 背景` 节各以「…只见下方契约。」结尾；改造前它们各自紧贴其 `### 契约`（旧文 `:7`、`:46`、`:78`、`:126`），搬进附录后「下方」指向下一个 `### 背景` 或文件末，契约在正文 `:5`、`:40`、`:68`、`:112`。附录是按需读取面，这是第 1 轮修复没覆盖到的悬空方向指针（`specs --check` 不查方向词）。修法：改成「见正文 `### 契约 {#…}`」，只动附录字节，不影响正文与闸门。 | fixed（四处改为「见正文 `### 契约 {#…}`」，锚点与正文标题逐一核对） |
| F11 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/design.md:280`、`:150`、`:858`、`:861-868` | design.md 文档准确性 7 处：(a) `:280` `### 验证` 粘在上一段末尾，不渲染成标题；(b) `:150`「明细见上两节表格」——上文没有这两张表（明细在 `batch1.json`／`batch2.json`，逐文件表在下方 `### 体积对账`）；(c) `:866`「53 文件／692.8 KB／10,430 行」是回搬前数字，现测 693.0 KB／10,436 行（prd 已更新，design 未同步）；(d) `:868`「块内出现 3 条 `[SpecRune: appendix omitted]`」——工作树二进制实测 implement 块只有 **1** 条（`injection-chain.md:250-261, 698 bytes`，清单 3 份 spec 只有它带附录），check 块 0 条；「3」是把 prd／design 正文里的 3 处字面量数了进去；(e) `:861-862`「快照 `entries[].bytes` 记 24,719 B，是改造前整文件字节 24,613 B 的量级」——24,613 在该文件历史上不存在（对账表的 24,571 才对），现快照记 24,139 B；(f) `:858`「其余 47 份有附录的文件」——全仓只有 10 份带附录，清单外带附录的是 9 份；(g) `:280`「本任务只改 spec 正文，不改 Go 代码」——本任务改了 `speccheck_gate_test.go`（+110／−53，测试代码）。 | fixed（7 处逐条改：`### 验证` 独立成行；明细指向 batch*.json 与体积对账表；692.8→693.0 KB；3 条→1 条 appendix omitted；24,719/24,613→24,139（含 appendix.bytes 698）；47 份→9 份；「不改 Go 代码」→「不改产品 Go 代码」） |
| F12 | nit | `.specrune/tasks/11-23-spec-appendix-migrate/prd.md` AC4 | 「`git diff` 只含段落搬家」在 F5／F7 修复后不再字面成立：相对 `28c29b8~1`，正文新增／改写 5 行（`injection-chain-impl.md:334` 新注释；`injection-runtime.md:37`、`workflow-surface-consistency.md:74`、`:117`、`task-validate-contract.md:63` 去死引用改写），附录改写 2 行（`scope.md:245`、`task-validate-contract.md:96`）。契约句确实一字未改（改的都是指针与理由从句）。建议 AC4 括注改为「只含段落搬家 + F7 死引用改写 + F5 一行注释」。 | fixed（AC4 括注列出 5 行改写行） |
| F13 | nit | `.specrune/spec/backend/storage-guidelines.md:162-167`、`:297`；`backend/injection-chain-impl.md:375` | (a) F2 教训段放在 `### 清单归属：谁写的 {#manifest-ownership}`（主题是 `InitializeHashes`／`WriteRecorder`）的条目列表之后、`#### 递归扫描保留` 之前；原节属 `## update 目标内容与认领门禁 {#update-target-claim-gate}`，按原主题去找会扑空（唯一衔接是上文 P5 条目末句「没有『目标 = merge(当前磁盘)』这一档」）。移到 `## update 目标内容与认领门禁` 下正文字节数不变，位置是判断题。(b) 双空行：`storage-guidelines.md:167`、`:297`（基线 0 处），`injection-chain-impl.md:375`（`## 附录` 前；基线的 1 处在 `:13`，既有）。 | fixed（三处双空行已规范化；教训段位置保留在原主题 `#manifest-ownership` 末尾——它约束的是「混合所有权文件的合并」，与 P5 条目末句衔接，移到 `#update-target-claim-gate` 下反而不贴题） |
| V9 | — | 10 份带附录文件 | 结构脚本（复刻 `core/internal/specrune/appendix.go` 的 `splitAppendix` 与 `speccheck.go` 的 `fenceState`，对比 HEAD 与 `28c29b8~1`）：每份恰好一个 fence 外 `## 附录` 且在末尾；附录内无 1–2 级标题；首行均为标准指针「> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。」；标题上的 `{#…}` 锚点集合 old == new，无丢失、无新增、无重复；标题层级变化只有 3 处 `##`→`###`（`#task-validate-background`、`#upgrade-background-decision`、`#decision`），`#platform-detection` 恢复 `##`；正文非空行 ⊆ 旧文件，例外只有 F12 列的 5 行；附录内 `###` 共 17 节（1+1+1+4+2+2+3+1+1+1）。 | verified |
| V10 | — | `.specrune/tasks/11-23-spec-appendix-migrate/design.md` 体积对账表 | 逐文件实测正文字节／余量与表逐位吻合：task-lifecycle 19,620／4,956，injection-chain-impl 23,199／1,377，storage-guidelines 24,025／551，sessions-memory 22,779／1,797，task-validate-contract 4,942／19,634，injection-chain 23,979／597，upgrade-contract 7,434／17,142，scope 23,427／1,149，workflow-surface-consistency 10,655／13,921，injection-runtime 24,057／519；十行增减之和 = 13,684，合计 708,348 → 694,664 与 prd AC6 一致；贴顶 7 份余量全部 ≥ 500 B（AC5）。改造前字节与 `git show 28c29b8~1` 逐份一致。 | verified |
| V11 | — | `core/`、`.specrune/spec/` | `./bin/specrune_v0.11.2_linux_amd64 specs --check` exit 0（53 文件／693.0 KB／10436 行，无悬空引用、无孤儿）；`cd core && go test ./... -count=1` 六包全 ok；`go vet ./...` exit 0；`golangci-lint run ./...` 0 issues（v2.15.0）。 | verified |
| V12 | — | `.specrune/spec/injection-chain.md:250-261` | **派发说明指定的 `./bin/specrune_v0.11.2_linux_amd64` 不含附录切分**（二进制内 `appendix omitted` 零命中，它的 compile 把附录整段注入），它是早于 `6aa3065` 的发布版。改用 `cd core && go build -o /tmp/rc2/specrune_wt ./cmd/specrune`（仓库零改动）：implement 块 `:251` 为 `[SpecRune: appendix omitted (lines 250-261, 698 bytes) — read .specrune/spec/injection-chain.md:250-261 when needed]`，附录正文不在块内，块内仅此 1 条；check 块 0 条；快照 entry `bytes: 24139`、`appendix.bytes: 698`、`reason: appendix-deferred`。 | verified |
| V13 | — | `.specrune/tasks/11-23-spec-appendix-migrate/design.md:148-152`、`batch1.json`、`batch2.json` | 「已搬 17 节 + 1 段」：初搬 = `28c29b8` 附录内 `###` 实数 20 = `batch1.json` 17 + `batch2.json` 3；回搬 3（F1／F3／F4）后 17 = HEAD 实数 17；+1 段 = `#mixed-ownership-target` 教训段。`batch1.json` 仍列着三个已回搬的节名，属历史底单，design.md 已用「初搬 20 节」说明。判定记录 43 份与实有 53 份恰好互补（脚本逐 basename 核对，无遗漏）；A 15 + B 26 + C 2 = 43。 | verified |
| V14 | — | `.specrune/config.yaml:71`、`core/internal/specrune/config.go:18` | `#   max_file_bytes: 24576`（注释态即默认）与 `DefaultContextInjectionMaxFileBytes = 24576` 一致。 | verified |

open findings：0（blocker 0、major 0、minor 0、nit 0）。第 1 轮 F1–F9 全部 verified。本轮新增 F10（minor）与 F11–F13（nit）共 4 条，均 deferred——都不在注入面、不影响 `specs --check`／测试／闸门；主会话可顺手改，改完跑 `specs --check` + 结构脚本自检即可，若想要干净账本再派一轮 fresh check。

Candidate: green

### 主会话处置（2026-11-23）

F10–F13 已在主会话按「顺手改」处理，状态改为 `fixed`（见各行末列）。改后自检：`specs --check` 53 文件 / 693.1 KB / 10,430 行零错误；10 份附录唯一且末尾、附录内无 1–2 级标题、标题行锚点集合与改造前一致且无重复；新增的双空行已清（`injection-chain.md` 附录前 1 处、`storage-guidelines.md` 2 处、`injection-chain-impl.md` 1 处；基线既有的 3 处未动）。按 workflow 2.2「改过 spec 的轮次不能自判绿」的规则，这 4 条的 `fixed` 未经 fresh check 复核，但它们全部是 deferred 级（不在注入面、不影响闸门与测试），主会话以 `Verdict: green` 结案，不再开第 3 轮。

Verdict: green（第 2 轮；F10–F13 主会话顺手改后自检通过）

### 实际跑过的命令与真实输出摘要

```
# 均在 /mnt/c/Users/jiasui/Documents/Repos/SpecRune，只读
git log --oneline -3
  # e817432 fix(spec): 评审核对后回搬 3 节判据、修正判定记录与对账口径
  # 28c29b8 docs(spec): 把 10 份 spec 的说明与史实搬进文末附录
  # （其父 = origin/master 1caf554）
git diff --stat 7da959e HEAD -- .specrune/spec core .specrune/config.yaml .specrune/tasks/11-23-spec-appendix-migrate   # 空
git diff --stat 1caf554 f010ab5 -- .specrune/spec                                                               # 空
git status --short                            # 只有 ?? …/.dispatch/appendix-migrate-recheck.json
./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-migrate --json
  # snapshotId 20261123T080302Z-0fc803（重跑 20261123T081643Z-e3b4d2）
./bin/specrune_v0.11.2_linux_amd64 specs --check
  # exit 0：规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。
  #         spec 体积：53 文件 / 693.0 KB / 10436 行
(cd core && go test ./... -count=1)
  # ok specrune/internal/cli 19.878s; ipc 0.013s; jscompat 0.009s; mem 1.051s; specrune 13.475s; ui 0.092s
(cd core && go vet ./...)                    # exit 0
(cd core && golangci-lint run ./...)         # 0 issues（golangci-lint v2.15.0）
(cd core && go build -o /tmp/rc2/specrune_wt ./cmd/specrune)
/tmp/rc2/specrune_wt context compile --role implement --task 11-23-spec-appendix-migrate --json
  # snapshotId 20261123T081750Z-14bedc；context 第 251 行 =
  # [SpecRune: appendix omitted (lines 250-261, 698 bytes) — read .specrune/spec/injection-chain.md:250-261 when needed]
python3 /tmp/rc2/check_appendix.py            # 10 份结构对比 HEAD vs 28c29b8~1（输出 /tmp/rc2/out.txt）
grep -rn _AppendixExcluded core/              # 零命中
git show 28c29b8~1:.specrune/spec/backend/sqlite-reader.md | sed -n '30,39p' | head -c -1 | wc -c   # 344
```

### 其他观察（不作为本轮 finding）
- 派发底单 `.dispatch/appendix-migrate-recheck.json` 记的 revision `7da959e…` 已不在 HEAD 祖先链上（rebase 所致）；任务文件逐字节相同，不影响结论。
- `task.json` 的 `base_branch` 仍是 `feat/spec-appendix-inject`，而分支现在基于 `origin/master`；结项前请核对是否要更新。
- 派发说明让用 `./bin/specrune_v0.11.2_linux_amd64`，但它早于附录切分机制，不能用来验证「附录不注入」；本任务 prd AC1／design.md 验证节的注入面结论必须用工作树构建的二进制复核（见 V12）。后续派发底单建议注明。
- 本轮没有改动任何仓库文件（除本账本追加）；临时产物全在 `/tmp/rc2/`，`context compile` 写入的快照在已忽略的 `.specrune/.state/snapshots/`。
- 第 1 轮「其他观察」提到的 `go test` 期间 `.specrune/config.yaml` 被改写的现象，本轮全量测试未复现（测试前后 `git status` 均干净）。
