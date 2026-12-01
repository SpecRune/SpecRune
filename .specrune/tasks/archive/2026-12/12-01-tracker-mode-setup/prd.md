# 追踪平台模式：setup 选择本地或在线

## Goal

把「任务的权威在哪」变成初始化时的一次显式选择，并让在线模式不再产生本地副本：

- 用户在 setup 阶段选择任务归属——本地（现状，零变化）或在线平台（GitHub / GitLab / Azure DevOps）。
- 选择在线时，需求正文以 issue 为权威，本地不再复制 `prd.md` / `design.md` / `implement.md`，消除「issue 与本地 md 双写、无人对账」的缺陷。
- 选择本地时，行为与今天完全一致（`external_tracker` 仍可后配，link/push/pull 语义不变）。

## Confirmed Facts

- 现状把本地当权威、外部当镜像：`11-30-external-task-tracker` 的 design D1 明确「不做 bidirectional sync，只做显式 link/push/pull」，但没定义对账规则，于是出现五个一致性洞（push 覆写正文、push 无条件重写远端状态、Create 写回非原子可产生远端孤儿、pull 写 `tracker_remote_state` 无读者、`pr_url` 被挪用来存 issue URL）。
- `core/internal/specrune/store.go:555-573`：`CreateTask` 必写 `task.json` + `prd.md`；子代理平台还建 `implement.jsonl` / `check.jsonl`。
- `core/internal/specrune/context.go:702-725`：`artifactCandidates` 逐个 `fileExists` 过滤，缺 `prd.md` 不报错，只是注入里没有需求条目。
- `core/internal/specrune/decompose.go:94`：拆分闸门解析 `prd.md` 复选框，解析失败计 0、不阻断 `task start`。
- 上下文注入是每 prompt 一次且 fail-open，因此**网络不能进注入路径**：在线内容必须有本地缓存。
- `core/internal/cli/misc.go:126-140`：`specrune init` 已有交互菜单（重初始化菜单），tracker 选择可挂在同一处；非交互路径需要对应旗标。
- `core/internal/tracker/tracker.go` 的 `Platform` 接口（Name/Probe/Get/Create/Update）已把后端隔离，访问方式不变。
- 用户已定：访问后端维持 stdlib REST，不引入 gh / glab / az CLI 依赖。

## Requirements

1. **归属选择**：`specrune init`（及重新初始化路径）询问「任务归属：本地 / GitHub / GitLab / Azure DevOps」，答案写入配置；非交互时用旗标表达。选择结果决定后续 `task create` 生成什么。
2. **本地模式零变化**：选本地时 `task create` 仍生成 `task.json` + `prd.md`（子代理平台仍生成两个 jsonl），`link/push/pull` 语义与当前实现一致。
3. **在线模式不落产物副本**：选在线时 `task create` 不再生成 `prd.md` / `design.md` / `implement.md`，本地任务目录只保留任务身份所需的最小文件（已定：`task.json` 是唯一入库的身份文件；正文缓存写 `.specrune/.runtime/`，该目录已被 `.specrune/.gitignore` 忽略、可删可重建）。
4. **需求正文以 issue 为权威**：在线模式下需求写在 issue（创建时推送），本地只读缓存；`specrune task show` 能直接看到远端正文与状态。
5. **一致性可观测**：本地与远端状态不一致时，有命令能报出差异（漂移），不再静默覆写。
6. **迁移不自动**：已存在的本地任务不因切换模式被自动推送；需要显式命令。
7. **离线可用**：注入与 `task show` 在无网络时退化为读缓存，不报错阻塞。

## 已决

- 在线模式本地只留 `task.json` + `implement.jsonl` / `check.jsonl` 作为入库文件；正文与缓存分离，缓存放 gitignored 的 `.specrune/.runtime/`（目录已存在，语义是「可删、自动重建」）。
- 需求正文以 issue 为权威；`design.md` / `implement.md` 的正文进 **issue body 的分节**（见 design.md「实施偏离」：评论 API 三平台语义不一，改用分节，一次 Update 走完，天然避开 push 覆写正文的洞）。
- 三个规划/执行 skill（brainstorm / implement / review）的文本要跟着改：有 issue 就写 issue，没有才写本地 md。

## 交付物

- 配置与 `init` 询问：`external_tracker.mode`（local/online，缺省 local）+ 平台段 + `--tracker` 旗标。
- `task create` 的分支行为：在线模式不生成 `prd.md`，正文缓存写 `.runtime`。
- 命令面增量：`task doc`（正文读写/刷新）、`tracker adopt`（显式迁移）。
- skill 文本与 spec 同步：brainstorm/implement/review 改为「在线写 issue」。

## 验收标准

- [x] 非交互 `init` 用旗标选定归属后，配置能读出该选择（`.specrune/config.yaml` 的 `external_tracker.mode`，`task show` 也显示）；重跑 `init` 不覆盖已有选择。
- [x] 选本地时，`task create` 生成的目录内容与当前实现逐文件一致（回归测试锁定）。
- [x] 选在线时，`task create` 不再生成 `prd.md` / `design.md` / `implement.md`，正文缓存落在 `.specrune/.runtime/` 且不进 git。
- [x] 选在线时创建的任务，`task show` 能显示 issue 正文与远端状态；断网时读缓存且不报错。
- [x] 对同一任务连续两次 `task show`（远端在此期间被人工改过）能报出漂移，而不是静默覆盖。

## Out of Scope

- 更换访问后端（不引入 gh / glab / az CLI）。
- 在线模式下把 `design.md` / `implement.md` / 两个 jsonl 清单也搬到远端（本轮先定需求正文归属）。
- 自动双向同步、定时轮询、webhook。

## Open Questions

（无阻塞项。已决：在线模式本地只留 `task.json` + 两个 jsonl（git）、正文与缓存分离；`design.md` / `implement.md` 正文进 issue body 的分节；模式是仓库级，已有本地文件的任务按快照处理、不强制迁移。）

非阻塞风险（已写入 design.md 风险节）：远端 orphan、body 体积上限、缓存被手改。
