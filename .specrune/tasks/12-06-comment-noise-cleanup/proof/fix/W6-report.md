# W6 处置报告：与代码对不上的注释

范围：`proof/fix/W6.txt` 的 7 个文件；行号已按当前工作区重新定位。

## 逐条处置

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|------|---------|---------|------|
| 1 | `plugins/dsh/plugin.js:82-83` HookBridge | 「缓存 TTL 1s、每轮只调一次」 | 每轮 `Promise.all([session.context, workflow.state])`（`plugin.js:688`）调两次；Go 侧 per-call 不缓存（`core/internal/cli/hookserve.go:16-19`） | a。跨行从句「、每轮只调 / 一次」两行各删自己那段。其余保留：「缓存 TTL 1s」是规范里常驻方案的假设 TTL（`architecture.md:127`），「那个节省从不发生」规范同句（`architecture.md:68`） |
| 2 | `plugins/dsh/plugin.js:139` | — | `killTree(child);        else {` 两语句同一行，master 即如此 | g。不动 |
| 3 | `plugins/dsh/plugin.js:340` | `prefixPromptWithRole` 上叠了两块 JSDoc，第一块讲 `recordRoleForChild`，且称「start 的 run.id … 都经此写入」 | `recordRoleForChild` 唯一调用点在 `prepareContinuable`（`plugin.js:903`）；`start()` 走 `prefixPromptWithRole`，不写映射 | b。删第一块三行。第二块（角色正文前缀进 `request.prompt`）核实成立，保留 |
| 4 | `plugins/dsh/plugin.js:758`；`plugins/dsh/test/volatile-context.test.mjs:116` | 「写缓存（空段删键）」 | `createVolatileCache().set` 开头 `if (!text) { map.delete(key); return; }`（`plugin.js:523`）；测试里 `cache.set(keyFor(sessionId), "")` → 删键 → provider `?? ""` | f。保留，两处都与代码一致 |
| 5 | `plugins/dsh/locate.js:4-17` 头注释顺序表 | ③ 状态 cliPath、④ 同目录副本、⑤ npm 平台包、⑥ `$DSH_HOME`、⑦ PATH 裸名；末句「顺序治理『PATH 漂到旧版 CLI』的实害」 | 实际：APP → ENV → `findOnPathBinary()`（PATH 绝对路径）→ 状态 → 同目录副本 → npm 平台包 → `$DSH_HOME` → 裸名。d9463daa 把 PATH 提前后表没跟上 | a/c。删位次号 ③–⑦（各差一位），①② 随之删掉（断号的表读不通）；末句整行删。函数 doc「PATH 排在注入路径之前」与规范 `npm-distribution.md:223-232` 一致，保留 |
| 6 | `plugins/dsh/src/install.mjs` 原 :284-294 | `panelTemplateFiles` 上方叠着两段讲 `templateFiles` 的 doc | 内容本身为真，只是挂在别的函数上 | b。删前两段和两个 `//` 分隔行，共 11 行；第三段「panel 是完整的独立 npm 包」保留 |
| 7 | `plugins/dsh/src/install.mjs` 原 :326-328 `templateFiles` doc | 「bin/specrune[.exe] 是插件自带的 CLI：解析不到…就不产出这一项…运行期 locate 自然回退 npm 平台包与 PATH」 | 插件不再带二进制，无论解析成功与否都不产出该项；locate 现在 PATH 优先 | a。三行全删。第三行尾「解析结果可以作为参数传入，测试与 status 复用同一次解析」为真，但三行并一行会被 P2 拒（新行只能对到旧行 1），又不能用 p1-allow，只能随整块删；签名 `templateFiles(bundledBinary = locateBundledBinary(), ctx)` 已自解释 |
| 8 | `plugins/dsh/src/install.mjs:325` | 「副本仍被 locate.js 的 ② 与卸载时…认领」 | locate.js 的 ② 是 SPECRUNE_BIN；副本档原为 ④，现表已无序号 | a。删「的 ②」 |
| 9 | `plugins/dsh/src/install.mjs:340-341` `normalizeStateFiles` doc | 「形状不明的条目在这里丢掉，比让 resolve 拿到 undefined 崩掉整个 status」 | 遇任一坏条目对整组 `return null`，`loadState` 报「files 条目形状不符」 | a。删「——形状不明的条目在这里丢掉，比让 resolve 拿到」和下一行；剩「状态文件在仓库外、可被手工改，/ status 会把它当路径用」（后者为真：`resolveWithin(targets.neutralDir, entry.path)`） |
| 10 | `plugins/dsh/src/install.mjs:286` | 「不进行使能目录」 | 笔误（应为「不进」） | g。不动 |
| 11 | `plugins/dsh/panel_follow.js:6` | 「原子写 + 同值跳过」 | `writeFileSync(file, repoRoot + "\n", "utf8")` 直接覆盖，没有 tmp+rename；同值跳过靠闭包 `last`，plugin.js 是常驻宿主进程里的 cordis 插件，跨轮有效 | a。删「原子写 + 」；「同值跳过」保留 |
| 12 | `plugins/dsh/test/install.test.mjs:720` `fakeBinary` doc | 「bytes 仍用于校验『按原始字节复制』」 | 全文件 17 处 `const { bin } = fakeBinary()`，无人读 `.bytes`；安装器不再复制二进制 | a。第一行删「bytes 仍用于校验」，第二行整行删；剩「fakeBinary 必须可执行：安装结束时会用它跑 skills。」 |
| 13 | `plugins/dsh/test/install.test.mjs:68` | 「所有 e2e 都从隔离副本启动」 | 两个用例（:811 平台包、:1344 破损包）各自 `copyPackage` 建独立副本，并从副本的 `bin/specrune-dsh.mjs` 启动 | f。保留。它们也是从隔离副本启动，注释没说「同一个副本」 |
| 14 | `plugins/dsh/test/install.test.mjs:450` | 「manifest 里还没有 dsh.profile.bundles 的登记」 | 种子 `bundles: ["@deepseek-ai/dsh-base"]`：键在，本包不在 | f。保留。本仓库的「登记」一直指「本包登记进 bundles 数组」（`install.mjs:2`、USAGE），只是省了主语 |
| 15 | `plugins/dsh/test/install.test.mjs:976` | 「只装中立目录、不登记」 | 完整安装（含 pnpm link、依赖登记）后 `delete manifest.dsh` | a。删「只装中立目录、」；剩「不登记：模拟旧版安装器装出来的 profile。」——旧装配正是「有 link 与受管块、无 bundles 登记」（`install.mjs:731`） |
| 16 | `plugins/dsh/test/volatile-context.test.mjs:142` | 「已存在键更新不触发淘汰」 | 实现 `if (!map.has(key) && map.size >= limit)` 成立 | f。保留。但只断言 k2 没被淘汰，抓不到 k3 被误淘汰，见下 |
| 17 | `plugins/dsh/panel/test/source.test.mjs:631` | 「dsh 不进列表，只列可管理的」 | dsh 不在列表是因为后端 `HOSTS` / `GLOBAL_HOSTS` 不含它（`panel/lib/index.js:181-188`、`:1479-1482`）；这个 filter 只按 `manageable && !dir` 筛 | a。删「dsh 不进列表，」；剩「只列可管理的。」 |

