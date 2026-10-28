# npm 发布流水线

## Goal

把 `dist/npm/` 的七个包按固定顺序发布到 npm，并在 GitHub Actions 的 tag 发布流程里接上；重复执行不产生重复版本。

## Confirmed Facts

- 父包 `optionalDependencies` 精确锁 6 个平台包版本；父包必须先等平台包可解析。
- 仓库私有：不生成 npm provenance，认证用 `NPM_TOKEN`。
- 预发布 tag 含 `-`，应发到 `next`；稳定 tag 发 `latest`。
- 现有 `release.yml` 在 tag 上构建并创建 GitHub Release；npm 步骤应排在 Release 之后，失败不回收已有 Release。

## Requirements

- **R1** `npm/publish.mjs` 按「平台包（按包名排序）→ 父包」顺序发布，父包最后。
- **R2** 发布前查 `npm view <pkg>@<version>`；已存在就跳过，支持失败重跑。
- **R3** 支持 `--dry-run` 与 `--tag <dist-tag>`；tag 不是合法 semver 时拒绝。
- **R4** `release.yml` 在 GitHub Release 之后执行 stage + publish，缺失 `NPM_TOKEN` 时给明确报错。
- **R5** `ci.yml` 增加三平台安装冒烟：stage → pack → 隔离 prefix 全局安装 → `specrune version`。

## Acceptance Criteria

- [ ] `node npm/publish.mjs --dry-run` 输出 6 个平台包在前、父包在最后。
- [ ] 已发布的版本被跳过，未发布的版本才执行 `npm publish`。
- [ ] 预发布 tag 使用 `next`，稳定 tag 使用 `latest`。
- [ ] release 工作流有 `NPM_TOKEN` 检查，npm 步骤位于 GitHub Release 之后。
- [ ] CI 冒烟在 ubuntu / macos / windows 三个 runner 上装出可运行的 `specrune`。

## Out of Scope

- npm provenance（私有仓不支持）。
- 自动回滚 / unpublish；只在文档写手工回滚。
- 私有 registry / Verdaccio 端到端。

## Open Questions

- 无。
