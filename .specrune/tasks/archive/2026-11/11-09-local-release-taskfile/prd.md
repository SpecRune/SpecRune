# Taskfile 本地发布任务

## Goal

在 Taskfile 固化本地发布链路：门禁、干净构建、GitHub Release、npm stage/publish，
使 GitHub Actions 额度耗尽或不可用时仍能按同一套步骤手动发版。

## Confirmed Facts

- `.github/workflows/release.yml` 是仓库唯一的 GitHub Actions 工作流，只在推 `v*` tag 时触发。
- 发布前置事实：HEAD 必须正好在 tag 上（`task release` 的 VERSION 取自 `git describe --tags`）；
  tag 必须先推到远端（`gh release create --verify-tag` 需要）。
- Taskfile 的 shell（gosh）自带 `rm` / `cp` / `test` / 命令替换，但没有 `sha256sum` / `grep`；
  `bin/*` 也不会被自动展开。跨平台逻辑不要依赖这些外部命令或 glob。
- 本机 npm 认证、gh 认证与 Actions 额度是环境状态，不是 Taskfile 能替代的。

## Requirements

- **R1 门禁**：`release:check` 按 release.yml 的顺序跑 `task test` → npm 单测 → DSH 测试 →
  `task plugins:test` → `task lint`，不产生发布动作。
- **R2 构建**：`release:build` 要求 HEAD 正好在 tag 上；先清空 `bin/`，再交叉编译 6 平台，
  复制 `LICENSE`，生成 `checksums.txt`。checksums 用 Node 生成，避免依赖 `sha256sum`。
- **R3 GitHub Release**：`release:github` 用 `gh release create` 上传 `bin/` 下的 6 个产物、
  `LICENSE` 与 `checksums.txt`；支持 `PRERELEASE=1` 与 `DRAFT=1`；要求 TAG 指向 HEAD
  且已在远端、gh 已登录。
- **R4 npm**：`release:npm:stage` 只生成 stage 产物并打印 dry-run 计划；
  `release:npm:publish` 才真正发布；要求 TAG 指向 HEAD、npm 已登录、stage 产物存在。
- **R5 编排**：`release:local` 按 R1 → R2 → R3 → R4 的顺序串联；不创建、不推送 tag。
  所有不可逆任务必须显式传 `CONFIRM=yes`，`release:local` 额外有交互确认。
- **R6 文档**：README 与相关 spec 同步记录本地发布入口和「tag 仍由人推」的边界。

## Acceptance Criteria

- [ ] `task --list` 能看到 `release:check` / `release:build` / `release:github` /
      `release:npm:stage` / `release:npm:publish` / `release:local`。
- [ ] `release:build` 在 HEAD 不在 tag 上时给出明确错误，且不开始构建。
- [ ] `release:github` 与 `release:npm:publish` 在缺少 `CONFIRM=yes` 时拒绝执行；
      前置条件覆盖 TAG、远端 tag、gh/npm 登录与产物存在。
- [ ] `release:local` 的 dry-run 顺序与 release.yml 一致，且不会执行 `git tag` / `git push`。
- [ ] 新增的 Node 辅助脚本在没有 6 个产物或 checksums 缺失时给出可操作错误。
- [ ] `specrune specs --check` 通过；README 与 spec 无过时描述。

## Out of Scope

- 不改 `release.yml` 的自动发布路径与触发条件。
- 不在 Taskfile 里创建或推送 git tag。
- 不替代 npm 登录、gh 登录、GitHub Actions 额度管理。
- 不恢复三平台 `npm-smoke` 安装冒烟。

## Open Questions

- 无。tag 创建/推送与 Actions workflow 的禁用/启用继续由人决定，避免在构建脚本里做远端状态变更。
