# 执行计划：规格体量闸门与因果分层

> 顺序化的落地步骤与验证命令。设计与裁决见 [design.md](./design.md)。
> **本文件不替代清单**——`implement.jsonl` / `check.jsonl` 仍须各自填实。

---

## 0. 起步检查

```powershell
# 工作区干净（除了本任务工件）
git status --short
# 闸门当前是绿的（拆分前 speccheck 绿，因为悬空引用还没产生）
cd core; go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/; cd ..
# 记录拆分前的真实字节数，作为「拆完确实变薄」的对照
Get-ChildItem .trellis/spec -Recurse -Filter *.md |
  Where-Object { $_.Length -gt 32768 } |
  Select-Object Name, Length
```

预期输出：`cli-command-surface.md 37235`、`quality-guidelines.md 37146` 两行。
若此时闸门已经红，先读 [prd.md](./prd.md) F1/F2——那是本任务的病根，不是新问题。

---

## 1. 先改指针，再搬内容（顺序不可颠倒）

**为什么这个顺序**：先搬内容会让 `speccheck` 在中途报一堆悬空引用，噪声大且难分辨
哪些是「本来就该报」哪些是「搬漏了」。先把**指向旧路径的引用**改成指向新路径，
再搬内容，`speccheck` 的红灯就只剩真正搬漏的那几条。

### 1.1 改引用（旧路径 → 新路径）

| 步骤 | 文件:行 | 动作 |
|---|---|---|
| 1 | `test-thinking-guide.md:72` | `../backend/quality-guidelines.md` → `../backend/testing-guidelines.md` |
| 2 | `test-thinking-guide.md:176` | 同上 |
| 3 | `jscompat-primitives.md:258` | 表格里「变异验证」列的锚点指向 → 新文件 |
| 4 | `jscompat-primitives.md:262` | 「详见 quality-guidelines.md 测试纪律」→ 新文件 |
| 5 | `ui-guidelines.md:7` | 「详见 quality-guidelines.md」→ 新文件 |
| 6 | `ui-guidelines.md:209` | 同上 |
| 7 | `cli-command-surface.md:109` | 「详见 quality-guidelines.md 测试纪律」→ 新文件 |
| 8 | `cli-command-surface.md:586` | 同上（§12 表格里） |
| 9 | `index.md:132` | 缺陷表引用 `cli-command-surface.md` **§4** → `cli-command-inventory.md` |

> 步骤 3/6/7/8 指向的是**「测试纪律」这一节的内容**，必须在内容搬走前改完。
> 步骤 9 指向的是命令表，同理。

### 1.2 搬内容

| 步骤 | 动作 | 产出 |
|---|---|---|
| 10 | 新建 `.trellis/spec/backend/testing-guidelines.md`：从 `quality-guidelines.md` L260-445 搬 `## 测试纪律` 整节，标题降为 `# 测试纪律规范`，文件头补「不覆盖：构建与工具链、静态检查、库选型、jscompat、分支纪律（见 quality-guidelines.md）」 | ~17.5KB |
| 11 | `quality-guidelines.md` 删掉 L260-445，文件头「覆盖…」列表去掉「测试纪律」，加一句指向新文件 | ~19.6KB |
| 12 | 新建 `.trellis/spec/backend/cli-command-inventory.md`：从 `cli-command-surface.md` 搬 `## 2. 签名` + `## 4. 命令表`（含全部子节），标题降为 `# 命令清单（`internal/cli`）`，文件头补「不覆盖：命令行为契约（见 cli-command-surface.md）」 | ~11.9KB |
| 13 | `cli-command-surface.md` 删掉那两节，章节号**重排**（§3→§2、§4 消失、§5→§4 …），文件头「覆盖…」列表去掉「根 / task / 其余命令表」，加一句指向新文件 | ~25.3KB |

> **步骤 13 的章节号重排是本计划唯一的不可逆点**。`§N` 在 spec 文件里是**文件内**编号
> （不是需求规格的那种全局编号），重排只影响本文件内部与外部对它的引用。
> 外部引用共 12 处（见 design.md §3.3 连带修改表），步骤 9 已改一处，
> 剩下 `index.md:105/111/125/130` 指向的 §3/§5 需在重排后**逐一复核新编号**。
> 先读完 13 的结果再动 `index.md` 的这几行。

### 1.3 更新文件清单表

| 步骤 | 文件 | 动作 |
|---|---|---|
| 14 | `index.md:21` | `quality-guidelines.md` 行描述去掉「测试纪律」，新增 `testing-guidelines.md` 行 |
| 15 | `index.md:26` | 新增 `cli-command-inventory.md` 行；`cli-command-surface.md` 描述去掉「根 / task / 其余命令表」 |
| 16 | `index.md:31` | 会话数据路由表：复核指向 |

