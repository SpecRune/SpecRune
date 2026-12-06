# W7 报告 · 与代码对不上的注释（pi / opencode 插件与 npm）

范围：`proof/fix/W7.txt` 的 12 个文件。实际改动 9 个文件（`npm/cli/test/npx-bootstrap.test.mjs` 条目 10 核实为真、`npm/stage.test.mjs` 无需动作）。全部是纯删除，没有改写、新增或挪动；代码、测试名、`req:` 行、带 @ 的 JSDoc 行、规范与 Markdown 文档一律未碰。行号为当前工作区行号。

## 逐条处置

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|---|---|---|---|
| 1 | `plugins/pi/src/install.mjs:174`、`:231`、`:234` | 「与 Go 的 sameExtensionMount 同义」「与 Go 的 ScrubPiSettings 同语义」「与 Go 的 ScrubPiSettings 一致」 | `core/` 的 Go 代码里两个符号零命中（提交 `c4913471` 移除平台安装层；`.specrune/spec/guides/platform-registry.md:76-85` 的「已删除的安装面」列有 `ScrubPiSettings`） | a 类：删这三个从句，其余保留 |
| 2 | `plugins/pi/src/extension.ts`（原 846-851，`autoUpdatePluginProgress` 上方） | JSDoc「从状态对象构造提示；不读环境、不写 seen…`skipped` 覆盖安装器缺失…手工命令只渲染白名单形状」 | 内容对 `buildAutoUpdateNotice`（现 `:857`）成立，但它挂在 `autoUpdatePluginProgress`（现 `:848`）头上，后者另有自己的 doc | b 类：整块删（无 @ 标签） |
| 3 | `plugins/opencode/src/plugin.ts:151-152` | 「viaCmd 只由扩展名决定：注入档与 npm 档…SPECRUNE_BIN…可能指向 .cmd shim…spawn 直接 EINVAL」 | 这是 `locateSpecruneBinary`（现 `:183`）的事，它的 doc（现 `:172-181`）逐字重复这两句；`findOnPathBinary` 只是在 win32 上按 `specrune.exe → .cmd → .bat` 找 | a/d 类：删这两行。同块开头三行（现 `:147-149`）也是错位的整条定位顺序，但含全文件唯一的 `req:cli-contract#env-contract-table`，删则 prove P5 红，见「拿不准」 |
| 4 | `plugin.ts:573`（master） | 「插件状态（每个 setup 调用一份…）」 | 状态是模块级（`const client = new HookBridge()` 等） | 分支提交 `aa3b92b5` 已删，本轮无需动作 |
| 5 | `plugin.ts:749` 上方（原 756-763，`interface AutoUpdateFile` 头上） | 「autoUpdateNotice 读 `.specrune/.state/auto-update.json`…同一 root + 同一状态只提示一次…`SPECRUNE_AUTO_UPDATE=0`…计算阶段不写 seen…」 | 内容对 `autoUpdateNotice(root)`（现 `:828`）成立，但挂在接口声明上；真正的 `autoUpdateNotice` / `buildAutoUpdateNotice`（现 `:792`）没有 doc | b 类：从错位置删 7 行。pi 侧 `plugins/pi/src/extension.ts:905-914` 同内容挂在正确位置，不是问题 |
| 6 | `plugin.ts:940` | 「判据见 INJECTION_SENTINEL 上方的注释」 | 哨兵常量（现 `:608`）上方讲的是「值须与 context.go 逐字一致」；去重判据块「判据（改动这段之前先答）…」（现 `:628`）在它**下方** | 方位词指反，e 类只许改数字，按 a 类删该句 |
| 7 | `npm/cli/lib/installer-core.mjs:422` | `resolveGlobalCli`「只在安装期调用」 | `ctx.locateBinary()` 在 `:1418`（install）、`:2435`（uninstall）、`:2589`（status）都调；默认实现（`:1915-1919`）就走 `resolveGlobalCli`，其 doc `:1911-1914` 也明写 uninstall / status 走这里 | a 类：删「，所以只在安装期调用」 |
| 8 | `npm/stage.mjs:158-160`；`npm/cli/lib/platforms.cjs:12` | 「安装器与四份宿主运行时都从自身包里 import 这两份副本」「安装器与四份运行时都从 `lib/platforms.cjs` 取」 | 加载副本的是五个插件安装器（各 `src/install.mjs` 经 `../lib/installer-core.mjs`）；四份运行时留镜像不 import（`npm/stage.test.mjs:156`、`plugins/dsh/locate.js:28`、`installer-core.mjs:75-78`） | a 类：`stage.mjs` 删「与四份宿主运行时」「都」；`platforms.cjs:12` 删「与四份运行时」「都」。清单点名的另两处 `installer-core.mjs:75`、`stage.test.mjs:157` 说的是「运行时各自留极小镜像而不 import」，为真，保留；`launcher.js:198` 写「五个宿主安装器」也为真 |
| 9 | `npm/cli/lib/platforms.cjs:3` | 「平台包名与 CLI 文件名的唯一出处」 | 同文件 `:12-13` 自认 `npm/cli/lib/launcher.js` 的 `TARGETS` 是「另一处声明」，`npm/stage.test.mjs` 逐项对账两处 | a 类：删「唯一」。`:11-12`「发布形态：仓库里只有这一份」说的是仓库内无副本，为真，不动 |
| 10 | `npm/cli/test/npx-bootstrap.test.mjs:390` | 「env 是 overrides.env 的同一个对象：测试原地增删 npx 信号，不必重建安装器」 | `npxInstaller` 没有 `overrides` 参数，但 `createInstaller(adapter, overrides = {})`（`installer-core.mjs:2188`）的第二参就是它传入的字面量；`makeContext` 取 `overrides.env \|\| process.env` 不拷贝；`:413/:422/:431/:448` 原地改 `h.env` | f 类保留：只是用了被调方的形参名，不够精确但为真 |
| 11 | `npm/migration.test.mjs:98` | 「；把 HOME 指到临时目录，避免读开发者真实配置」 | 全文件无人设 HOME / USERPROFILE（`run` 的 env 只叠用例显式传入的键与 `SPECRUNE_AUTO_UPDATE`，用例只传 `SPECRUNE_BIN`） | a 类：删该从句 |
| 12 | `plugins/claude/test/install.test.mjs:201-202`、`plugins/codex/test/install.test.mjs:165-166` | 「返回的 bytes 仍然用于校验『原样复制』」「bytes 仍留作『未被复制』对照」 | 15 个调用点全是 `const { path: source } = fakeBinary()`，无人读 `bytes` | a 类：删这两句 |
| 13a | claude `:86`、codex `:84` | 「安装器解析不到包内二进制时会**回退到 PATH 上的 `specrune`** 去跑 skills」 | `ctx.locateBinary()` 默认实现是 `resolveGlobalCli`（SPECRUNE_BIN → PATH → npm root → legacy）优先、`locateBundledBinary` 兜底；插件包也不再声明 `specrune` 依赖，包内无二进制。「包内优先、PATH 兜底」的机制与代码相反 | a 类：整行删。其后「不注入的话，干净的 CI runner 上这些用例全红…用例显式传 `PATH`」为真，保留 |
| 13b | claude `:53-56`、codex `:53-56` | 「安装器在仓库源码里跑会解析到本机 `npm i` 的依赖：那样『缺 specrune 依赖』的用例会变成永远绿的空壳，基线用例也会因多出一个二进制而失败」 | 用例「缺 specrune 依赖：保留裸命令并告警」已在提交 `d5e8221f` 删除；插件包不再声明 `specrune` 依赖，安装器也不再从依赖树取二进制（claude `:884`「依赖树里的平台包不再被采用」） | a 类：假句整删。真句「所有 e2e 都从隔离副本启动，仓库里有没有装依赖都不影响断言」跨旧行 55 尾 + 56，整行删除后行号错位，prove P2 按新行号线性映射旧行，保留它只剩「留孤立 `//` 行」或登记 `p1-allow.txt` 两条路，都没采用，连带删除。结果只留「copyPackage 把插件包复制到目标目录，排除 test/ 与 node_modules/。」清单只点名 claude，codex 同文同处置 |