## 疑似代码缺陷

- `plugins/dsh/panel_follow.js:13`：注释原称「原子写」，代码是 `writeFileSync` 直接覆盖。读者是面板进程（`panel/lib/index.js:427` 读 `state/active-repo`）。一行小文件，读到撕裂内容的概率很低；我判断注释一侧过度承诺，代码可接受。要严格就得改成 tmp+rename，本轮没动。
- `plugins/dsh/locate.js:4-16` 顺序表漏了 PATH 绝对路径这一档（`findOnPathBinary()`，在 SPECRUNE_BIN 之后、状态之前）。代码一侧是现行规范（`npm-distribution.md:223-232` PATH 优先），注释一侧是 d9463daa 之前的样子。本轮只能删不能加，要不要补一行由主会话定。
- `plugins/dsh/test/volatile-context.test.mjs:142-145`：缺「k3 仍在」的断言，实现若误淘汰队首也绿。
- `plugins/dsh/src/install.mjs:258`：`missingBinaryWarning` 的用户可见文案「运行时按定位链找机器上那份 specrune CLI，找不到才回退 PATH」与 PATH 优先矛盾。是字符串字面量，不是注释，没动。

## 不是注释问题

- `plugins/dsh/plugin.js:139`：`killTree(child);        else {` 两条语句挤同一行。
- `plugins/dsh/src/install.mjs:286`：「不进行使能目录」笔误。
- `plugins/dsh/test/install.test.mjs:721-724`：`fakeBinary()` 返回的 `bytes` 字段无人读。
- `plugins/dsh/test/volatile-context.test.mjs:142-145`：缺 k3 断言（同上）。
- `plugins/dsh/panel/test/source.test.mjs`：8 个 `test(` 名字完全重复（结束后只给摘要… / 客户端升级链路… / 升级输出落盘… / 宿主状态与动作… / 有冲突就算有事可做… / 执行中默认折叠正文… / spawn 带 NO_COLOR… / stdin 预置终端查询应答…），各出现 2 次。

## 被规范 / 文档引用

无。P4 片段命中 0。保留的「那个节省从不发生」「缓存 TTL 1s」虽在规范里有同句，但没有删，不需要处理。

## 拿不准

- #13、#14 按宽泛读法判为真保留了；如果主会话认为读者会读成「同一个副本」「bundles 键不存在」，可以再删。
- #5 删序号时把为真的 ①② 也删了：③–⑦ 必须删，剩 ①② 的断号表读不通，按规则 a「连半截一起删」。
- #7 为真的一句随整块删除，原因是 P2 把新行对到旧行 1，三行并一行过不了；p1-allow 按要求没用。
- `plugins/dsh/locate.js:10-11`「运行时不再重复探测——每轮 hook 都是新进程，spawn 一次 npm 要 200–500ms」：运行时每轮确实会 statSync 扫 PATH，但宾语被破折号后的理由限定为 spawn npm 式探测（`locateViaNpmPackage` 是纯 fs），按不够精确不算假保留了。
- prove 的两条 P5 镜像警告（`.pi/extensions/specrune/index.ts ↔ plugins/pi/src/extension.ts`、`.opencode/plugins/specrune.ts ↔ plugins/opencode/src/plugin.ts`）是分支上既有的改动，本轮没碰这两组文件。

## 自检

- gofmt：本轮无 Go 文件，不适用。
- `node --check`：7 个文件全部 exit 0。
- prove：`通过（1.9s）→ deletions.log`（已改动 6 个；整行删除 68 行；P4 片段命中 0；只变数字的注释行 3）。
- 聚焦测试：`volatile-context` / `package` / `panel/test/source` 81 过 0 败；`install.test.mjs` 57 过 0 败。
