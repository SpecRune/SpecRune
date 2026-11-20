# 共享安装核心随插件包发布：移除 dependencies.specrune

## Goal

五个插件包不再声明 `dependencies.specrune`；`installer-core.mjs` 由 stage 复制进插件包，
安装器从包内副本加载，因此**没有全局 CLI 也能启动并给出可操作错误**。

## Confirmed Facts

- 五个 `plugins/*/src/install.mjs` 用两级 import 加载共享核心：先 `specrune/lib/installer-core.mjs`，
  失败回退仓库内 `../../../npm/cli/lib/installer-core.mjs`。砍掉依赖后第一级永不命中，
  只剩仓库相对路径（发布产物里不存在）。
- `npm/stage.mjs:174-178` 在 `stagePlugin()` 里改写 `dependencies.specrune` 为 `^${version}`。
- `npm/stage.test.mjs:234-260` 断言"已生成 12 个包"并逐个校验包名与版本注入。
- 五个 `plugins/*/test/install.test.mjs` 都有 `ensureSpecruneDependency()`（claude 在 :63，
  pi/opencode 在 :101 附近，dsh :51，codex :63），在临时布局里造 `../specrune/lib` 供安装器解析。

## Requirements

1. `stagePlugin()` 在写完 `files` 后，把 `npm/cli/lib/installer-core.mjs` 复制到
   `<插件包>/lib/installer-core.mjs`；五个插件包的 `files` 白名单加 `"lib"`。
2. 删除 `npm/stage.mjs:174-178` 的 `dependencies.specrune` 重写整段；五个
   `plugins/*/package.json` 删掉 `dependencies`（只此一项时整块删除）。
3. 五个 `loadInstallerCore()` 的加载顺序改为：包内 `./lib/installer-core.mjs` → 仓库内
   `../../../npm/cli/lib/installer-core.mjs`（开发期）。两档都失败时的错误文案改为
   "插件包缺少 lib/installer-core.mjs，请重新安装本插件"。
4. 五个 `plugins/*/test/install.test.mjs` 的 `ensureSpecruneDependency()` 改为
   "复制仓库 `npm/cli/lib/installer-core.mjs` 到插件包 `lib/`"，布局里不再需要 `../specrune`。

## Acceptance Criteria

- [ ] `npm/stage.mjs` 产出的五个插件包里都有 `lib/installer-core.mjs`，字节内容与
      `npm/cli/lib/installer-core.mjs` 完全一致；`npm/stage.test.mjs` 有断言守住。
- [ ] 五个插件包的 `package.json` 里没有 `dependencies.specrune`，发布产物里也没有。
- [ ] `npm/stage.mjs` 仍生成 12 个包，包名清单不变。
- [ ] 五个 `plugins/*/` 的 `node --test` 全绿，且测试布局里不再需要 `../specrune` 依赖目录。

## Out of Scope

- 不改全局 CLI 探测与补装逻辑（下一个切片）。
- 不改任何宿主的落点或 hook 命令。

## Open Questions

（无）
