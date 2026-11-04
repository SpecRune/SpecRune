# 插件包接入 npm 发布流水线

## Goal

把 `plugins/` 下五个安装器包接入现有 npm stage/publish，让 `npx specrune-<host> install` 在发布后可用。本轮只改流水线与测试，不实际发布。

## Confirmed Facts

- `npm/stage.mjs` 当前生成 7 个包：`specrune` + 6 个平台二进制包；版本唯一来源是 git tag。
- `npm/publish.mjs` 发布 `dist/npm` 下的包，按包名排序、父包 `specrune` 最后；幂等靠 registry 查询，`--dry-run` 不访问 registry。
- 插件包：`plugins/opencode`（`specrune-opencode`）、`plugins/pi`（`specrune-pi`）、`plugins/dsh`（`specrune-dsh-host`）、`plugins/claude`（`specrune-claude`）、`plugins/codex`（`specrune-codex`）；均无 `private`。
- DSH 面板在 `plugins/dsh/panel`，由 `specrune-dsh-host` 的 `files` 携带；安装器 link 嵌套目录，不需要单独发布 `specrune-panel`。
- `release.yml` 已调用 `node npm/stage.mjs --tag "$GITHUB_REF_NAME"` 与 `node npm/publish.mjs`；`task npm:test` 跑 `npm/stage.test.mjs` + `npm/publish.test.mjs`。

## Requirements

1. `npm/stage.mjs` 增加五个插件包：按各包 `package.json` 的 `name` 建目录，注入 tag 版本，复制 `files` 白名单内容，复制 LICENSE。
2. 保留现有 7 个包不变；stage 总计 12 个包；插件包的 `bin` 可执行位正确。
3. `npm/publish.mjs` 把 12 个包纳入发布计划：平台包与插件包按包名排序，`specrune` 父包最后；幂等与 `--dry-run` 不变。
4. `Taskfile.yml` 的 `npm:stage` 描述与 `.github/workflows/release.yml` 的 NPM_TOKEN 权限说明更新（加插件包写权限）。
5. 测试：stage 断言 12 个包、插件 manifest/version/files/LICENSE；publish 断言顺序、幂等、dry-run；测试不访问 registry。

## 验收标准

- [ ] `node npm/stage.mjs --tag v0.0.0-test` 生成 12 个包；五个插件包版本正确、包含各自 `files`、带 LICENSE。
- [ ] 现有 `specrune` + 6 平台包产物不变。
- [ ] `npm/publish.mjs --dry-run` 的计划包含五个插件包，`specrune` 仍最后。
- [ ] `npm/stage.test.mjs` 与 `npm/publish.test.mjs` 覆盖新包；`task npm:test` 全绿。
- [ ] Taskfile 描述与 release 权限说明同步；不实际发布。

## 交付物

- stage/publish 扩展
- npm 测试
- Taskfile/CI 说明

## Out of Scope

- 不实际 `npm publish`；不配置 token。
- 不单独发布 `specrune-panel`（随 `specrune-dsh-host` 携带）。
- 不改插件安装器行为。

## Open Questions

- 无。
