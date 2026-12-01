# 外部任务追踪平台集成 —— 技术设计

## 问题

SpecRune 目前把任务管理全做在本地 md 文件上。mattpocock/skills 的 software-factory 把 ticket tracker 分成 6 类，其中 repo-native（当前）与 git-host tracker（GitHub/GitLab）及 agent-native dev tracker（Azure DevOps Boards）是两类截然不同的存储模型：前者是"任务 = 仓内文件"，后者是"任务 = 网络资源 + 本地缓存"。要加"用常见外部平台管理任务"的能力，需要决定：

1. 存储形态：本地 task.json 是否保留为权威？（是）
2. 状态映射：三个平台的状态语义都不完整（GitHub/GitLab 只有 open/closed；Azure 是自由字符串），怎么映射 planning/in_progress/completed/canceled？
3. 配置形态：token 放哪？（env，不放 config）

## 决策

### D1. 本地 task.json 保留为权威，外部平台是镜像

- 本地任务（task.json + prd.md + implement.jsonl 等）继续是权威；外部 issue/work item 是同步产物。
- `meta.tracker` 存复合标识 `platform:owner/repo#number`（GitHub/GitLab）或 `platform:org/project#id`（Azure），记录关联关系。
- `pr_url` 存 web URL，用于一行展示。
- **不做 bidirectional sync**：任何自动同步都会引入循环；第一版只做显式命令 `link` / `push` / `pull`。

### D2. 状态映射（GitHub / GitLab）

| SpecRune status | GitHub | GitLab |
|---|---|---|
| planning | open | opened |
| in_progress | open | opened |
| completed | closed (state_reason=completed) | closed |
| canceled | closed (state_reason=not_planned) | closed |

Azure DevOps 第一版**不做状态同步**（System.State 依赖 process，需要用户显式配置），只做 link + push title/body。

### D3. 配置形态

`.specrune/config.yaml` 新增顶层段：

```yaml
external_tracker:
  type: github          # github | gitlab | azure-devops
  owner: my-org         # GitHub/GitLab: repo owner 或 group; Azure: organization
  project: my-repo      # GitHub: repo name; GitLab: project path; Azure: project name
  token_env: GITHUB_TOKEN   # env var 名；token 值绝不写入 config
```

`token_env` 指向一个 env var，token 只从 env 读。config 里只存 env var 名。

### D4. 代码形态

- 新增 `core/internal/tracker/` 包，定义 `Platform` interface：`Create` / `Get` / `Update` / `Probe`。
- 每个平台实现一个文件（`github.go`、`gitlab.go`、`azure.go`），沿用 upgrade.go 的 Deps 模式（生产路径装配默认值，测试经 httptest 注入替身）。
- `core/internal/cli/task.go` 新增 `case "tracker"` 分发。
- 状态写入本地仍走 `SetTaskStatus`（不绕过白名单），外部平台只收到状态推送。

### D5. CLI 形态

```
specrune task tracker init              # 读配置 + 探测平台 + 写 meta.tracker（探测失败则报错）
specrune task tracker link <task> <url> # 把已存在的本地任务关联到已存在的外部 issue
specrune task tracker push <task>       # 把本地状态推到外部平台
specrune task tracker pull <task>       # 从外部平台读回状态，写 meta.tracker（只读，不改本地 status）
```

## 备选方案

### 备选方案 A：让外部平台成为权威（本地只缓存）

- **优点**：平台成为单一事实来源。
- **缺点**：破坏现有本地任务模型（task.json + 归档 + 会话指针都依赖本地）；破坏 git-tracked 的任务历史。**否决**。

### 备选方案 B：不存 meta.tracker，用 pr_url 推断

- **优点**：更简单。
- **缺点**：pr_url 本来存的是 PR 链接，语义不同；推断失败时找不回平台。**否决**。

### 备选方案 C：在任务归档时自动 push

- **优点**：自动化。
- **缺点**：任何自动行为都会让 agent 在没问的时候写外部平台。**否决**——第一版只做显式命令。

## 权衡

- 本地权威 vs 外部权威：选本地权威，外部是镜像。原因：本地任务模型是 SpecRune 的核心，外部平台是附加能力。
- 状态映射简化：GitHub/GitLab 只有 open/closed，planning 和 in_progress 都映射到 open。代价是平台侧看不出任务进度，但避免了依赖 preview 状态。
- Azure 不做状态同步：第一版只做 link + push。代价是 Azure 用户需要自己在平台上维护状态；好处是不需要 process 配置，不会误写不存在的 state。
