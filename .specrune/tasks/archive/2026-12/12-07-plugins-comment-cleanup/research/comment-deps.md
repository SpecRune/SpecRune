# comment-deps — 注释清理的依赖面：谁在读 `plugins/` 里的注释

| 项 | 内容 |
|---|---|
| 状态 | VERIFIED（全量剥注释实验 + 逐条读测试与规范） |
| 依据 | `plugins/*/test/**`、`npm/cli/test/**`、`core/internal/specrune/*_test.go`、`.specrune/spec/**`；实验脚本 `strip-raw.mjs`、`needle-audit.mjs`、`quoted.mjs` 与日志 `exp*.log`（在 `.specrune/.runtime/comment-cleanup/`，不入库） |
| 写 against | master `b9c685e4` |

问题：把 `plugins/` 下 17 个非测试源文件的注释删到只剩「为什么」，会打断什么？

结论：构建、安装器、Go 侧都不消费这些注释。依赖面只有四类——测试按字面量取源码的 7 处锚点、规范里对注释句的引用、仓库文档里的行号引用、两份必须逐字节同步的镜像副本。

## 范围与体量

| 单元 | 文件 | 行数 | 注释行 | 文件头句数 |
|---|---|---|---|---|
| U1 | `plugins/dsh/panel/lib/client.js` | 3664 | 739 | 3 |
| U2 | `plugins/dsh/panel/lib/index.js` | 1805 | 447 | 5 |
| U2 | `plugins/dsh/panel_follow.js` | 25 | 7 | 5 |
| U2 | `plugins/dsh/locate.js` | 163 | 40 | 2 |
| U3 | `plugins/dsh/plugin.js` | 1008 | 319 | 11 |
| U3 | `plugins/dsh/bin/specrune-dsh.mjs` | 11 | 3 | 2 |
| U4 | `plugins/dsh/src/install.mjs` | 1269 | 199 | 6 |
| U5 | `plugins/opencode/src/plugin.ts` | 1096 | 362 | 13 |
| U5 | `plugins/opencode/src/install.mjs` | 268 | 40 | 3 |
| U5 | `plugins/opencode/bin/specrune-opencode.mjs` | 11 | 3 | 2 |
| U6 | `plugins/pi/src/extension.ts` | 1178 | 375 | 18 |
| U6 | `plugins/pi/src/install.mjs` | 501 | 66 | 4 |
| U6 | `plugins/pi/bin/specrune-pi.mjs` | 13 | 5 | 3 |
| U7 | `plugins/claude/src/install.mjs` | 912 | 103 | 4 |
| U7 | `plugins/claude/bin/specrune-claude.mjs` | 12 | 4 | 2 |
| U7 | `plugins/codex/src/install.mjs` | 917 | 109 | 4 |
| U7 | `plugins/codex/bin/specrune-codex.mjs` | 12 | 4 | 3 |

合计 17 个文件、12,865 行、约 2,800 行带注释。注释里 `req:` 标记 89 处：`plugin.ts` 43、`extension.ts` 39、`plugin.js` 4、`index.js` 2、`locate.js` 1。

## A. 测试按字面量取源码（必须逐字保留）

| 锚点字面量 | 源位置 | 读它的测试 |
|---|---|---|
| `SpecRune — Pi Agent 扩展` | `plugins/pi/src/extension.ts:2` | `plugins/pi/test/package.test.mjs:28` |
| `// #region task-time-pure` | `plugins/dsh/panel/lib/client.js:1415` | `plugins/dsh/panel/test/source.test.mjs:889`、`:980` |
| `// #endregion task-time-pure` | `plugins/dsh/panel/lib/client.js:1464` | `plugins/dsh/panel/test/source.test.mjs:890` |
| `// 只预热数据，不 expand` | `plugins/dsh/panel/lib/client.js:3073` | `plugins/dsh/panel/test/source.test.mjs:795`（取其后 300 字符找 `ensureWtLoaded(p.dir)`） |
| `clearInterval(secTimer); // 旧秒表让位给新一轮的` | `plugins/dsh/panel/lib/client.js:3167` | `plugins/dsh/panel/test/source.test.mjs:785` |
| `// #region wizard-chain-pure` | `plugins/dsh/panel/lib/client.js:2043` | `plugins/dsh/test/wizard-chain.test.mjs:18` |
| `// #endregion wizard-chain-pure` | `plugins/dsh/panel/lib/client.js:2063` | `plugins/dsh/test/wizard-chain.test.mjs:19` |

