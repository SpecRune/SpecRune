# release-ci

## Goal

新增 `.github/workflows/release.yml`：推 `v*` tag 后自动跑 test + lint 门禁、重建 web 前端、复用 Taskfile `release` 交叉编译 6 平台产物，并创建 GitHub Release 上传产物与 checksums。

## Requirements

- **R1 触发**：`push` 到 `v*` tag 触发；不改分支推送行为。
- **R2 构建路线**：复用现有 `Taskfile.yml` 的 `build:console` / `test` / `lint` / `release` task，不在 workflow 里重复 go build 逻辑（Go 代码只在 `core/`，go 命令在 `core/` 下执行，产物落仓库根 `bin/`）。
- **R3 门禁**：先 `task test`（`go test ./...`）与 `task lint`（golangci-lint），任一失败则不构建、不发版。
- **R4 前端**：`task build:console` 在 `web/` 下 `npm ci && npm run build`，保证二进制内嵌 webroot 与源码一致；用 `actions/setup-node` 启用 npm 缓存。
- **R5 版本注入**：`task release` 的 `VERSION` 来自 `git describe --tags`，workflow 必须 `fetch-depth: 0`（否则浅克隆拿不到 tag，版本退化为 `0.0.0-dev`）。产物命名 `specrune_<版本>_<os>_<arch>[.exe]` 与本机 `task release` 一致。
- **R6 产物**：三平台（windows/linux/darwin）× 两架构（amd64/arm64）共 6 个二进制 + 一份 `checksums.txt`（sha256）。
- **R7 Release**：用 `softprops/action-gh-release` 创建 Release，`generate_release_notes: true` 自动生成 notes，上传 `bin/*`；`permissions: contents: write`。
- **R8 一致性**：CI 中跑的每一步都必须等价于本机可跑的 task，避免"只有 CI 能过"的分叉。

## Acceptance Criteria

- [ ] `.github/workflows/release.yml` 存在且语法正确（actionlint 或等价校验通过）。
- [ ] 触发条件为 `push: tags: ['v*']`，`permissions` 只给 `contents: write`。
- [ ] workflow 依次执行：checkout(fetch-depth: 0) → setup-go(按 core/go.mod) → setup-node → 安装 task → `task build:console` → `task test` → `task lint` → `task release` → 生成 checksums → 创建 Release 上传 `bin/*`。
- [ ] 本地可完整演练等价步骤（`task build:console && task lint && task test && task release`）通过，`bin/` 产出 6 个二进制。
- [ ] 打一个测试 tag 推送后，GitHub Release 页面出现 6 个二进制 + `checksums.txt`，notes 自动生成（需真实验证或留给用户验证）。

## Notes

- 决策（2026-09-28，用户确认）：① 构建路线复用 Taskfile 而非 GoReleaser；② CI 重建前端而非用已提交 webroot；③ 发布前跑 test + lint。
- 未选择 GoReleaser：避免 `.goreleaser.yml` 与 Taskfile 两份构建配置漂移。
- 仓库 `jsfaint/SpecRune` 为 PRIVATE，默认分支 `master`。
