# PRD：规格卫生——清理 frontend 死规格层与确立 §N 只追加约定

## 背景

- `.trellis/spec/frontend/` 下 9 个文件全部是未填模板（`component-guidelines.md` 开头即
  "Describe this project's component conventions." 占位注释）。本仓库没有前端代码，
  这一层是死规格：模型读 index 会把占位符当约定，check 可能按不存在的规范审查。
- 层声明由目录扫描推导（`core/internal/trellis/spec.go` 的 `LoadSpecFile` 路径推导），
  删除目录即删除层，无需改配置。
- 代码注释大量引用 `docs/需求规格.md` 的 §N。当前 11 个顶层节若中间插节，其后所有
  编号漂移、全部引用悬空。

## 需求

1. 删除 `.trellis/spec/frontend/` 全部 9 个文件。**在主检出直接执行**——`.trellis/`
   被 gitignore，属于本地运行时状态，不进 worktree 分支、不需要合并。
2. `docs/需求规格.md`（worktree 分支修改）：在文档头部增加「编制约定」，明确
   §N 编号**只追加、不重排**；废弃内容保留编号并标注「已废弃」。
3. 仓库 `AGENTS.md`（worktree 分支修改）：同步一行该约定。

## 验收标准

1. `specrune specs` 不再列出 frontend 层（主检出验证）。
2. `docs/需求规格.md` 与 `AGENTS.md` 含约定文字（worktree 分支验证）。
3. 无其它行为变化；不触碰 core/ 代码。
