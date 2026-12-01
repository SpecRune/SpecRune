# 设计：追踪平台模式

## 架构与边界

```
                  ┌──────────────────────────────┐
                  │ specrune (模式判定)           │
                  │ ModeFor(root) → local|online │
                  └───────┬──────────────┬───────┘
             local(现状)  │              │  online
                          ▼              ▼
              ┌────────────────┐  ┌──────────────────────┐
              │ CreateTask 写   │  │ CreateTask 只写       │
              │ task.json+prd  │  │ task.json + 2 jsonl   │
              │ +2 jsonl       │  │ （正文进 issue）       │
              └────────────────┘  └───────┬──────────────┘
                                          │
                      ┌───────────────────┼────────────────────┐
                      ▼                   ▼                    ▼
             tracker.Platform      taskdoc 缓存层       注入 / 闸门 / 展示
             (HTTP 契约,不变)      .runtime/tasks/<slug>  读缓存，不联网
```

- `core/internal/tracker/` 保持纯 HTTP 契约（Name/Probe/Get/Create/Update），不认识文件布局，也不新增方法。
- 新模式判定与本地文件布局只出现在 `specrune` 包：`ModeFor(root)` 读配置，`CreateTask` 依模式分支。
- 远端正文的本地镜像集中在一个新文件 `core/internal/specrune/taskdoc.go`，它是**唯一**碰 `.specrune/.runtime/` 的正文层；注入、闸门、`task show` 都经它读。
- 写入方向永远是「先远端、后缓存」：命令成功才更新缓存，缓存没有独立真相。

## 数据流与契约

| 动作 | 本地模式 | 在线模式 |
|---|---|---|
| `task create` | task.json + prd.md + 2 jsonl | task.json + 2 jsonl；issue 用 description 建出，`meta.tracker` 记 `platform:owner/project#N` |
| PRD 正文 | `prd.md`（权威） | issue body（权威） |
| design / implement 正文 | `design.md` / `implement.md` | issue 评论，首行固定 marker `<!-- specrune:design -->` / `<!-- specrune:implement -->`，有则更新、无则新建 |
| 子代理清单 | `implement.jsonl` / `check.jsonl`（git） | 同左（git） |
| 正文缓存 | 无 | `.specrune/.runtime/tasks/<slug>/body.md`（gitignored，可删） |
| 注入 | 读本地产物（现状） | 读缓存；缓存缺失则不注入该条目，并在注入块首行留一句「正文缓存缺失，跑 `specrune task doc <任务> --refresh`」 |
| 拆分闸门 | 解析 prd.md（现状） | 解析缓存正文；无缓存计 0，不阻断（与现状同语义） |
| 漂移 | 不适用 | `task doc <任务> --refresh` 比对远端 body 与缓存，不一致时报告**哪几节**变了并以远端覆盖缓存；`task show` 能联网时也判定一次、只报不改 |

配置编码（向后兼容优先）：

```yaml
external_tracker:
  mode: online        # 缺省 local；local = 今天的行为（含 link/push/pull 镜像语义）
  platform: github    # github | gitlab | azure-devops
  owner: acme
  project: widget
  token_env: GITHUB_TOKEN
```

`mode` 缺省 `local`，因此已配 `external_tracker` 的老仓库行为不变；`init` 选在线才写 `mode: online`。

## 命令面增量

- `specrune task doc <task> <prd|design|implement> [--show|--set --stdin|--refresh]`：在线模式下的正文读写；本地模式下 `--show` 直接读文件，`--set` 写文件，命令面统一。
- `specrune tracker adopt <task> [--remove]`：把已存在的本地 `prd.md` 推成 issue body，`--remove` 才删本地文件；不自动执行。
- `specrune init` 新增归属询问与 `--tracker <local|github|gitlab|azure-devops>`、`--tracker-owner`、`--tracker-project`、`--token-env` 旗标（非交互路径）。

## 兼容与迁移

- 本地模式逐字节不变：`CreateTask` 的现有测试即为回归锁。
- 在线模式下遇到残留 `prd.md`：视为过期快照（不参与注入），`task show` 单列一行「本地残留」，`task tracker adopt` 迁进远端并删除。
- 回退：把 `mode` 改回 `local`（`specrune init --tracker local` 只改这一行）即恢复旧行为；本地 md 用 `specrune task doc <任务> <文档> --set --stdin` 从缓存/远端写回。
- 归档：`task archive` 在在线模式下若本地记的远端状态仍是 open/active，打印一条 `specrune task tracker push <任务>` 提示，不自动推送。

## 决策摘要

