# 设计：npm 分发文档与规范

## 文档分层

- `README.md`：用户入口。安装段按「npm 首选 → Releases 独立二进制 → 源码构建」排列；npm 段写清 Node 版本、全局安装、升级方式与 npx 限制。
- `npm/cli/README.md`：npm 包页面。只讲安装、平台、升级与排障，不复制整份项目 README。
- `cli-commands.md`：行为契约。upgrade 段补 npm 安装拒绝，引用 `req:backend/npm-distribution#install-awareness`。
- `backend/cli-command-surface.md`：命令面表格。upgrade 行补 npm 拒绝备注。
- `quality-guidelines.md`：CI 步骤从三步改为四步，加入 npm 单测。
- `backend/npm-distribution.md`：补 CI 冒烟与 gate 覆盖。

## CI 门禁

在 `ci.yml` 的 `gate` job 中，`task test` 之后、lint 之前加：

```yaml
- uses: actions/setup-node@v7
  with:
    node-version: 24
    package-manager-cache: false
- name: npm 打包与发布脚本测试
  run: node --test npm/stage.test.mjs npm/publish.test.mjs
```

理由：npm smoke 只验证安装，不验证发布顺序、幂等与 dist-tag；publish 脚本的错误只有单测能拦。Node 版本与 release 工作流一致。

## 许可证

仓库没有 LICENSE，npm 包标 `UNLICENSED`。README 不写「开源」「MIT」等字样；是否转许可证是单独的产品/法律决策。

## 备选方案

- **只在 README 写 npm，不改规范**：规范与代码漂移，下一轮又要把 npm 特判重新发现；放弃。
- **npm 单测只放 smoke job**：smoke 跑的是安装，不跑 publish 计划与幂等；放弃。
- **把 npm 单测塞进 `task test`**：`task test` 是 Go 门禁，依赖 Node 会扩大 Go 测试的前置；单独 step 更清楚。
- **新增 LICENSE 文件**：需要用户选择许可证文本；本期只统一口径。