## 疑似代码缺陷

注释描述的是设计意图、代码没做到的，只有一处，且未在清单内、未动：

- `npm/cli/lib/platforms.cjs:5-9`「为什么是 .cjs 而不是 .mjs：这份表要被四份宿主运行时同时使用，其中两份是 CJS…CJS 能被 ESM 直接 import，反过来不行，所以取交集」。
  - 注释声称：四份运行时直接 import 这份表，所以文件格式要取交集。
  - 代码实际：四份运行时都不 import，各自留镜像，由 `npm/stage.test.mjs` 对账。`.cjs` 的理由前提已不成立（`git log -S` 只命中 `72d5a494 refactor(dsh)` 切片）。
  - 判断：代码侧大概是对的——`.specrune/spec/npm/npm-distribution.md:97-100` 写明了镜像的理由（仓库内 link 形态的扩展从源码目录加载，包内 `lib/` 只在 stage 产物里存在，硬 import 会让开发态加载失败）。注释是旧意图残留。

其余核实过的「注释说有、代码没有」都不构成代码缺陷：

- `npm/migration.test.mjs:98` 的意图（把 HOME 指到临时目录）代码没做，但 claude adapter 只在没传 `--dir` 时才读 `homedir()`（`plugins/claude/src/install.mjs:526`），用例传了 `--dir root`，不会读到开发者真实配置。
- `plugins/pi/src/install.mjs:165` 说「不照抄 Go 侧的出厂模板（它还带 enableSkillCommands）」，Go 侧已经没有这份模板（`core/` 零命中）；后半句「那个键在本工具的擦除面之外，装进来却卸不掉」仍是真实的理由，代码侧没问题。

## 不是注释问题

