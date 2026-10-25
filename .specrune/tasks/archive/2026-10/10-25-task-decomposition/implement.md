# 实施计划：复杂任务拆分机制

## 前置检查

- [ ] `specrune task start 10-25-task-decomposition` 之前补 `implement.jsonl` / `check.jsonl`
- [ ] 确认工作树干净（当前只有本任务目录未提交）

## 实施顺序

依赖图（本任务内部切片，不是 SpecRune 的子任务——本任务本身就是一次实现）：

```
1 schema ──> 2 判据 ──> 3 start 闸门 ──> 6 validate 条款
                  └──> 4 next 查询 ──┘
             5 finish 闸门（依赖 1）
                        └──> 7 引导面 ──> 8 spec 更新 ──> 9 测试收口
```

### 1. 盘格式：`task.json` 新字段

- [ ] `core/internal/trellis/store.go:47` 字段白名单登记 `depends_on`、`decompose_reason`
- [ ] `store.go:541` 新建任务的默认值补 `"depends_on": []`、`"decompose_reason": ""`
- [ ] `core/internal/trellis/task.go` 的 `Task` 结构体加 `DependsOn []string`、`DecomposeReason string`，`fromRaw` 读入
- [ ] `core/internal/trellis/rename.go:143` 那个遍历 `children` / `subtasks` 的循环**加上 `depends_on`**
- [ ] `core/internal/cli/task.go` `taskShow` / `taskList` 的输出回声两个字段（空则不显示）

验证：`go test ./core/internal/trellis/...` 全绿；构造一个含 `depends_on` 的任务目录，`rename` 后依赖仍指向新目录名。

### 2. 复杂度判据

- [ ] 新建 `core/internal/trellis/decompose.go`
  - `type Complexity struct { Acceptance, Deliverables, ThresholdAcc, ThresholdDel int; Over bool; Reasons []string }`
  - `func TaskComplexity(prdPath string) Complexity`：解析 `## 验收标准`/`## Acceptance Criteria` 的 checkbox 行、`## 交付物`/`## Deliverables` 的列表行
  - 阈值默认 5 / 3，可被 `task.json.meta.decompose_threshold`（形如 `5/3`）覆盖
- [ ] 文件名变体（`acceptance-criteria.md` 之类）不在范围内，只读 `prd.md`

验证：单测覆盖「标题缺失 → 0 条不报错」「checkbox 与普通列表区分」「阈值覆盖生效」。

### 3. `task start` 闸门

- [ ] `core/internal/cli/task.go:267` `taskStart` 在 `requireRepo` 之后、绑定之前插入 `checkDecomposition`
- [ ] 新命令 `task set-decompose <任务> <理由>` 写 `decompose_reason`（空理由 = UsageError）
- [ ] 报错文案按 design.md「闸门语义」那段双路径模板

验证：四条分支各一个测试——有子任务放行、有理由放行、超阈值拒、未超阈值无理由拒。退出码参照 `taskValidate` 的既有约定（problems → 1，用法错 → 2）。

### 4. `task next`

- [ ] `core/internal/trellis/decompose.go` 加 `func NextSubtasks(root, parentRef string) (ready []string, blocked map[string][]string, warnings []string, err error)`
- [ ] `core/internal/trellis/decompose.go` 加 `func DepSatisfied(root, ref string) bool`（终态即满足，`canceled` 不算）
- [ ] `core/internal/cli/task.go` 加 `taskNext`，注册进 `cli.go` 的分派与帮助
- [ ] `--json` 载荷形状按 design.md

验证：依赖未完成 → 进 blocked；依赖完成 → 进 ready；依赖指向陈旧任务 → warnings 非空且不 panic。

### 5. `task finish` 父任务闸门

- [ ] `core/internal/trellis/store.go` `FinishTask` 加子任务检查
- [ ] `core/internal/cli/task.go` `taskFinish` 加 `--force`
- [ ] `--json` 载荷加 `bypassed` 数组

验证：子任务 in_progress → 拒；全部 completed → 放行；`--force` → 放行且 blessed 列表非空。回归：无子任务的任务行为不变。

### 6. `task validate` 三条条款

- [ ] `core/internal/trellis/validate.go`（或 `ValidateProject` 所在处）追加悬空 / 跨父 / 成环三条
- [ ] 成环用 DFS，问题文本给出环路径

验证：三个构造用例各一条 problem，退出码 1。

### 7. 引导面

- [ ] `.agents/skills/specrune-brainstorm/SKILL.md`：Planning flow 插入「拆分判定」子步；Preconditions 示例补 `--parent` / `--depends-on`；Artifact rules 要求两个可解析标题
- [ ] `core/internal/trellis/spectemplates.go` 的 native / tdd 模板：`no_task` 与 1.0 步骤加拆分判定的问句
- [ ] `core/internal/trellis/scaffold.go` 的 `task.json` 说明行提到新字段
- [ ] 根帮助 `core/internal/cli/cli.go` 与 task 帮助补新命令
- [ ] `.specrune/workflow.md` 安装副本与本仓 skill 副本同提交更新

### 8. 规格更新

- [ ] `.specrune/spec/task-lifecycle.md` 新增一节「任务拆分与依赖」，含 {#dep-satisfied} 判据
- [ ] `.specrune/spec/cli-commands.md` / `guides/cli-command-inventory.md` 登记新命令
- [ ] `backend/disk-format.md` 登记两个新字段
- [ ] `specrune specs --check` 通过

### 9. 收口

- [ ] `go build ./core/... && go vet ./core/...`
- [ ] `go test ./core/...`
- [ ] `specrune doctor`

## 风险文件与回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `trellis/rename.go:143` | 漏改 `depends_on` 会让重命名后依赖静默悬空 | 加测试；回滚只需恢复该循环 |
| `trellis/store.go` `FinishTask` | 闸门写错会让「完成」不可达 | 闸门逻辑独立函数，一行 `if` 可摘 |
| `cli/task.go` `taskStart` | 闸门误拦把所有人都挡住 | `meta.decompose_threshold=9999/9999` 热关闭硬阈值层 |
| `spectemplates.go` | 模板文本改动会触发全平台副本重生成 | 单一提交内改模板 + 安装副本 |
