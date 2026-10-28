# npm 分发文档与规范

## Goal

把 npm 安装渠道写进用户文档与规范契约，并把 npm 打包/发布单测接进 PR 门禁，避免代码与文档各说各话。

## Confirmed Facts

- `README.md` 的安装段目前只讲 GitHub Releases 下载。
- `cli-commands.md` 的 upgrade 契约未提 npm 安装；`backend/cli-command-surface.md` 的 upgrade 行也没有。
- `quality-guidelines.md` 把 CI 写成三步：`task test` → lint → build。
- `npm/stage.test.mjs` 与 `npm/publish.test.mjs` 已有，但只在本地 `task npm:test` 跑，PR 不跑。
- 仓库无 LICENSE；npm 包元数据用 `UNLICENSED`。

## Requirements

- **R1** `README.md` 把 `npm i -g specrune` 写成首选安装方式，保留 Releases 作为独立二进制渠道；写明 Node >= 18、只支持全局安装、npm 下升级用 `npm i -g specrune@latest`。
- **R2** `cli-commands.md` 与 `backend/cli-command-surface.md` 的 upgrade 契约补 npm 安装拒绝与 `--check` 同样拒绝。
- **R3** `ci.yml` 的 gate 增加 npm 单测步骤；`quality-guidelines.md` 的 CI 步骤同步。
- **R4** `backend/npm-distribution.md` 补 CI 冒烟与 gate 覆盖。
- **R5** 许可证口径统一为「包元数据 `UNLICENSED`，不新增 LICENSE 文件」，README 不宣称开源许可。

## Acceptance Criteria

- [ ] README 含 `npm i -g specrune`、Node >= 18、全局安装限制、npm 升级命令。
- [ ] upgrade 规范明确 npm 安装拒绝，`--check` 同样拒绝。
- [ ] `ci.yml` gate 跑 `node --test npm/stage.test.mjs npm/publish.test.mjs`，quality-guidelines 的 CI 步骤同步。
- [ ] `specs --check` 真错误为 0。
- [ ] README 与 `npm/cli/README.md` 不承诺项目内安装或 npx init。

## Out of Scope

- 实际 npm 发布（需要 `NPM_TOKEN`）。
- 文档站、README 改版。
- 许可证文本选择。

## Open Questions

- 无。