- `plugins/claude/test/install.test.mjs:203-205`、`plugins/codex/test/install.test.mjs:167-169`：`fakeBinary()` 仍返回无人读的 `bytes`（`readFileSync(path)` 白读一次），是死数据。
- `.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts` 与源文件不同步（prove 的 P5 警告，收尾时须同步）；`.pi/extensions/specrune/index.ts.bak` 是安装残留。
- `.specrune/spec/npm/npm-distribution.md:91` 规范正文写「包名与二进制名的唯一出处是 `npm/cli/lib/platforms.cjs`」，而同一段又承认 `launcher.js` 的 `TARGETS` 是另一处解析表，与条目 9 是同一个「唯一」问题。规范未动。

## 被规范 / 文档引用

无。被删片段逐一在语料（`.specrune/spec`、`docs`、`README.md`、`AGENTS.md`、`CONTRIBUTING.md`、`plugins/*/README.md`、`npm/cli/README.md`、`.agents/skills`、`.pi/agents`）里搜过：「四份宿主运行时」只出现在 `npm-distribution.md:97`，与被删的「与四份宿主运行时」不构成同句引用；「唯一出处」4 处命中都是规范自己的陈述，不是引用这几条注释。prove 的 P4 片段命中为 0。

## 拿不准

- **条目 3 的另一半**：`plugins/opencode/src/plugin.ts:147-149`「定位 specrune 可执行文件。顺序：SPECRUNE_BIN（…见 req:cli-contract#env-contract-table）→ PATH → global 安装器注入的随包平台二进制 → project 安装状态里的 cliPath → npm 平台包向上查找。」确属错位（讲的是 `locateSpecruneBinary`，其 doc `:172-181` 已完整写了一遍），但它是 `req:cli-contract#env-contract-table` 在全文件唯一的引用，删则 prove P5 红；部分删读不通。建议主会话把这条 req 引用挪到 `locateSpecruneBinary` 的 doc 之后再删这三行。
- **条目 10**：保留。`overrides` 是 `installer-core.mjs` 里 `createInstaller` 的形参名，在测试文件里确实找不到这个名字。若判定这算「引用了不存在的东西」，需要的是改写（例如「createInstaller 的 env 参数」），超出「只删不改」。
- **条目 13a 的分类**：清单说它「现在恒真」；我的判断是「机制方向与代码相反」（PATH 是 `resolveGlobalCli` 的首选档，不是回退）。两种理解都指向删，已删，差异在此说明。
- **条目 13b 的连带删除**：真句「所有 e2e 都从隔离副本启动，仓库里有没有装依赖都不影响断言」因守卫的行号映射被连带删掉。若要保留，可行的形态是登记 `p1-allow.txt` 或改写，由主会话定。

清单外顺带发现（未动）：

- claude `install.test.mjs:104`、codex `:109-110`「继承的开发者环境变量会让「依赖缺失」用例失真」：引用的用例同样在 `d5e8221f` 删除（「缺 specrune 依赖：保留裸命令并告警」「重装时依赖缺失：旧绝对命令退回裸命令」）。
- claude / codex `install.test.mjs:70`「platforms.cjs（平台包名与 CLI 文件名的唯一出处）」：与条目 9 同病。
- `npm/cli/lib/launcher.js:9`「唯一平台映射表：npm 打包（stage.mjs）与启动器共用」：与 `platforms.cjs` 互称唯一。
- `plugins/claude/src/install.mjs:443`「与 Go 的 ScrubClaudeSettings 同语义」：Go 侧符号定义已删（`core/` 里只剩 `internal/specrune/legacycleanup.go:19、:149、:158` 三处注释提及）；`plugins/claude/README.md:100` 同样说法。`plugins/pi/README.md:93` 已写明「Go 侧实现已随平台安装层删除」。
- `plugins/pi/src/install.mjs:165` 引用已不存在的 Go 出厂模板（见上节）。
- `core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md:18` 及其两份副本（`.agents/skills/…`、`plugins/claude/skills/…`）写「the installer adds `extensions`, `prompts` and `enableSkillCommands`」，代码并不写 `enableSkillCommands`。

## 自检结果

- gofmt：不适用（W7 无 Go 文件）。
- `node --check`：9 个改动文件全部 exit 0（`plugins/pi/src/install.mjs`、`plugins/pi/src/extension.ts`、`plugins/opencode/src/plugin.ts`、`npm/cli/lib/installer-core.mjs`、`npm/stage.mjs`、`npm/cli/lib/platforms.cjs`、`npm/migration.test.mjs`、`plugins/claude/test/install.test.mjs`、`plugins/codex/test/install.test.mjs`）。
- 聚焦测试（全过）：`npm/stage.test.mjs` 15 过 1 跳过；`npm/migration.test.mjs` 4/4；`npm/cli/test/npx-bootstrap.test.mjs` 23/23；`plugins/claude/test/install.test.mjs` 43/43；`plugins/codex/test/install.test.mjs` 47/47；`plugins/pi/test/install.test.mjs` 45/45、`package.test.mjs` 2/2；`plugins/opencode/test/install.test.mjs` 37/37、`package.test.mjs` 2/2。
- prove 最后一行：`通过（2.5s）→ deletions.log`（统计行：12 个文件；已改动 12 个；整行删除 42 行；P4 片段命中 0；两条 P5 镜像警告）。
- 未跑全量测试；未 commit / push。
