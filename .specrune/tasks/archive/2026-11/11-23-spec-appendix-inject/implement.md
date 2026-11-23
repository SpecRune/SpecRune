# 实施：附录约定与编译期切分

## 顺序（每步以可验证结果收尾）

1. **核验设计假设**（先做，改动量取决于结论）
   - `rg -n "SnapshotEntry\{" core/` 确认快照条目只有一处构造；
   - 读 `materializeDirectory`，确认它复用 `materializeFile` 并透传新字段；
   - 找 stderr 汇总的拼装处，确认新增一行计数不会把既有行挤出 4KB 预算。

2. **切分纯函数**（新文件 `core/internal/specrune/appendix.go`）
   ```go
   func splitAppendix(data []byte) (body []byte, ref *SnapshotAppendix, warning string)
   ```
   - 末段 `## 附录` / `## Appendix`（剥 `{#anchor}`、英文大小写不敏感）到 EOF；
   - 后备标题或更多 `## `/`# ` ⇒ 不切分 + `appendix-not-trailing`；
   - 1-based 全文行号、字节数；正文按行拼接后与原文前缀逐字节相等（不重排换行）。
   - 单测 `appendix_test.go`：中文标题 / 英文别名 / 带 anchor / `###` 子标题 / 中段不合法 / 无附录 /
     附录即全文 / CRLF 文件。

3. **接入 `materializeFile`**（`core/internal/specrune/context.go:804-887`）
   - `if !c.IsArtifact` 时先切分，再取 `cap`：`cap` 只作用于正文；
   - 正文尾部按需追加既有 `truncateNotice`，其后追加
     `[SpecRune: appendix omitted (lines a-b, N bytes) — read <rel>:a-b when needed]`；
   - 总预算放不下：降级 `Warnings`（`appendix pointer dropped: budget exhausted: <rel>`），文件仍按正文注入；
   - `materialized` 增 `Appendix *SnapshotAppendix` 字段。

4. **账本透传**（`core/internal/specrune/snapshot.go:54-66`）
   - `SnapshotEntry.Appendix *SnapshotAppendix`（`json:"appendix,omitempty"`），
     `Reason` 只有 `appendix-deferred` 一个值（未切分的 `appendix-not-trailing` 只发 warning，不挂事实）；
   - 快照落盘后 `jq '.entries[] | select(.appendix)' ` 能看到 startLine/endLine/bytes/reason；
   - 与 `dropped[]`、`truncated` 各自独立、可同时出现：附录切出不等于截断，也不等于被裁。

5. **stderr 汇总**：附录计数并入既有裁剪行或新开一行（按第 1 步结论），不新增键。

6. **`--check` 回归**（`core/internal/specrune/speccheck*_test.go`）
   - 造一份含 `## 附录` 的临时 spec：附录里放坏 `req:` 锚点 ⇒ 期望真错误；
   - 同一份里放坏路径 ⇒ 期望真错误；确认没人为附录加跳过逻辑（不改 `speccheck.go`）。

7. **约定文案**
   - `core/internal/specrune/assets/skills/specrune-update-spec/SKILL.md`：新增「附录边界」小节——
     什么进附录（背景/命令清单/字段表/示例）、什么必须留正文（契约、判据、跨文件坐标）；
   - `references/` 下的写法示例同步；
   - init 骨架模板补一行说明，让新仓第一次写 spec 就知道边界。

8. **全量验证**
   - `gofmt -l .`、`go vet ./...`、`go test ./...`；
   - 既有 `compile_*_test.go` 断言零修改仍绿（R5 的硬证据）；
   - 本仓实跑：`specs --check` 仍零错误；构造一份临时 spec 走 `context compile`，肉眼确认指针行与快照字段。

## 验收对齐

| 验收标准 | 证据 |
| --- | --- |
| 附录不注入、出指针 | 第 3 步新测试的块内断言 |
| 无附录逐字节不变 | 第 8 步既有测试零修改 |
| 快照可读段级事实 | 第 4 步 `jq` 输出 + 测试 |
| 附录内错误仍报 | 第 6 步新测试 |
| 文案 + 全绿 | 第 7 步文件 + `go test ./...` |

## 风险与回退

- 切分算法误判（把正文当附录）：只影响注入，不写盘；回退 = 不切分（发 warning），随时可关。
- 快照 schema 扩字段：老快照文件缺 `appendix` 键，读取侧按 `omitempty` 容忍，不需迁移。
