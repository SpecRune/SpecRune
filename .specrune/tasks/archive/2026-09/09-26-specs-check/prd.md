# PRD：specs --check——规格内引用存在性校验

## 背景

规格文件大量引用外部实体，引用腐化已实际发生：

- `.agents/notes/` 整个目录丢失，`backend/error-handling.md`、`backend/index.md` 等
  引用的决策笔记路径全部悬空；
- journal 记录过「规范中 2026-09-25 两条笔记引用悬空」的遗留；
- 规格正文引用源码路径（如 `ipc/frame.go`，相对 `core/`）与 `§N` 节号，均无机制校验。

## 需求

`specrune specs --check` 新增校验模式：

1. **三类引用检查**
   - index 引用：index.md 的 Guidelines Index 表链接（`SpecFile.IndexRefs` 现成）指向
     的文件必须存在；
   - 路径引用：正文反引号/括号内形如仓库路径的 token（`.md`/`.go`/`.ts`/`.yaml` 等后缀，
     或 `.agents/`、`.trellis/`、`docs/`、`core/` 前缀），按「仓库根 → `core/` →
     `.trellis/`」顺序解析，全部失败记悬空；
   - §N 引用：正文中 `§<数字>` 引用，`docs/需求规格.md` 必须存在对应 `## N.` 顶层节；
     规格文件本身缺失时降级为警告。
2. **输出**：按文件分组的问题清单 + 汇总计数；`--json` 输出结构化结果。
3. **退出码**：有悬空引用 = 1，干净 = 0，可作 CI 闸门。
4. **实现落点**：`core/internal/trellis` 新增纯函数（输入 repoRoot，输出问题列表），
   `cmdSpecs`（`core/internal/cli/context.go:291`）接线 `--check`；单测放 `cli` 包，
   用 `t.TempDir()` 造夹具（该包 `main_test.go` 已剥离 `SPECRUNE_REPO`）。
5. **规格先行**：`docs/需求规格.md` 追加对应行为小节，编号只追加不重排。

## 非目标

- 不修复发现的悬空引用本身（笔记内容已丢失，如何处置由人决策）；
- 不校验 frontmatter `globs` 的匹配语义；
- 不做网络引用（http）检查。

## 验收标准

1. `go test ./...`（core/ 下）全绿；新增用例覆盖三类检查与解析基准回退。
2. 对本仓库真实规格跑 `specrune specs --check`，能暴露 `.agents/notes` 悬空引用，
   退出码 1。
3. 干净夹具目录退出码 0。
