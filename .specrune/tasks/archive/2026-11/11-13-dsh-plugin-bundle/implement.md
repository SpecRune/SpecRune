# 实施：specrune-dsh-host 组合包化

## 前置检查

- 当前分支 `feat/dsh-plugin-bundle`，工作区干净。
- `node --test plugins/dsh/test/` 基线全绿（先跑一遍记下基线）。
- 本机 `~/.dsh/profiles/desktop` 已手工迁移过一次（bundle 已登记、块已摘），可作为对照，但**不要**把它当测试夹具；测试一律用临时目录。

## 实施清单

1. **包内 patch**：新建 `plugins/dsh/cordis.patch.yml`，内容 = 现受管块的 5 条 `insert`（`specrune`、`specrune-subagent-implement`、`specrune-subagent-check`、`specrune-subagent-research`、`specrune-panel`），config 逐字照搬。
2. **manifest**：`plugins/dsh/package.json` 加
   ```json
   "dsh": { "bundle": { "patch": "./cordis.patch.yml" } }
   ```
   并把 `cordis.patch.yml` 加进 `files`（发布 tarball 要带）。
3. **安装器：登记 bundle**：`plugins/dsh/src/install.mjs` 新增 `selectBundle(profileDir)` / `deselectBundle(profileDir)`：
   - 读 `<profile>/package.json`（不存在则按现有 profile 初始化逻辑创建）；
   - `dsh.profile.bundles` 数组追加/移除 `specrune-dsh-host`，幂等；
   - 写回沿用 2 空格 + 尾换行。
4. **安装器：迁移旧块**：安装时若 profile patch 存在受管块，先 `stripManagedBlock` 摘除并写回，再登记 bundle；顺序写进代码注释与测试。
5. **安装器：卸载**：`uninstall` 里先 `deselectBundle`、再摘块（若有）、再走现有链接/目录清理。
6. **status**：`--json` 输出补 `bundle: { selected, staleBlock }`；人类可读输出在“未登记为组合包”时给一行提示。
7. **测试**：`plugins/dsh/test/install.test.mjs`
   - 全新 profile：安装后 bundles 含包名、patch 不含块；连跑两次幂等；
   - 旧装配：预置块 → 安装后块消失、bundles 含包名、无重复 id；
   - 卸载：bundles 移除、块清空、node_modules 链接移除；
   - 半块仍拒绝；
   - 用户条目逐字保留。
8. **产物**：`npm pack`（在 `plugins/dsh`）出 tarball，`specrune-dsh install` 用该 tarball 的落地形态装进临时 profile 验证一次，再装进本机 `desktop` profile。

## 验证命令

```bash
node --test plugins/dsh/test/
node -e "const p=require('./plugins/dsh/package.json');if(!p.dsh?.bundle?.patch)process.exit(1)"
node -e "const y=require('fs').readFileSync('plugins/dsh/cordis.patch.yml','utf8');const ids=[...y.matchAll(/- id: (\S+)/g)].map(m=>m[1]);console.log(ids);if(ids.length!==5)process.exit(1)"
cd plugins/dsh && npm pack --dry-run
```

本地安装（装完人工确认面板）：

```bash
cd plugins/dsh && npm pack            # 产出 specrune-dsh-host-0.1.0.tgz
specrune-dsh install --profile desktop --force
```

## 风险文件 / 回滚点

- `plugins/dsh/src/install.mjs`：受管块逻辑与 profile 写入都在这里，改动最大；`BLOCK_START`/`BLOCK_END` 常量与 `stripManagedBlock` 的既有测试不能破。
- `plugins/dsh/package.json`：加 `dsh` 字段时不要动 `files`/`bin` 的既有条目。
- `<profile>/package.json`：数组写回会整文件重排，测试用整文件比对锁格式。
- 回滚：`git revert`；本机把 `dsh.profile.bundles` 去掉、写回受管块（备份 `*.bak-pre-bundle-*` 在 `~/.dsh/profiles/desktop` 与 `~/.dsh/specrune`）。

## 完成判据

`node --test plugins/dsh/test/` 全绿 + tarball 安装后 DSH 面板显示「包含的组件 共 5 个 · 5 运行中」。
