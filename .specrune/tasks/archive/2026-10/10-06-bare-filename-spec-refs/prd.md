# 裸文件名不再被跳过：纳入检查并修好被掩盖的任务工件解析

## Goal

让裸文件名 token（`prd.md`、`task.json`、`config.yaml`、`index.md`…）与其它引用
**走同一条检查管线**：能解析的解析、解析不出的按 §12.5 分类，**不再被静默跳过**。

## 已核实的事实（2026-10-06 实测，非推断）

### 盲点的确切位置与后果

`core/internal/trellis/speccheck.go:63` 的
`domainLeadRe = ^[a-z0-9-]+\.[a-z]{2,}(/|$)` 命中 `pathLikeToken:256` 就
`return false`。`index.md` / `prd.md` / `config.yaml` / `task.json` **全部匹配**
（`prd` + `.md` + 行尾），于是直接被跳过——`:262-263` 那道
`specBareExt` 门（注释写着「不带 / 的裸文件名只认文档与配置后缀」）对它们
**结构性不可达**。它不是「偶尔漏一个」，而是**任何正常裸文件名都到不了**。

### 放开后浮出什么（把正则收窄为要求后面有 `/` 实测）

真错误从 0 → **58**，示例 43 → 32。按 token 分组：

| 组 | 条数 | token | 性质 |
|---|---|---|---|
| **任务工件** | **32** | `design.md`13 / `task.json`10 / `implement.jsonl`4 / `check.jsonl`3 / `prd.md`1 / `implement.md`1 | **本该解析成功——被掩盖的 bug** |
| 决策记录文件名 | 7 | `decisions.md`4 / `record.md`3 | 命名模板 / 假设名（需求规格 §12.4 明写「文件名叫 `decisions.md`…**都不是**分区」） |
| 工作流文件 | 6 | `ci.yml`4 / `release.yml`2 | 真实存在于 `.github/workflows/`，但该目录**不在**解析基准里 |
| 上下文相关 | 8 | `index.json`4 / `repos.json`2 / `summary.json`1 / `settings.json`1 | 指别的仓 / 别的工具上下文 |
| 命令示例路径 | 3 | `finish-work.md` / `continue.md` / `start.md` | 真实存在于 `.opencode/commands/specrune/` |
| 已删包残留 | 1 | `console.md` | console 包已移出 |

### 被盲点掩盖的真 bug

`resolveSpecRef:330-333` 的任务工件解析：

```go
if taskArtifactNames[tok] {
    if hits, err := filepath.Glob(filepath.Join(repoRoot, DirWorkflow, "tasks", "*", tok)); err == nil && len(hits) > 0 {
```

该 glob 只覆盖 `.trellis/tasks/<任务>/`（深度 1，**仅活跃任务**）。而归档任务在
`.trellis/tasks/archive/<YYYY-MM>/<任务>/`（深度 3）。实测两者都匹配 0 个
`prd.md`——且**当前活跃任务为 0**，于是这个 glob **恒为空**，32 条任务工件
引用**一条都解析不了**。

此外 `taskArtifactNames`（`:339-342`）只列了 5 个名字，**`task.json` 不在其中**，
而它存在于每一个任务目录（实测 `archive/2026-10/10-06-ci-push-trigger/` 含
`task.json`/`prd.md`/`check.jsonl`/`implement.jsonl`）。

**所以盲点不是「少查了 58 条」，而是把一个 resolver bug 藏了两个任务周期。**

## Requirements

- **R1**：`domainLeadRe` 收窄为要求后面有 `/`（模块路径 `golang.org/x/sys` 必有
  斜杠）。裸域名即使不被它跳过后，也会被 `:262-263` 的 `specBareExt` 滤掉
  （`.org` 不在文档后缀表内）——实测确认不会因此误报。
- **R2**：`resolveSpecRef` 的任务工件解析覆盖**归档任务**
  （`.trellis/tasks/archive/*/*/<tok>`）与活跃任务，两处都要匹配。
  **这是 R1 的前置**：不修它，放开检查就得到 32 条假错误。
- **R3**：`task.json` 纳入 `taskArtifactNames`（实测存在于每个任务目录）。
- **R4**：32 条任务工件在 R1+R2+R3 之后必须**全部解析成功**，一条不剩。
- **R5**：其余 26 条逐条定性——能改成可解析的写法就改（`ci.yml` →
  `.github/workflows/ci.yml`，与 `quality-guidelines.md` 既有写法一致）；
  属命名模板/假设名的按 §12.5 分类；确属陈旧的改对或改写。
- **R6**：反向验证——注入一个不存在的裸文件名，必须报真错误（不得被跳过）。

## Acceptance Criteria

- [ ] `spec check` 中裸文件名 token 不再被静默跳过（实测：无 token 因
      裸文件名形态而消失）
- [ ] 32 条任务工件引用全部解析成功（`spec check` 里不再出现
      `design.md` / `task.json` / `implement.jsonl` / `check.jsonl` / `prd.md`）
- [ ] 反向验证：注入 `nosuchbare.md` 类 token 必须报 `path-ref` 真错误
- [ ] 其余 26 条逐条定性完成并说明处置理由（不静默保留）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净
- [ ] 需求规格 §12.3 的解析基准与任务工件规则同步改对（只追加、不重排）

## 明确不做

- 不给 `.github/workflows/` 或其它目录**新增**解析基准——§12.3 明写了基准是
  「规格目录 → 仓库根 → `core/` → `core/internal/` → `.trellis/`」，扩基准是
  改契约，那属另一次裁决。R5 的做法是把这类引用**写成可解析的全路径**。
- 不动 §12.5 已定的四条分类判据（新增判据已裁决为不加，见「已定的决策」）
- 不改已归档的 `10-06-spec-check-actionable-gate` 任务的两条裁决（分类不隐藏、
  判据要窄）
- 不动 task 目录结构与归档逻辑（只改 spec 检查器怎么解析它）

## 已定的决策：命名模板**改文档**，不加新判据

「命名模板 / 假设名」这一组（`decisions.md`4 / `record.md`3，合计 7 条）**改写成
带占位符的形态**，直接落入 §12.5 判据①（含 `<>` 即示例）。

**不加第 5 条分类判据**，三条理由：

1. 判据①已覆盖含 `<>` 的形态——新判据与它**重叠**，只是把「作者记得加占位符」
   换成「检查器猜作者意图」。
2. 「已知目录名」那张表本身是新的维护负担，而收益只是省掉 7 处一次性改写。
3. 判据一旦宽到「basename 是裸 `.md` 就放过」，真写错的裸文件名会一起被放过
   ——那正是 R6 要防的反向验证场景。

**这同时不需要删除线规则**：命名模板有比划掉更自然的表达（`<layer>/decisions/`、
`<name>.md`），划掉反而歧义（划的是路径还是整句？）。

> 注：本决策只覆盖**命名模板/假设名**这一组。上一轮遗留的「删除线 = 退役路径
> 墓碑」是**另一组**（已删除包的退役注，见 `10-06-spec-check-actionable-gate`
> 的 C 类），该问题用户提过但尚未裁决，仍悬置。

## Notes

- 前置任务：`10-06-spec-check-actionable-gate`（已归档）建立了 §12.5 分类机制，
  并记录了「`domainLeadRe` 会把裸文件名当域名跳过」这个既有盲点。
- 测这道门禁必须用 `go run ./cmd/specrune specs --check`；仓库里的
  `bin/specrune.exe` 是陈旧构建产物。
- 相关 spec：`disk-format.md`（§12.3 的解析基准与工件名来源是需求规格
  §12.3）、`quality-guidelines.md`（测试纪律）。
