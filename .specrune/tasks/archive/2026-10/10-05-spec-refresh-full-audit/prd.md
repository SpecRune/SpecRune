# 扫描全仓代码刷新 spec

## Goal

`.trellis/spec/backend/` 现有 8 个文件，其中 `disk-format.md`、`ui-guidelines.md` 已是
合格的 code-spec（带签名 / 契约 / 错误矩阵 / 测试断言点），但其余多数是**原则散文 +
历史事故记述**，缺签名与断言点。逐包审计 `core/`（95 个非测试文件、约 31k 行）与
构建/CI/平台资产，比对现状，补齐缺失的 code-spec，修正过时描述，更新 index。

## Requirements

- 覆盖 `core/internal/{cli,ipc,jscompat,mem,trellis,ui}` 与 `core/cmd/specrune`、
  `Taskfile.yml`、`.github/`、`core/internal/trellis/{assets,ocplatform,piplatform}`。
- 新增/扩写的 section 满足 `specrune-update-spec` 的强制形态：范围与触发、
  签名、契约、校验与错误矩阵、正例/基例/反例、必测项与断言点、wrong-vs-correct。
- **优先补「磁盘格式 / 跨层契约 / 命令签名」三类**——它们满足 code-spec 深度触发条件，
  且漂移只在 fork（Rust 直读）或运行时才暴露。
- 保留全部「已删除 / 已退役」的留档段，但**区分「文件已删（示范写法）」与
  「从未复核、写错」**（error-handling.md 已立此纪律），新增引用必须实测存在。
- 每条写进 spec 的引用（`file:line`、符号名）都要能在 `core/` 下 grep 到。
- 规范文档只描述现状，不写愿望清单；不重排 `docs/需求规格.md` 的 §N。

## Acceptance Criteria

- [ ] 现有 8 个 spec 文件逐个复核：过时引用修正、缺失 section 补齐
- [ ] 新增覆盖：`internal/ipc`（帧协议 + DTO 表）、`internal/mem`（平台适配器 +
      SQLite/JSONL 解析契约）、`internal/trellis`（hooks 注入链 + sessionctx 编译 +
      workflow 模板）、`internal/cli`（命令表 + 分发契约）、`internal/jscompat`
- [ ] `index.md` 的文件清单与「硬约束速览」同步更新
- [ ] 所有引用的符号与行号经 grep 验证存在（记录验证命令）
- [ ] `specrune spec check` 通过（无悬空引用）

## Notes

- 本任务只改 `.trellis/spec/`，不改 Go 代码；发现代码缺陷另开任务。
- 规范更新跟随所在分支，不另开分支（quality-guidelines.md「分支纪律」）。