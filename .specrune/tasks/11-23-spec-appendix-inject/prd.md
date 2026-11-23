# 附录约定与编译期切分

## Goal

给 spec 定下「`## 附录` 是文件末节」的约定，并让 `context compile` 在该标题处切开：正文照常注入，
附录换成一行带行区间的指针；快照账本新增段级字段，把「附录未注入」与「读取失败」「预算裁剪」区分开；
补回归测试锁住 `specs --check` 仍然校验附录内部。不含本仓 spec 的实际搬运。

## Confirmed Facts

- spec 正文只有一条注入入口：子代理自跑 `specrune context compile`
  （`core/internal/specrune/context.go:251`）。主会话逐轮注入不含 spec 正文
  （`core/internal/specrune/sessionctx.go:264-320`），子会话被递归闸门跳过。
- 装配粒度是整文件：`materializeFile` 整读后按 `max_file_bytes` 截断并追加 `truncateNotice`
  （`core/internal/specrune/context.go:804-887`）；兜底接缝 `materializeCandidate`
  （`core/internal/specrune/context.go:793`）。
- 已有二级标题扫描 `scanMarkdownSections`（`core/internal/specrune/ops.go:303-326`），只认 `## ` 开头，
  当前只服务 design.md 备选章节闸门与任务拆分（`core/internal/specrune/ops.go:368`、
  `core/internal/specrune/decompose.go:61`），不在注入路径上。
- 账本已有但没有段落维度：`SnapshotEntry{Kind,File,Reason,Source,Bytes,Truncated}`
  （`core/internal/specrune/snapshot.go:54-66`）、`DroppedEntry`（`:68-77`）。
- `.specrune/spec/` 的 `--check` 读磁盘原文，只跳过围栏代码块（`core/internal/specrune/speccheck.go:286`）
  与 frontmatter（`core/internal/specrune/spec.go:99-115`），没有按标题跳过 ⇒ 附录天然在校验面内；
  但 `core/internal/specrune/speccheck_test.go` 里没有 `## 附录` 用例，锁不住。
- 预算默认 `max_file_bytes=24576` / `max_artifact_bytes=65536` / `max_total_bytes=131072`
  （`core/internal/specrune/config.go:18-20`）；现状 7 份 spec 卡在 24.2–24.6KB，无一使用 `## 附录`。
- 归档先例：旧 req 层构建把 `## 附录：已废弃的 §N` 判为「丢弃」
  （`.specrune/tasks/archive/2026-10/10-10-req-layer-build/design.md:17`）——「附录不注入」不是新
  口径，只是从未落到代码。

## Requirements

- **R1 约定**：`## 附录`（英文别名 `## Appendix`，大小写不敏感）是文件的最后一个二级段；纯说明、
  命令清单、字段表、示例住这里，契约块与验收判据留在正文。`update-spec` 技能与 init 骨架写明该约定。
- **R2 注入**：`materializeFile` 在附录标题处切开，正文走既有流程（含单文件截断）；附录替换成一行
  指针，给出 `path:start-end` 与字节数，受总预算约束；预算放不下时降级为一条 `Warnings`
  而不是静默丢失（沿用 `core/internal/specrune/context.go:850-884` 的 fail-visible 口径）。
  附录不在文件末尾时**不切分**，并发一条 `Warnings`（原因见 design）。
- **R3 账本**：`SnapshotEntry` 增段级字段，记附录行区间、字节数与原因 `appendix-deferred`；
  必须与「读取失败」（`Dropped`）和「预算裁剪」（`Truncated`）在输出上可区分。
- **R4 校验**：不为附录新增任何跳过逻辑；补测试证明附录里的坏 `req:` 锚点与坏路径仍是真错误。
- **R5 兼容**：不含附录的文件注入结果逐字节不变——既有 `compile_*_test.go` 断言零修改仍绿。

## Acceptance Criteria

- [ ] 含 `## 附录` 的 spec 编译后，注入块里没有附录正文，取而代之是一行含 `path:start-end` 的指针
- [ ] 不含附录的 spec 编译结果与改动前逐字节相同：既有 `compile_*_test.go` 断言零修改仍绿
- [ ] 快照条目能读出「附录 a-b 行 / N 字节未注入，原因 `appendix-deferred`」，与预算裁剪条目可区分
- [ ] `specs --check` 对 `## 附录` 内的坏 `req:` 锚点与坏路径报真错误（新测试锁定）
- [ ] `update-spec` 与 init 骨架写明附录约定；`go test ./...` 全绿

## Deliverables

1. `core/internal/specrune/context.go` 切分与指针 + `core/internal/specrune/snapshot.go` 段级字段
2. 约定文案：`core/internal/specrune/assets/skills/specrune-update-spec/`（含 `references/`）与 init 骨架模板
3. 回归测试：`core/internal/specrune/context*_test.go`、`core/internal/specrune/speccheck*_test.go`

## Out of Scope

- 本仓 spec 的实际搬运（`11-23-spec-appendix-migrate` 承接）
- 段落级预算：`max_file_bytes` 仍按注入后的正文计
- manifest 新增 selector 或「点名」字段；派发底单 `DispatchDrop` 的 schema 保持不变（附录不是丢弃）
- `.specrune/config.yaml:71` 注释里过期的 32768（非契约，留待顺手修）