---

## 2. 落因果分层约定

| 步骤 | 文件 | 动作 |
|---|---|---|
| 17 | `index.md` 的 `## 每份 code-spec 的强制形态` | 加三条：① 正文只写当前契约 ② 因果压缩成一句指针，指向不注入的层 ③ 指针必须能定位到文件+章节 |

---

## 3. 写闸门

| 步骤 | 文件 | 动作 |
|---|---|---|
| 18 | `core/internal/trellis/speccheck_gate_test.go` | 文件头注扩写一句：本文件承载 spec 树的全部 CI 闸门（引用检查 + 体量预算） |
| 19 | 同上 | `TestSpecCheckGateSpecFilesFitMaxFileBytes`：遍历 `.trellis/spec/**/*.md`，超 `DefaultContextInjectionMaxFileBytes` 即红；失败信息含路径 / 实际字节 / 触顶字节 / 触顶行号 / 注入后果 |
| 20 | 同上 | `TestSpecCheckGateActiveManifestsFitBudget`：遍历**活跃任务**（`.trellis/tasks/*/` 深度 1）的 `implement.jsonl` / `check.jsonl`，每个条目的 `file` 超限即红；**明确断言不扫 `archive/`** |
| 21 | 同上 | 两个测试各自带**故意超限的夹具**，断言红灯形态（不是只有「现状树为绿」一侧） |
| 22 | 同上 | 判真逻辑复用 `IsExampleRef`（沿用 `:83-91` 纪律，不另写一份过滤） |
| 23 | `Taskfile.yml` | **不改**。跑 `-run '^TestSpecCheckGate'` 验证新测试确实在首行匹配面内（`TestSpecCheckGateNamesMatchRunnerRegex` 会自动接管） |

> **步骤 21 是本计划最容易偷懒的地方**。只测「现状树为绿」的闸门，
> 可以在判据写反时照样绿（与 `10-06-task-help-done-truth` 那次实测同形）。

---

## 4. 验证

```powershell
cd core
# 闸门新鲜执行（首行，-count=1 不可省）
go test -run '^TestSpecCheckGate' -count=1 -v ./internal/trellis/
# 全量
go test ./...
cd ..
task lint
task build
```

绿灯判据（全部要满足，缺一条就是没做完）：

| # | 判据 | 怎么看 |
|---|---|---|
| 1 | speccheck 闸门绿 | `-run '^TestSpecCheckGate'` 全绿 |
| 2 | 体量闸门绿 | 同上，两个新测试在 `-v` 输出里出现且 PASS |
| 3 | 夹具红灯形态被验证 | 测试名含夹具的那个变体 PASS（它自己制造超限再断言检测到） |
| 4 | 无 spec 文件超 32768 | `Get-ChildItem .trellis/spec -Recurse -Filter *.md \| Where-Object { $_.Length -gt 32768 }` 输出为空 |
| 5 | 拆分后确实变薄 | 四个文件都在 32768 之下，余量见 design.md §3 |
| 6 | `需求规格.md` 未被加回活跃清单 | 全量 `implement.jsonl`/`check.jsonl` 中活跃任务命中数 = 0 |
| 7 | 归档 48 条**未被改动** | `git diff --stat -- .trellis/tasks/archive/` 无输出 |
| 8 | `task test` 绿 | CI 用的就是这条 |

---

## 5. 风险文件与回滚点

| 步骤 | 风险 | 回滚 |
|---|---|---|
| 10-13 | 搬错内容 / 丢锚点 | 拆分前 `git stash` 是干净回滚点；搬完 `git diff` 逐段核对，**锚点行号是逐字搬运的，一行都不能变** |
| 13 | 章节号重排后外部引用指错 | 12 处外部引用逐条 `Select-String` 复核；`speccheck` 的 section-ref 会兜住一部分，但「指针文字」不会 |
| 19-22 | 闸门判据写反 | 步骤 21 的夹具就是反例验证——没有它，闸门可能在判据反了的情况下照样绿 |
| 1.1 | 指针改漏 | `speccheck` 报悬空引用时逐条对；**不要因为「红灯」就把 `speccheck` 的判据放松** |

---

## 6. 本任务不做

- 不动 `max_file_bytes` 默认值（`config.go:18`）
- 不动归档任务的 48 条清单条目（design.md §5）
- 不开放 `decisions/` 注入，不建 notes 目录，不建任何 `index.md` 于 `decisions/`
- 不压缩存量 spec 正文里的因果段落（本任务只落约定，design.md §4.3）
- 不改 `injection-chain.md` 的预算默认值，只在必要时补一条「闸门与预算同源」的指向