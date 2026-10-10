# Design · mem search issue#9

## 1. 架构与边界

改动全部落在既有层的边界内，不新增包、不改守护进程面：

- `core/internal/mem/search.go` —— 命中统计（轮级化）与评分函数。
- `core/internal/mem/sessions.go` —— `SearchMemSessions` 的排序三级。
- `core/internal/mem/filter.go` —— `sameProject` 的大小写归一。
- `core/internal/cli/mem.go` —— `--cwd all` 保留字识别 + 帮助提示。
- `docs/需求规格.md` / `docs/功能对比-与上游Trellis.md` —— 行为权威与对外对比。
- 测试：`core/internal/mem/{search,sessions,filter,helpers,api}_test.go` 及
  `core/internal/cli/mem_test.go`。

## 2. 数据流与契约

### 2.1 命中统计（R1）

`SearchInDialogueOpts` 逐轮判定：一轮命中当且仅当**每个** token 都出现。命中时：

- `RoleUser` → `UserCount++`；否则 `AsstCount++`（每轮只 +1，与该轮内 token 出现次数无关）。
- `Count = UserCount + AsstCount`（命中轮数）。

`positions` / `tokenFreq` 仍按 token 每次出现收集——它们只服务摘录排序（覆盖率与
稀有度），不参与命中计数。原有 `turnHits` 变量随之删除。

### 2.2 评分与排序（R2）

```
breadth(h) = 3*h.UserCount + h.AsstCount          // 加权讨论广度
density(h) = TotalTurns==0 ? 0 : breadth(h)/TotalTurns   // 原「密度」，降为破平
```

`SearchMemSessions` 排序三级（全部降序）：

1. `Score`（= `breadth`）——讨论该主题的轮数越多越靠前。
2. `density`——轮数相同则更聚焦的会话靠前。
3. `Recency`——最后按最近活跃。

`Match.Score` 承载广度值（`--json` 的 `score`、文本的 `score=` 同源）。

### 2.3 cwd 大小写归一（R3）

```
caseInsensitiveFS() = GOOS == "darwin" || GOOS == "windows"

sameProject(sessionCwd, target):
    a = absClean(sessionCwd); b = absClean(target)
    if caseInsensitiveFS(): a = lower(a); b = lower(b)
    return a == b || HasPrefix(a, b+sep)
```

要点：这是**宿主文件系统**的形态归一，不是 JS `toLowerCase` 语义，故用
`strings.ToLower` 而非 `jscompat`；`linux` 保持逐字节敏感。用法大小写归一而非
`EvalSymlinks`——后者不纠正大小写（issue 已指出）。

### 2.4 `--cwd all` 保留字（R4）

`memBuildFilter` 中，未给 `--global` 时取 `--cwd` 值；`raw == "all"` 视为跨项目
（`cwd = ""`，与 `--global` 收敛到同一状态），否则照旧 `filepath.Abs`。`memPrintHelp`
增加一行提示 `--cwd all` 等价 `--global`。

## 3. 兼容 / 迁移

- **wire 形状不变**：`memSearchMatchWire` 键集与顺序不变；变的是语义——
  `hit_count`/`user_count`/`asst_count` 由 token 次数变为轮级次数，`score` 由密度变为广度。
  消费方按 `score` 取 top 得到的排序从「词频灌爆」修正为「讨论广度优先」。
- **磁盘格式零改动**；不触碰 `.trellis/` 落盘契约。
- **文本渲染格式零改动**（字段位置与分隔符不变，仅数值语义变）。

## 4. 权衡

- 广度优先牺牲了「短而密一定压过长而泛」——一个 200 轮 58 命中的会话会排在一个
  30 轮 18 命中的会话之前。这是有意的：检索的首要问题是「哪份会话真正讨论了它」，
  密度只作为同广度的破平信号。被否决的替代见下。
- 轮级计数会**减小**既有 `score` 量级（注入型 450.5→4），对把 score 当绝对阈值的
  消费方是行为变更；但 score 本无标定单位，且 issue 正是针对该误导。

## 备选方案

下面逐条是「否决了什么、为什么」。

- **Bug 1 只改分子（命中轮数）仍除以总轮数** ↔ 否决。实测注入型 2.000 > 真讨论 0.650，
  仍霸榜，top-N 误导不清除，issue 的验收断言仍红。
- **Bug 1 绝对命中数不设密度破平** ↔ 否决。丢掉「聚焦度」次级信号，同级会话无法区分。
- **Bug 1 广度优先 + 密度破平** ↔ 采纳（用户裁定）。
- **Bug 2 全平台 `EvalSymlinks`** ↔ 否决。不纠正大小写，正是 issue 指出的盲区。
- **Bug 2 全平台 `ToLower`** ↔ 否决。linux 大小写敏感卷上会把两个真实不同的目录并成一个，
  是行为回归；只在 darwin/windows 归一。
- **Bug 3 直接拒绝 `--cwd all` 报用法错** ↔ 否决。用户的意图（跨项目检索）合理且可满足，
  报错不如直接实现；且与 `--platform all` 的既有对称性不符。
- **Bug 3 新增 `--global` 旗标** ↔ 已存在，无需新增。

## 5. 回滚

改动集中于 4 个源文件 + 测试 + 2 份文档，无跨模块耦合。回滚 = `git revert` 本任务提交；
无需数据迁移或状态清理。