`client.js:3073` 那一行实际是 `// 只预热数据，不 expand：收起状态由持久化水合决定。`，测试只认前缀，冒号后的从句可删可留。A、B 两节与 C 节第 2 条的行号已按清理后的工作区重锚，只改数字；E 节保留 master 行号。

## B. 安装器、构建、Go 侧：不消费注释

- 安装器对插件源文做的唯一文本手术是占位符替换：`plugins/pi/src/install.mjs:54`、`plugins/opencode/src/install.mjs:55` 的 `const BUNDLED_PLACEHOLDER = '"__SPECRUNE_BUNDLED_BIN__"'` 及其使用处。占位符是代码里的字符串字面量，不在注释里。
- Go 侧没有这些文件的内嵌副本：`core/internal/specrune/assets/embed.go:17` 只 `//go:embed skills/**`。
- 镜像一致性有测试守着：`core/internal/specrune/agents_consistency_test.go:451`、`:454` 列出 `.pi/extensions/specrune/index.ts` ⇔ `pi/src/extension.ts`、`.opencode/plugins/specrune.ts` ⇔ `opencode/src/plugin.ts`，不同步即红。

## C. 规范与文档对注释的引用

- `.specrune/spec/injection-runtime.md:214`、`:334-335` 把 OpenCode 插件文件头里「易变段走 messages，改动只影响当次模型调用、不进持久历史」的声明句（清理前在 `plugins/opencode/src/plugin.ts` 第 15-16 行）列为三处独立证据之一，写作「插件 `:20`」。处置：该句因规范已写而删（同文件 `injectContext` 内仍留同样的声明），两处证据表述已在同批改成只指向 `injectContext` 内注释。
- 规范逐字整行引用只有 1 处：`client.js:2043` 的 `#region wizard-chain-pure` ⇒ `.specrune/spec/plugins/dsh-panel-state.md:128`。标记本身保留，不受影响。
- 在线文档站点逐字引用这些文件注释整行的 = 0。
- 仓库内 `plugins/...:行号` 形式的引用由证明脚本 P6 扫描（778 个文件），行号漂移时逐条重锚，只改数字。

## D. 验证陷阱

- `go test` 的结果缓存只复核 `core/` 内文件：只改 `plugins/` 后跑 `go test ./...` 会回放陈旧绿。本任务的 Go 验证一律 `cd core && go test -count=1 ./...`（`Taskfile.yml:93-99` 只对规格闸门这么写）。Windows 上偶发 `Access is denied`，单独重跑即过。
- `plugins/dsh/test/wizard-chain.test.mjs` 不在 `Taskfile.yml:63-77` 的 `plugins:test` 清单里，CI 不跑；本任务在 WSL 干净 PATH 下单独跑它。
- DSH 面板测试要用 `#!/bin/sh` 假命令，Windows 原生必败，须在 WSL 里用干净 PATH 跑。

## E. 实验：全量剥掉注释会红什么

在 master 上把 17 个文件的注释全部剥掉（保留 `#region` 标记与行尾结构）后跑全部测试，失败的只有：

| 失败断言 | 对应锚点 |
|---|---|
| `plugins/pi/test/package.test.mjs:28` | 身份句 |
| `plugins/dsh/panel/test/source.test.mjs:785` | `client.js:3212`（master 行号）行尾注释 |
| `plugins/dsh/panel/test/source.test.mjs:795-796` | `client.js:3117`（master 行号）前缀 |
| `core/internal/specrune/agents_consistency_test.go:451-454` | 镜像未同步 |

Go 其余测试、`npm/cli/test/**`、各插件 `package` / `install` 测试、`wizard-chain.test.mjs` 全绿。除 A 表 7 处字面量外，没有任何测试读注释内容。
