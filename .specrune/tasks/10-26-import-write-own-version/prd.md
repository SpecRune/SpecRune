# import 把 .version 改写为 SpecRune 自身版本

## Goal

`specrune import` 收尾把 `.specrune/.version` 从上游 Trellis 的版本号改写成
SpecRune 自身的构建版本，让接管后的项目版本戳只表达「本工具写到了哪一代」。

用户裁决（2026-10-26）：写 `a.Version`（CLI 构建版本），**强制改写、不做降级闸门**
——import 之后上游版本已不具参考价值，上游与 SpecRune 的版本号不在同一坐标系，
按大小比较会拒绝接管更高版本号的上游项目。

## Confirmed Facts

- 现状：`import` 从不写 `.version`。`cli/import_flow.go:139`、`:347` 只读它来
  打印「上游版本 / 旧版本」，全程无 `WriteInstalledVersion` 调用。两条 import
  路径（`cmdImportCurrent`、`cmdImportLegacy`）都不写。
- 本仓现场：`.specrune/.version` = `v0.6.6-26-g98948c1`（上游版本残留），而本机
  最新 tag 是 `v0.7.1`。后果：下一次 `update` 把它判成落后好几代，把早已完成的
  迁移重新当作待执行项分析。
- 版本戳的写入口径现有两处：
  - `init` 写常量 `ScaffoldVersion`（`scaffold.go:16`，当前 `"0.1.0"`）；
  - `update` 写 `a.Version`，且**开发构建（占位符）不写**（`lifecycle.go:210`、
    `:359`、`:509`），依据 `IsPlaceholderVersion`（`manifestprune.go:415`）：
    版本号唯一来源是 git tag，占位符既证明不了新也证明不了旧。
- CLI 版本来源：`cmd/specrune/main.go:15` 的 `var version = "0.1.0-dev"`，由
  Taskfile 以 `-ldflags` 注入 `git describe`。
- `import --restore` 走文件级回拷：`.specrune/.version` 在导入前的备份里，
  restore 会把它回拷成上游版本。恢复的语义是「回到导入前」，这是对的，不需要
  特判（但要有测试固定住）。
- `--dry-run` 在备份前就返回（`import_flow.go:188` 新根、`:402` 旧根），预览里
  说「将写入 .version」不落盘即可。

## Requirements

- R1 两条 import 路径在收尾（备份与 journal 转换之后）把
  `.specrune/.version` 写成 `a.Version`，用 `trellis.WriteInstalledVersion`
  （不带结尾换行，与 init/update 同一写入口）。
- R2 **不做降级闸门**：CLI 版本低于 `.version` 里的上游版本时照样改写，不拒绝。
  日志里如实写一行 `版本 → <上游版本或未知> → <a.Version>（SpecRune）`。
- R3 开发构建（`trellis.IsPlaceholderVersion(a.Version)` 为真，如
  `0.1.0-dev` / `0.0.0-dev`）**不写** `.version`，日志写
  `跳过 → .version（工具版本是开发构建 <ver>，保留上游 <old>）`。理由：把
  `-dev` 写进版本戳会污染版本坐标，且 update 自己也拒绝在开发构建下推进版本戳。
- R4 `--dry-run` 打印将写入的版本（含开发构建跳过判定），不落盘。
- R5 日志与「导入完成 / 迁移完成」的输出保留上游版本 origination：上游版本在
  改写前读取并留在日志里，改写后不可再从磁盘读到。
- R6 `import --restore` 之后 `.version` 回到备份里的上游版本。

## Acceptance Criteria

- [ ] 新根夹具 `.version = v0.6.6-26-g98948c1` + `a.Version = v0.7.1` → import 后
      文件内容恰为 `v0.7.1`（无结尾换行），日志含上游 → SpecRune 的版本行。
- [ ] 旧根夹具 `.trellis/.version = v0.5.3` → import 后 `.specrune/.version`
      为 `a.Version`，日志保留 `旧版本：v0.5.3`。
- [ ] 强制改写：`.version = v9.9.9`、`a.Version = v0.7.1` → 照样改写为 `v0.7.1`，
      不报错、不要求任何旗标（这是与 update 的刻意差异）。
- [ ] 开发构建：`a.Version = 0.1.0-dev` → `.version` 保持 `v0.6.6-26-g98948c1`
      不变，日志含跳过原因；重复 import 仍不写。
- [ ] `--dry-run`：打印将写入的版本，磁盘上的 `.version` 保持不变。
- [ ] `import --restore` 后 `.version` 回到导入前内容。
- [ ] 重复 import 幂等：已是 `a.Version` 时不产生「已是最新」以外的噪声；
      日志不出现第二行版本改写。

## Deliverables

- `cli/import_flow.go`：改写 `.version` 的收尾函数 + 两条路径接线 +
  `--dry-run` 预览 + `importHelp` 文案。
- 测试：`core/internal/cli/` 内覆盖上面 7 条验收标准。

## Out of Scope

- `init` 写 `ScaffoldVersion` 与 `update` 写 `a.Version` 之间的口径分歧
  （本任务只让 import 与 update 一致，不动 init 的常量）。
- 把 `ScaffoldVersion` 改成由 `go:embed` 或构建期注入。
- `.template-hashes.json` 里是否登记 `.version` 的归属问题（现状已由
  `hashExcludePatterns` 排除，不改）。

## Open Questions

（无）
