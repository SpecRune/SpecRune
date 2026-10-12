# `mem search` 评分与作用域契约

> 从 [sessions-memory.md](./sessions-memory.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；归档路径、journal 读侧、逐会话权威记录与 session log 见 req:sessions-memory#archive-path-self-discovery。

## `mem search` 评分与作用域契约（2026-10-09 追加） {#mem-search-scoring}

修复 issue #9 的三处缺陷后固定下来的对外契约。四条都是**行为语义**，
`--json` 键集与文本渲染格式不变（req:mem-search-scoring#search-external-shape）。

### 命中计数轮级化 {#hit-count-per-round}

`Hit.UserCount` / `Hit.AsstCount` / `Hit.Count` 的单位是**有命中的轮数**，不是
token 出现次数。一轮命中当且仅当**每个**关键词 token（大小写不敏感）都出现在
该轮里；命中时该轮按角色计 1 次：用户轮 `UserCount++`，否则 `AsstCount++`，
与该轮内 token 重复出现多少次无关。`Hit.Count = UserCount + AsstCount`。

同一轮内关键词出现 N 次只计 1。摘录排序仍使用 token 每次出现的位置与词频
（覆盖率、稀有度），它不参与命中计数。

### 排序：广度优先、密度破平 {#sort-breadth-first-density}

```
breadth(h) = 3*h.UserCount + h.AsstCount            // 加权讨论广度，即 Match.Score
density(h) = h.TotalTurns==0 ? 0 : breadth(h)/h.TotalTurns
```

`SearchMemSessions` 按三级降序排列（保持稳定排序）：先比 `Score`（广度），
同分再比密度，最后比最近活跃 `Recency`。语义是「真正讨论该主题的轮数越多越
靠前；广度相同时更聚焦（密度高）的靠前」——密度从旧版的主排序键降为破平信号，
避免词频灌爆的注入型会话霸榜。

### cwd 大小写归一（darwin / windows） {#cwd-case-normalization}

`sameProject` 在比较前对两侧路径做大小写归一，但**仅限大小写不敏感的文件系统**：
`GOOS == "darwin" || GOOS == "windows"`。linux 保持逐字节大小写敏感不变。

这是**宿主文件系统**的形态归一（同一物理目录的不同大小写形态应命中），不是
JS 的 `toLowerCase` 语义，因此用 `strings.ToLower` 而非 `jscompat`，也不使用
`EvalSymlinks`（后者不纠正大小写）。仅改检索作用域判定的 `sameProject`；
`ListMemProjects` 聚合键等其它比较点不在范围内。

### `--cwd all` 保留字 {#cwd-all-reserved}

未给 `--global` 时，`--cwd all` 视为跨项目检索，等价于 `--global`：不按项目
限定（内部 `Filter.Cwd == ""`，scope 显示 `global`），不再被 `filepath.Abs`
拼成 `<cwd>/all`。`specrune mem help` 提示这一等价。`--global` 旗标本身早已
存在，不新增。

### 对外形状不变 {#search-external-shape}

`--json` 的键集与顺序、字段名（`score` / `hit_count` / `user_count` /
`asst_count` / `total_turns`）不变；文本渲染字段位置与分隔符不变。变更的只是
计数单位与排序语义：`score` 由旧版密度 `(3*u+a)/turns` 变为广度 `3*u+a`，
`hit_count` 等由 token 次数变为轮级次数。
