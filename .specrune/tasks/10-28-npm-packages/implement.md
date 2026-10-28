# 实施计划：npm 打包骨架与启动器

## 步骤

1. 新建 `npm/cli/package.json`、`bin/specrune.js`、`lib/launcher.js`、`README.md`。
2. 新建 `npm/stage.mjs`：解析 tag，生成 6 个平台包与父包到 `dist/npm/`。
3. 新建 `npm/stage.test.mjs`：假产物、字段断言、启动器参数与退出码透传。
4. 在 `Taskfile.yml` 加 `npm:stage` / `npm:test`；`.gitignore` 加 `dist/`。
5. 跑测试；再用真实 `task release` 产物做一次 `npm i -g` 冒烟。

## 验证

```bash
node --test npm/stage.test.mjs
task release
node npm/stage.mjs --tag v0.0.0-test
npm i -g ./dist/npm/specrune-<os>-<arch> ./dist/npm/specrune
specrune version
```

## 风险

- Windows 上 `npm i -g` 会生成 `.cmd`；本节只验证 CLI 可用，插件定位留到安装形态子任务。
- `npm pack` 的文件模式：平台包必须声明 `bin`，否则 POSIX 可执行位丢失。
