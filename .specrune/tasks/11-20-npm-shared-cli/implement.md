# 实施顺序（父任务）

五个子任务按依赖串行推进。父任务本身不改代码，只做集成验证与规格收口。

## 子任务顺序

1. `11-20-npm-cli-bundled-core` — stage 复制共享核心 + 删 `dependencies.specrune`
2. `11-20-npm-cli-ensure` — `resolveGlobalCli()` + `ensureGlobalCli()`（依赖 1）
3. `11-20-npm-cli-host-placement` — 五个 adapter 落点改指向全局 CLI（依赖 2）
4. `11-20-npm-cli-host-runtime` — 四份运行时探测链对齐（依赖 3）
5. `11-20-npm-cli-docs` — 规格与文档同步（依赖 4）

## 父任务收口（子任务全部完成后）

- [x] 全仓验证（见下"验证命令"）全绿
- [x] 迁移演练：改成"本地 stage 产物 + 沙箱 HOME / npm 前缀"跑端到端（原因见下"迁移演练记录"）
- [x] 检查 `.specrune/spec/backend/npm-distribution.md` 无残留"自带二进制"描述
- [x] 记录会话（`specrune session record`），归档

## 迁移演练记录

**为什么没按原计划"卸掉本机 `specrune-opencode` / `specrune-pi` 重装"**：新版插件包还没发布，
真机重装只能装回旧版（自带 CLI），证明不了新行为；而且会在这个会话正在用的 pi 注入上动手，
失败就没有回退路径。改成"本地 stage 产物 + 沙箱前缀"，覆盖面等价、完全可回退。

**做法**（全部在 /tmp，不碰开发机配置）：

1. `GOOS=linux go build -o /tmp/fake-art/specrune_v1.2.3_linux_amd64 ./cmd/specrune`，其余五个平台产物用占位文件；
2. `node npm/stage.mjs --out /tmp/stage-smoke --tag v1.2.3 --artifacts /tmp/fake-art` → 12 个包；
3. `npm pack` 七个包 → `HOME=/tmp/rehearse/home npm i -g --prefix /tmp/rehearse/prefix /tmp/tgz/*.tgz`；
4. 依次跑 `specrune-opencode install -g`、`specrune-pi install -g`、`specrune-claude install -g --dir /tmp/rehearse/home/.claude`；
5. `specrune doctor --repo /tmp/rehearse/proj`。

**结果**：

- 五个插件包的 `package.json` 均为 `dependencies: null`、`files` 含 `"lib"`，`lib/` 下 `installer-core.mjs` 与 `platforms.cjs` 齐备；
- OpenCode / Pi 的 `specrune-install.json` 都是 `cli: "global"`、`cliPath: /tmp/rehearse/prefix/bin/specrune`（同一份）；
- Claude 的 `settings.json` 里 hook 是 `"/tmp/rehearse/prefix/bin/specrune" hook-claude`，`<claude-root>/specrune/` 未创建；
- 沙箱 HOME 下只存在 `commands/specrune`、`extensions/specrune` 这类插件载荷目录，没有任何 CLI 副本；
- `doctor` 输出「安装渠道: npm / 共享 CLI: …/specrune-linux-x64/bin/specrune（0.1.0-dev）/ 校验通过」。

**已知边界**：`doctor` 的一致性比对只读 `<repo>/.specrune/.state/plugins/*.json`，global 安装的记录在宿主目录里，
所以 global-only 的机器上看不到那一行（规格已写明是范围，不是故障）。

**坑**：`npm i -g <本地目录>` 装的是 symlink，启动器按 `__dirname` 向上找平台包会找不到（报"未找到当前平台的 npm 包"）；
演练必须 `npm pack` 成 tarball 再装，才是真实发布布局。另外 `npm i -g` 会按 `os`/`cpu` 字段拒绝跨平台包，只能装本机那一份。

## 验证命令

```bash
# 全仓测试（三处独立 test runner）
cd plugins/opencode && node --test
cd plugins/pi && node --test
cd plugins/claude && node --test
cd plugins/codex && node --test
cd plugins/dsh && node --test
cd npm && node --test

# Go 侧（不应有改动，回归确认）
cd core && go build ./... && go vet ./... && go test ./...

# 打包形状（12 个包不变，插件包内含 lib/installer-core.mjs）
cd npm && node stage.mjs --out /tmp/stage-smoke --tag v0.0.0 --artifact-dir <6 个产物占位>
```

## 风险文件与回滚点

| 文件 | 风险 |
|---|---|
| `npm/stage.mjs` | 复制逻辑写错会让五个插件包都缺核心，发布即坏 |
| `npm/cli/lib/installer-core.mjs` | 单文件 1870 行，五宿主共用；改坏影响全部 |
| `plugins/*/test/install.test.mjs` | 假 npm 布局要跟着改，否则测试红 |

回滚点：切片 1 与 2 必须同一 commit 回滚（复制与加载耦合）；切片 3、4 可各自独立回滚。

## 启动前检查

- [ ] 五个子任务的 `prd.md` 都已写具体（非 TBD）
- [ ] `implement.jsonl` / `check.jsonl` 各有真实条目
- [ ] `npm-distribution.md#package-model` 里"用户无需另装 CLI"一句已列入切片 5 的待改清单
