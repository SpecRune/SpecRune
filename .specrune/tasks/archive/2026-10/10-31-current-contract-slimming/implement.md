# 精简现行契约：实施计划

## 开始前检查

1. 记录四个目标文件的字节数、非空行数、契约块数和 `req:` 引用数。
2. 对每个文件建立“现行规则 / 历史背景 / 守护证据 / 已退役内容”分类表。
3. 检索四个文件的外部 `req:` 引用、代码注释引用、index 收录和相邻规格指针。
4. 确认每个拟压缩的历史段都能由任务、session 或 git 追溯。

## 实施步骤

1. 先精简 `task-workflow.md`，保留状态机、可达性、恢复和守护契约。
2. 再精简 `injection-chain.md` 与 `injection-runtime.md`，合并重复的注入/降级/快照叙述。
3. 最后精简 `architecture.md`，保留当前 per-call bridge、数据边界和组件职责。
4. 每次修改后立即运行 `specrune specs --check --verbose`，修复引用或 index 问题。
5. 比较四个文件精简前后的字节数和契约锚点清单。
6. 运行相关实现测试，证明本任务没有代码行为变化。

## 验证命令

- `specrune specs --check --verbose`
- `cd core; go test ./internal/trellis ./internal/cli`
- `cd core; go vet ./internal/trellis/... ./internal/cli/...`
- 统计四个文件修改前后的字节数、非空行数和 `{#slug}` 集合。

## 风险与回滚点

- 风险：把仍在生效的边界条件误判为历史叙述。
- 风险：删除锚点或改写 `req:` 路径导致下游引用断裂。
- 风险：为了缩短文件而重复创建一份“摘要规格”，形成新的双真值。
- 回滚点：按文件独立提交；发现语义缺口时恢复该文件，再以短契约 + 指针重新收敛。
