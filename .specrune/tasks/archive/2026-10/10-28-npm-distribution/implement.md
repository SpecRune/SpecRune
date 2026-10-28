# 实施计划：npm 分发

## 顺序

1. `10-28-npm-packages`：打包骨架、启动器、stage 脚本与本地冒烟。
2. `10-28-npm-publish`：发布脚本、release 工作流、CI 安装冒烟。
3. `10-28-npm-install-awareness`：upgrade / init / doctor / Windows 插件定位。
4. `10-28-npm-docs-specs`：README、规范契约、许可证口径。

2 与 3 都只依赖 1，可并行；4 依赖 1–3。

## 验证命令

```bash
node --test npm/stage.test.mjs
node --test npm/publish.test.mjs
cd core && go test ./internal/cli/ ./internal/trellis/... ./internal/trellis/ocplatform/ ./internal/trellis/piplatform/
cd core && go test ./...
task lint
```

发布前额外跑一次本地打包与全局安装：

```bash
task release
node npm/stage.mjs --tag v0.0.0-test
npm i -g ./dist/npm/specrune-<os>-<arch> ./dist/npm/specrune
specrune version
```

## 风险文件

- `core/internal/cli/upgrade.go`：自更新主路径，改动必须保持失败安全。
- `core/internal/trellis/ocplatform/plugin.ts` 与 `piplatform/extension.ts`：宿主注入桥，改定位逻辑不能破坏 per-call 生命周期。
- `.github/workflows/release.yml`：发布门禁，npm 步骤放在 GitHub Release 之后，失败不阻塞已有 Release。
- `npm/cli/lib/launcher.js`：所有 npm 用户的入口，错误信息必须可操作。

## 不做

- 不在 `npm publish` 里跑 `npm install` 或任何生命周期脚本。
- 不在 CI 里重新编译 npm 专用二进制；只用 `task release` 的产物。
- 不把 `dist/` 提交进仓库。
