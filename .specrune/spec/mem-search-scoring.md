# `mem search` 评分与作用域契约

> 从 [sessions-memory.md](./sessions-memory.md) 拆出；归档路径、journal 读侧、逐会话权威记录与 session log 见 req:sessions-memory#archive-path-self-discovery。

## `mem search` 评分与作用域契约 {#mem-search-scoring}

修复 issue #9 后固定下来的对外契约：下列四条是行为语义，且 `--json` 键集与文本渲染格式不变（req:mem-search-scoring#search-external-shape）。

验证：go test ./internal/mem ./internal/cli。

### 命中计数轮级化 {#hit-count-per-round}

命中统计的单位是**有命中的轮数**，不是 token 出现次数：一轮命中当且仅当每个关键词 token（大小写不敏感）都出现在该轮，命中时按角色计 1 次，与该轮内重复次数无关。摘录排序仍用 token 出现位置与词频，不参与命中计数。

验证：go test ./internal/mem（轮级命中计数断言）。

### 排序：广度优先、密度破平 {#sort-breadth-first-density}

稳定排序三级键：先比加权讨论广度（用户轮计 3、助手轮计 1），同分比密度（广度/总轮数），最后比最近活跃。排序语义是「真正讨论该主题的轮数越多越靠前；广度相同更聚焦靠前」——密度从主排序键降为破平信号，避免词频灌爆的注入型会话霸榜。

验证：go test ./internal/mem（排序三级键与稳定排序断言）。

### cwd 大小写归一（darwin / windows） {#cwd-case-normalization}

项目作用域比较前对两侧路径做大小写归一，仅限大小写不敏感的文件系统（darwin/windows），linux 保持逐字节大小写敏感。这是宿主文件系统形态归一，不是 JS `toLowerCase` 语义，因此用 `strings.ToLower` 而非 jscompat，也不用 `EvalSymlinks`。仅改检索作用域判定，其它聚合键不在范围内。

验证：go test ./internal/mem（平台条件与作用域判定断言）。

### `--cwd all` 保留字 {#cwd-all-reserved}

未给 `--global` 时 `--cwd all` 视为跨项目检索，等价于 `--global`：不按项目限定、scope 显示 global，不再被拼成 `<cwd>/all`；`mem help` 提示这一等价。不新增旗标。

验证：go test ./internal/cli ./internal/mem（`--cwd all` 等价与 help 断言）。

### 对外形状不变 {#search-external-shape}

`--json` 的键集、顺序与字段名不变；文本渲染字段位置与分隔符不变。变更的只是计数单位与排序语义：`score` 从密度改为广度，命中数从 token 次数改为轮级次数。

验证：go test ./internal/cli ./internal/mem（`--json` 形状与评分断言）。
