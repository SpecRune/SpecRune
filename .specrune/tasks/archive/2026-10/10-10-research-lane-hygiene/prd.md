# research 车道卫生：参考代码快照不进仓库

## 目标与价值

调研（research）子代理会自己把"参考的代码"复制进任务目录，落到
`<taskDir>/research/_refs/`（一个 PR 增加 research 能力后在若干项目里实测观察到）。
这类产物随任务归档**进仓库**，既冗余又与"任务工件面"的定位冲突。

本任务把 research 车道的**仓库可见面收敛为"只有报告 `.md`"**：

- **C（证据不落副本）**：引用参考代码一律走证据卡 `sources[].path`（`file:line`）+ `revision`，靠 `git show <rev>:<path>` 重放，不复制代码进任务目录。
- **A（机制保证）**：模板明令禁止越界产物 + `doctor` 增闸门检出越界产物。

## 已确认事实（2026-10-10 实测）

- **specrune 代码里没有任何"产生 `research/_refs/`"的功能**：`git grep _refs` 全仓仅 `core/internal/ipc/methods.go:125` 的 `spec_refs`；全历史无 `*_refs*` 新增文件。`_refs/` 是**调研子代理在 `research/` 车道内自建**——它的模板只约束"只写 `<taskDir>/research/`"，未禁止建子目录/非 `.md`，而它持有 `write`/`bash`（Pi 版 `tools: read, write, bash, find, grep`）。
- **research 代理模板活在多处**：
  - 三平台源（编译期嵌入）：`core/internal/trellis/{ccplatform,ocplatform,piplatform}/agents/specrune-research.md`。
  - 各平台安装副本（随 `init` 写进仓库；本仓安装位当前**不存在**——`agents_consistency_test.go` 对不存在的安装位是"存在才锁，跳过"）。
  - 独立变体：`core/internal/trellis/codexplatform/agents/specrune_research.toml`（`developer_instructions`，措辞不同）。
- **既有护栏**：`core/internal/trellis/agents_consistency_test.go` 已锁三源 `## Evidence card` 节同构 + 安装副本与源**逐字节一致**。改模板必须六处同批，否则测试红。
- **`doctor` 已在扫 `research/`，但正是它主动放过越界产物**：`core/internal/trellis/doctor.go:78-81` 对 `f.IsDir() || !strings.HasSuffix(name, ".md")` 直接 `continue`——子目录与非 `.md` 文件当前无人发现。
- **`doctor` 未接 CI**：`.github/workflows/ci.yml` 只跑 `task test` / `task lint` / `task build`。`doctor` 退出码：errors>0 → 1，仅 warnings → 0。
- **`archive/` 在 `doctor` 里整体豁免**（历史不追责，`req:subagents#codex-scope-assets`）：已归档任务里的旧 `_refs/` 不会被翻旧账。

## 需求

- **C**：research 只产报告 `.md`；参考代码用 `file:line` + `revision` 溯源，不落副本。
- **A1（模板禁令）**：三平台 research 模板 + 安装副本 + codex 变体，在"Stay in your lane"处明确：只写 `<slug>.md`，**不得建子目录、不得把引用到的源码复制进任务目录**。
- **A2（doctor 闸门）**：`doctor` 把 `research/` 下的**子目录**与**非 `.md` 条目**列为问题（替换 `doctor.go:78-81` 的静默跳过）。
- `archive/` 豁免不变。

## 关键决策（已定）

- **闸门严重度 = 违规（errors，退出码 1）**（2026-10-10 用户拍板）。理由：车道越界是确定的契约违反，与 `doctor` 既有的结构性错误（坏卡 / 引用悬空）同级，`errors` 才让脚本 / CI 据以拦人。
  - 副作用（已知并接受）：活跃任务里若留了 `.txt` 等非 `.md` 产物会转红；`archive/` 仍豁免。
- **判据 = 子目录 + 非 `.md` 条目都禁**（承 A 的措辞"只准 `<slug>.md`"）。
- **codex 变体模板不改**：codex 代理指令是 `Do not edit files`，本就不落文件，无此风险。
- **`doctor --fix` 不处理越界**：机器不删内容，只报。

## blocking 开放问题

（无）

## 验收草案

- [ ] 模板多处同步（三源 + 现有安装副本 + codex 变体），`TestResearchAgentEvidenceCardConsistency` 绿（安装副本存在时逐字节一致）
- [ ] `doctor` 对"`research/` 下存在子目录"和"存在非 `.md` 文件"各报出（负例测试）；干净仓零误报
- [ ] `archive/` 仍豁免（既有测试 `TestDoctorArchiveAndEmptyExempt` 不破）
- [ ] 规格同步：research 产物形态（`req:injection-chain#subagent-dispatch`）+ doctor 覆盖面（`req:subagents#codex-host-integration`）
- [ ] `task test` / `task lint` / `specs --check` 绿

## 不在范围

- 收调研代理的工具（去掉通用 `write`/`bash`）——"硬写路径执法"轴，本轮不做。
- 把 `doctor` 接进 CI。
- 抽取/清理已归档任务里的历史 `_refs/`。
