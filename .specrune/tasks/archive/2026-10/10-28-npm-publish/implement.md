# 实施计划：npm 发布流水线

## 步骤

1. 新建 `npm/publish.mjs`：计划生成、`npm view` 幂等检查、`npm publish`、dry-run。
2. 新建 `npm/publish.test.mjs`：顺序、dist-tag 校验、dry-run 输出。
3. 改 `Taskfile.yml`：`npm:test` 同时跑 stage 与 publish 测试。
4. 改 `.github/workflows/release.yml`：setup-node、token 检查、stage、publish。
5. 改 `.github/workflows/ci.yml`：三平台 npm-smoke job。
6. 本地跑 dry-run 与两套 node 测试。

## 验证

```bash
node --test npm/stage.test.mjs npm/publish.test.mjs
node npm/publish.mjs --dir <staged-fixture> --dry-run
```

CI 冒烟需要推到 GitHub 才能真跑；本地至少验证 stage + pack + 隔离 prefix 安装。

## 风险文件

- `.github/workflows/release.yml`：发布顺序与 token 注入。
- `npm/publish.mjs`：幂等判断与失败中止。
