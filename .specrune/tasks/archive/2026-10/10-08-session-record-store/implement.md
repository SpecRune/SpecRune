# 实施清单：逐会话权威记录与读取投影

对应 `prd.md`（验收标准）与 `design.md`（数据契约）。每步一 commit，顺序执行。

## 前置检查（pre-start）

- [ ] `cd core; go test ./...` 基线绿
- [ ] 记录改造前基线：`specrune session log` 输出样例、journal-1.md 行数（1792）
- [ ] 记录当前被跟踪的索引文件：`git ls-files .trellis/workspace`（含 `<dev>/index.md`，迁移后应消失）
- [ ] 确认 `.gitignore` 现状与 `.gitattributes` journal 规则位置（`scaffold.go:771-774`）

## 步骤

1. **规格先行**：`docs/需求规格.md` 追加新节号「逐会话会话记录」（记录契约 / 路径 / 投影序语义 / 无索引 / 身份元数据化）；§33 中写侧表述标「已废弃」（只追加节号，不重排）。
2. **记录类型与解析**：新建 `core/internal/trellis/sessionrecord.go`——frontmatter 解析/序列化、目录列举（文件名升序=时间序）、id 生成（UTC+4hex，查重重生成）、同 `session` 标识重试覆盖查找。单测：CRLF、developer 为空、畸形记录跳过不整体失败。
3. **写侧切换**（最重）：`session.go` AddSession（:1490）改写记录文件；`SafeTrellisPathsToAdd`（:1286-1297）扩 sessions / 去 workspace；删 `resolveNextSession`（:586-600）、`maxSessionInJournal`（:502）、`warnIfParallelWorktree`（:1353-1364）调用链；待完成记录标记（:817/:991）映射为 `status: pending`；更新 session_test.go 既有锁定。
4. **读侧聚合**：`timeline.go` 双代合并（记录 `created` + legacy `**Date**:` 解析，失败回退文件号+条目序）→ 稳定排序 → 投影 `#N`；`TimelineEntryBody` 改为按投影位置定位返回原文；`RecentTimeline`/`AllTimelineEntries` 签名不变；timeline_test.go 更新。
5. **init scaffold 与索引迁移**：fresh 安装不再建 journal/index 模板与 `.gitattributes` journal merge 规则（`scaffold.go:560-612`、`:771-774` 裁剪）；既有仓库解除旧 index 跟踪（gitignore `workspace/*/index.md` + `git rm --cached`，先 `git ls-files` 判在跟踪中）；init_reinit_test.go 等既有断言更新；不预建 sessions 目录（首次写入 MkdirAll）。
6. **注入段验证**：sessionctx 的 RECENT SESSIONS / JOURNAL 段走新聚合，输出形状不变（预期零改动，验证即可）。
7. **回归验收**：PRD 验收标准逐条执行——双 worktree A/B 合并、同 worktree 交错写、无身份写、旧文件冻结断言、双代混排、全量测试。

## 验证命令

```powershell
cd core; go build ./...; go vet ./...; go test ./...
specrune session log                          # 与基线输出对比（人读形状不变）
specrune session log --grep <关键词>           # 双代混排检索
git ls-files .trellis/workspace | Select-String index   # 应为空：旧 index 已解除跟踪
git status --porcelain                        # 收尾后无 index.md churn；工作区只剩预期修改
```

双 worktree 验收（PRD 第 1 条）用临时目录脚本跑：同基线 → 两 worktree 各记一条 → 双向 merge → 断言无冲突、两记录均存活、投影同时可见。

## 风险文件 / 回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `session.go` | 最多测试锁定；AddSession/取号/待完成标记/stage 四处联动 | 步骤 3 单独 commit，可独立 revert |
| `timeline.go` | Num 语义变更波及渲染行与 `--grep` | 步骤 4 独立 commit |
| `scaffold.go` | fresh 安装形状变更 + 旧 index 解除跟踪，init 测试多处断言 workspace 目录存在 | 步骤 5 独立 commit |

- 总回滚：revert 后已写的 `sessions/*.md` 成孤立文件（无害，可留可删）；旧 journal 全程未动；旧 index 解除跟踪可从 git 历史恢复（内容未删），无数据丢失面。
