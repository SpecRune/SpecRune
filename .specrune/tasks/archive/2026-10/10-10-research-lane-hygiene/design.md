# 设计：research 车道卫生

## 边界与职责

- **车道定义**：`<repo>/.specrune/tasks/<task>/research/` 是**报告车道**——每个主题一个 `<slug>.md`，平铺、无子目录。任何子目录或非 `.md` 条目都是越界产物。
- **溯源职责**：参考代码不落副本，由证据卡 `sources[].path`（`file:line`）+ `revision` 承担——`git show <rev>:<path>` 即可重放，副本是冗余。
- **执法职责**：`doctor`（`core/internal/trellis/doctor.go`）把 `research/` 下任何子目录 / 非 `.md` 条目记为 `errors`，退出码 1。

三层各管一件事：模板管"别写"，doctor 管"写了能看见"。**不引入**新命令、新目录、新缓存。
（写路径的硬约束——收掉代理的 `write`/`bash`——属另一轴，本轮不做。）

## 契约变更（先改规格，再改实现）

| 规格块 | 现文 | 收紧为 |
|---|---|---|
| `req:injection-chain#subagent-dispatch` | "产物落任务 `research/` 目录并经 manifest 引用进入后续阶段" | "产物为**平铺 `.md` 报告**落 `research/`；不建子目录、不复制引用源码，参考一律用 `file:line` + `revision` 溯源" |
| `req:subagents#codex-host-integration`（doctor 契约的既有归属块） | 原无 doctor 车道校验条目 | 增一条：`research/` 下的**子目录 / 非 `.md` 条目** → `errors`（车道越界） |

## 改动点

| 文件 | 改动 |
|---|---|
| `core/internal/trellis/{cc,oc,pi}platform/agents/specrune-research.md` | `## Stay in your lane` 节增车道禁令（只写 `<slug>.md`、不建子目录、不复制源码） |
| `.opencode/agents/specrune-research.md`、`.pi/agents/specrune-research.md` | 与源**逐字节**同步（安装副本） |
| `core/internal/trellis/doctor.go`（`doctorTask`，78-81 行） | `f.IsDir() \|\| !HasSuffix(".md")` 从静默 `continue` 改为记 `errors` |
| `core/internal/trellis/doctor_test.go` | 负例：子目录、非 `.md` 各报 `error`；干净仓零误报；`archive/` 仍豁免 |
| `.specrune/spec/requirements/{injection-chain,subagents}.md` | 上表契约同步 |
| `.specrune/.template-hashes.json` | 安装副本内容变更后刷新对应哈希条目 |

**不改**：`core/internal/trellis/codexplatform/agents/specrune_research.toml`（codex 代理 `Do not edit files`，不落文件）；`cli/doctor.go` 输出形态（新错误走既有 `errors` 通道，退出码已是 `errors>0→1`）。

## 判据（精确）

对每个活跃任务的 `research/` 目录，`os.ReadDir` 的每条 entry 必须是**普通文件且以 `.md` 结尾**；否则一条 `errors`：

```
<wf>/tasks/<name>/research/<entry>: 车道越界（research 只放报告 .md；参考代码用证据卡 file:line + revision 溯源）
```

- 子目录与顶层非 `.md` 文件同罪。
- `archive/` 在 `Doctor` 入口即豁免（历史不追责），不受影响。
- `--fix` 不改此判定：机器不删内容（与"坏卡只报不修"同一条纪律）。

## 备选方案

（"否决了哪些做法 + 为什么"）

| 备选 | 否决理由 |
|---|---|
| **B：快照落 `.specrune/.state/research-refs/`**（运行期缓存） | 本仓来源靠 `revision` + `git show` 就能重放，快照是冗余；且要新造缓存目录与物化逻辑，违"简洁阶梯"。只在"仓库外 URL 来源要离线复现"时才值得，本轮不做。 |
| **闸门只查子目录，不禁顶层非 `.md`** | `research/foo.js`、`research/xx_ref.md` 会漏网；顶层 `.txt` 与子目录同属"车道越界"，分开禁需要两套判据。 |
| **闸门降为 warning（不拦退出码）** | 不拦脚本 / CI，等于只提醒；与"不进仓库"的目标不匹配。 |
| **把闸门接进 `specs --check`（借 CI）** | `req:consistency` 的扫描面按 R8 明确排除 `.specrune/tasks/**`（历史冻结）；扩面是另一处契约变更，且 `doctor` 已是 research 校验的既定出口。 |
| **收调研代理的 `write` / `bash`** | "硬写路径执法"是另一轴，改动面大（各家平台 frontmatter 工具集不同）；本轮先用"模板禁令 + 事后闸门"达成。 |
| **改 codex 变体模板** | codex 代理指令是 `Do not edit files`，本就不落文件，无 `_refs/` 风险。 |
| **`.gitignore` 兜底 `research/_refs/`** | 治标：只挡固定名字，且 `research/` 是任务工件面、要随归档提交，gitignore 会误伤报告本身；且不解决"代理乱建目录"的根因。 |

## 权衡与回滚

- **权衡**：判据只查**形态**（目录 / 扩展名），查不出被拷成 `research/xx.md` 的代码——那与报告不可区分，只能靠模板禁令 + 人审。接受。
- **兼容**：旧活跃任务若含越界产物，`doctor` 会转红；改法是把参考改成 `file:line` 引用、或把非 `.md` 挪出 `research/`。`archive/` 无影响。
- **回滚**：模板改动与 doctor 改动分属两笔，可独立 revert；纯本地改动，无数据迁移。
