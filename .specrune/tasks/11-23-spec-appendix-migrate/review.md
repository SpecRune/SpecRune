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
