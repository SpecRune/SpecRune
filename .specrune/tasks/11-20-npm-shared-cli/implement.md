# 实施顺序（父任务）

五个子任务按依赖串行推进。父任务本身不改代码，只做集成验证与规格收口。

## 子任务顺序

1. `11-20-npm-cli-bundled-core` — stage 复制共享核心 + 删 `dependencies.specrune`
2. `11-20-npm-cli-ensure` — `resolveGlobalCli()` + `ensureGlobalCli()`（依赖 1）
3. `11-20-npm-cli-host-placement` — 五个 adapter 落点改指向全局 CLI（依赖 2）
4. `11-20-npm-cli-host-runtime` — 四份运行时探测链对齐（依赖 3）
5. `11-20-npm-cli-docs` — 规格与文档同步（依赖 4）

## 父任务收口（子任务全部完成后）

- [ ] 全仓验证（见下"验证命令"）全绿
- [ ] 在本机做一次真实迁移演练：卸掉 `specrune-opencode` / `specrune-pi` 重装，确认全局只留一份 CLI
- [ ] 检查 `.specrune/spec/backend/npm-distribution.md` 无残留"自带二进制"描述
- [ ] 记录会话（`specrune session record`），归档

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
