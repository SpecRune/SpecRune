# 设计：npm 发布流水线

## 发布脚本

`npm/publish.mjs`：

1. 读 `dist/npm/specrune/package.json`，取 `name` / `version` / `optionalDependencies`。
2. 生成计划：平台包按包名排序，父包最后。
3. 逐个查 `npm view <pkg>@<version> version --json`。命中同版本 → 跳过。
4. 未命中 → `npm publish <dir> --tag <dist-tag> --access public`。
5. 任一平台包失败 → 立即退出，不碰父包。

`--dry-run` 只打印计划，不查 registry、不发布。`--tag` 默认 `latest`，预发布由工作流传 `next`。

Parent 与平台包的 tarball 目录由 stage 生成；publish 不重新打包。

## 认证

- `setup-node` 写 `.npmrc`，`NODE_AUTH_TOKEN` 来自 `secrets.NPM_TOKEN`。
- 发布前显式检查 `NODE_AUTH_TOKEN` 非空，报 `::error::`，避免 npm 的 E401 埋在长日志里。
- 不在仓库里存 token，不把 token 回显。

## 工作流

`release.yml` 现有顺序：测试 → lint → `task release` → checksums → GitHub Release。
在其后追加：

1. `setup-node`（Node 24，`registry-url`，关闭 package-manager cache）。
2. 检查 `NPM_TOKEN`。
3. `node npm/stage.mjs --tag "$GITHUB_REF_NAME"`。
4. `node npm/publish.mjs --tag <next|latest>`，`NODE_AUTH_TOKEN` 注入。

npm 失败只让 job 红，不删除已创建的 GitHub Release；重跑时平台包幂等跳过。

`ci.yml` 增加独立 `npm-smoke` job：

- matrix：ubuntu / macos / windows。
- `task release VERSION=v0.0.0-test`（6 个当前版本产物）。
- stage → `npm pack` 父包与当前平台包 → `npm i -g --prefix` 到临时目录 → 运行 `specrune version`。
- 不访问 npm registry；只验证包结构与启动器。

## 风险与回滚

- **发布顺序**：父包先发会出现短暂 404；脚本固定平台包优先。
- **部分发布失败**：重跑即可；已发版本跳过。超过 72 小时只能发新补丁版。
- **token 权限**：`NPM_TOKEN` 需要 `specrune` 与 6 个平台包的写权限；建议用 granular token，限定这 7 个包。
- **预发布**：`next` 不覆盖 `latest`；稳定版发布后 `latest` 才移动。

## 备选方案

- **用 `npm publish --workspaces`**：需要把 7 个包做成 workspace，且发布顺序不受控；放弃。
- **用第三方发布工具（release-it / np）**：多一层依赖，且不解决 7 包顺序与幂等；放弃。
- **在 release 里用 `npm publish` 循环 shell**：错误处理与跳过逻辑散在 YAML 里；放弃。
- **provenance**：私有仓不支持；等仓库转公开再启用。
