# 实施计划：npm 分发文档与规范

## 步骤

1. 改 `README.md` 安装段：npm 首选、Releases 兜底、Node/全局/升级说明。
2. 校对 `npm/cli/README.md`，补 npx 与升级限制。
3. 改 `cli-commands.md` 与 `backend/cli-command-surface.md` 的 upgrade 契约。
4. 改 `ci.yml` gate：setup-node + npm 单测。
5. 改 `quality-guidelines.md` 的 CI 步骤；改 `backend/npm-distribution.md` 补 CI 覆盖。
6. 跑 `specs --check`、`node --test`、`task lint`。

## 验证

```bash
node --test npm/stage.test.mjs npm/publish.test.mjs
cd core && go run ./cmd/specrune specs --check
cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/
```

## 风险

- README 与规范重复描述 npm 行为：README 只留用户操作，契约细节留在 spec。
- CI gate 增加 Node 步骤：ubuntu-latest 自带 Node，但仍显式 setup-node 固定大版本。