**D1 模式用显式 `mode` 键，缺省 local**
- 选择：`external_tracker.mode`，缺省 `local`。
- 原因：靠「段存在即在线」会让已配 mirror 的老仓库静默换语义。
- 代价/权衡：多一个键、多一处校验；换来行为可预测。
- 影响范围：config 读写、`init`、`CreateTask`、各 skill 文本。
- 重新评估条件：若 mirror 语义最终被删除，`mode` 可退化为二值推断。

**D2 在线模式本地只留 `task.json` + 两个清单（git），正文缓存放 `.runtime`**
- 选择：`task.json`、`implement.jsonl`、`check.jsonl` 入库；PRD/design/implement 正文与缓存都不入库。
- 原因：清单是给子代理的机器输入，需在 PR 里可审；正文是人的文档，双份即双写。
- 代价/权衡：git 里看不到需求正文（历史在 issue 里）；离线只能读缓存。
- 影响范围：`CreateTask`、`context.go` 注入、`decompose.go` 闸门、`doctor`。
- 重新评估条件：若使用者反馈「PR 评审时要看需求正文」，再加 `task doc show --embed` 输出到 PR 描述。

**D3 prd → issue body，design/implement → 带 marker 的评论**
- 选择：body 只放需求；设计与执行计划用评论。
- 原因：body 只能整体覆写，评论天然追加；这也顺手堵上「push 每次覆写正文」的洞。
- 代价/权衡：三份内容分散在 body 与评论，`task doc show` 要合并展示。
- 影响范围：`taskdoc.go`、`tracker` 的 Update 调用点、漂移比对。
- 重新评估条件：平台评论接口限制（如 Azure 讨论区语义不同）导致读回不可靠时，退回 body 分节。

**D4 注入与闸门只读缓存，绝不联网**
- 选择：缓存缺失时降级为空条目，不阻塞。
- 原因：注入是每 prompt 一次且 fail-open，网络进这条路径等于给每个提示加延迟和失败面。
- 代价/权衡：正文新鲜度靠显式 `--refresh`。
- 影响范围：`context.go`、`decompose.go`、`taskdoc.go`。
- 重新评估条件：若宿主支持异步预取（后台刷新缓存），可加后台拉取，但仍不阻塞注入。

## 备选方案

- **A. 保守：只把 `prd.md` 换成 issue 引用**（本地仍生成 design/implement/jsonl）。否决：需求仍是「issue 正文 + 本地引用」两处，双写没消除。
- **B. 完全远端：本地不落 `task.json`**。否决：`task list/start/archive`、会话指针、worktree 绑定全要走 API 或缓存，离线不可用，改动面最大。
- **C. 用 gh / glab / az CLI 作后端**。否决（用户已定）：三个运行时依赖 + 输出解析漂移，收益只是补齐 Azure 状态字段。
- **D. 自动双向同步（轮询 / webhook）**。否决：需要常驻进程，与「一次命令一次执行」的 CLI 形态冲突。
- **E. design/implement 也塞进 issue body 分节**。否决：body 整体覆写，追加语义差，评论更合适。

## 实施偏离（写码时确认）

| 设计稿 | 实际实现 | 理由 |
|---|---|---|
| design / implement → issue 评论（D3、备选 E 被否决） | 三份正文都放 issue body 的 marker 分节 | D3 自带的重新评估条件命中：三平台评论接口语义不一（Azure work item comments 历史上是 HTML），body 分节只需一次 `Update`、单一路径可测；代价是 body 整体覆写，`UpsertDocSection` 保证未改动分节逐字保留 |
| 配置键 `platform: github` | `type: github` | 11-30 已落盘的段与 `tracker.Config.Type` 字段名不变，新增 `mode` 就够；改键名等于要求老仓库迁移 |
| `specrune tracker adopt` | `specrune task tracker adopt` | 已有一级命令 `task tracker`，不再在根上开第二张表 |
| `task doc show --refresh` | `task doc <任务> --refresh` | `--show` 是默认动作，不该成为 `--refresh` 的前置；两者互斥会白白多一层判定 |
| 无主文本（首个 marker 前）算 prd | 只在没有 prd 分节时算 prd | 已有 prd 分节时，这段是 issue 自己的描述；`--set prd` 只改分节，不吞掉它 |

## 风险与回滚点

- 风险：把 `.runtime` 缓存当权威（有人手改缓存）。缓解：缓存文件首行写来源与拉取时间，`--refresh` 永远以远端覆盖。
- 风险：`CreateTask` 里先建 issue 后写 task.json，失败留下远端孤儿。缓解：Create 成功后立刻写 task.json；失败时输出 issue 号码并提示 `tracker link` 认领。
- 风险：平台 body 体积上限（GitHub 65k）。缓解：超限报错，不静默截断。
- 回滚：`mode: local` 一行即回；新增命令都可缺省不调用。
