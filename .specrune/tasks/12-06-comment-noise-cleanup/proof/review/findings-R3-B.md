# R3-B 评审发现（追加范围：plugins 与 npm，提交 20f10ac1 / 03f8ed5c / 6ea238c1 / 20bdbd7b）

- 评审对象：`git diff -U0 213d201b -- plugins npm .pi .opencode`（21 文件，+95/−150），逐处对照 HEAD 代码。
- 规则依据：worker-prompt.md 规则 a–g；prd R2/R3/R8、验收标准 6；quality-guidelines#comment-doc-conventions。
- 只读评审，未改任何被审文件。行号均为 HEAD（5c879e6a）。

## 统计

blocker 0 · major 1 · minor 5 · nit 8（另：逐处判定里 1 处「存疑」，见 F4 与表尾注）

## 发现

**F1 · major · plugins/dsh/locate.js:4-16（文件头）**
- 证据：文件头仍写顺序「SPECRUNE_BIN_APP → SPECRUNE_BIN → 状态里的 cliPath（"这是实装形态的正路……运行时不再重复探测"）→ 同目录 bin → npm 平台包 → $DSH_HOME → PATH 裸名兜底」，而 `locateSpecruneBinary()`（locate.js:99-121）实际是 SPECRUNE_BIN_APP → SPECRUNE_BIN → `findOnPathBinary()` → `locateViaState()` → `locateViaBundledBinary()` → `locateViaNpmPackage()` → $DSH_HOME → 裸名。函数自己的 doc（locate.js:86-90）写「PATH 排在注入路径之前……req:npm-distribution#install-awareness」，规范 .specrune/spec/npm/npm-distribution.md:223-232 同（d9463daa 起 PATH 优先）。W6 删掉了文件头末句「顺序治理 PATH 漂到旧版 CLI 的实害」与 ①–⑦ 序号，但顺序清单本体仍与代码相反，且「运行时不再重复探测」是假的（每轮 hook 都探 PATH）。W6 报告已列为「拿不准」交主会话，未处置。
- 影响：读者按文件头会得出「状态里的 cliPath 先于 PATH」的错误结论——正是「删掉会做错改动」判据的反面；违反 R3「删后剩余必须仍为真」与验收标准 6。
- 建议（只删不改范围内可做）：整段删 locate.js:4-16 的顺序清单（与函数 doc 重复，函数 doc 是真的）；至少删「状态里的 cliPath ……运行时不再重复探测……」整档与末行「PATH 裸名兜底」。需用户拍板删整段还是只删两档。

**F2 · minor · plugins/dsh/panel/lib/index.js:174-175**
- 证据：删掉 :165 的「（init 路由按勾选拉起）」后，HOSTS 的 doc「与上面的 init 表刻意分开——init 只建核心，不再按勾选装宿主。」里「init 表」失去指代（上方 PROJECT_HOST_INSTALLERS 的 doc :165-166 现为「可在项目级装配的宿主安装器：四平台安装器都支持 …」，不再提 init）；「不再按勾选装宿主」是变更史叙述（quality-guidelines：之前/原来/不再 一类不进注释）。
- 建议：删「与上面的 init 表刻意分开——」与「，不再按勾选装宿主」两处，留「面板上可管理的宿主（11-08）。init 只建核心。」

**F3 · minor · plugins/dsh/panel/lib/index.js:178-179**
- 证据：「dsh 只有 global 且 allowDir=false（传 --dir 直接 usagef）；」「manageable=false 的只显示状态；」——HOSTS（index.js:181-186）四个成员全是 `manageable: true`，且没有 dsh；两条规则在表里零实例（dsh 适配器确有 `allowDir: false`，plugins/dsh/src/install.mjs:1226-1228，句子本身真，但与本表无关）。:179 删「dsh（只显示）+」后这两个例子成了悬空例。
- 建议：两行删；若按 R3「拿不准保留」不动也可接受，交用户。

**F4 · minor · plugins/dsh/panel/lib/index.js:983（存疑）**
- 证据：「两条豁免：项目列表是「填 repo 之前」的首屏数据源，宿主管理只看全局。」REPO_FREE_ROUTES（index.js:803-822）实际 15 条以上、四类理由（项目列表/版本/宿主管理、初始化整条链、升级轮询、ui-state）。W5 判「『两条』指两类理由，不够精确不算假」而保留；但 R2 明列「与数量对不上」为删除对象，且读者据此会以为只有两类路由免 repo。
- 建议：只删「两条豁免：」四字，理由句保留；或维持 W5 判断，请用户裁决。

**F5 · minor · plugins/opencode/src/plugin.ts:170-171（搬移落点）**
- 证据：moves.jsonl 第 5 条把旧 :149 两行「SPECRUNE_BIN（本地开发期覆盖，与 pi 扩展同名，」「见 req:cli-contract#env-contract-table）」放在顺序链末行「→ 裸名（让 spawn 自己报 ENOENT）。」之后，读起来像续写链条的残句。内容真、`req:` 标记保留、目标 slug 存在（.specrune/spec/cli-contract.md:26）。
- 建议：现状可接受（P1 禁止并句）。若放宽 P1，并回首行括号「SPECRUNE_BIN（开发期覆盖，与 pi 扩展同名，见 req:cli-contract#env-contract-table）→ …」最顺。

**F6 · minor · 报告证据栏（影响验收标准 6 的「经独立评审核实」记录）**
- W5-report.md 第 2 条（client.js 旧 :976-988 悬空 JSDoc）证据写「行字段取法不一致」——不准确：`taskRefByTitle`（client.js:1018-1035）确实读 `row?.task || row?.taskRef || row?.header?.task || row?.header?.taskRef || row?.taskId`。成立的理由是「挂错位置（块后无函数）+ 枚举漏了权威源（CLI 会话文件，client.js:1001-1016）」。
- W5-report.md 疑似缺陷 #2 写 `deriveChildren`「每次刷新多跑一次 `git status --porcelain`」——实际 `porcelainRows` 跑的是 `git worktree list --porcelain`（index.js:858-861）；结论（死变量、白跑一次 git）不变。
- 建议：改两处措辞。

**nit（不计数）**
1. client.js:2466-2468 删「配色沿用……」后留孤行 `* 不能拿`；client.js:1653-1655 WtTree doc 三行换行破碎。
2. index.js:669 删「五级顺序含 npm 平台包档，」连带丢了为真的「含 npm 平台包档」（`locateViaNpmPackage` 在链上）；信息损失可忽略。
3. plugins/dsh/src/install.mjs:316-323 搬移后两段之间丢了原文的 `//` 分隔行；旧 doc 为真的尾句「解析结果可以作为参数传入」一并丢失（签名自解释，可接受）。
4. 「唯一出处」口径不一：本轮在 npm/cli/lib/launcher.js:9、npm/cli/lib/platforms.cjs:3 与 claude/codex 测试里删了「唯一」，但 plugins/opencode/src/plugin.ts:52、plugins/pi/src/extension.ts:101 仍写「npm 平台包映射表：唯一出处是 npm/cli/lib/platforms.cjs」，plugins/dsh/test/install.test.mjs:61、plugins/opencode/test/install.test.mjs:118、plugins/pi/test/install.test.mjs:122 仍写「（平台包名与 CLI 文件名的唯一出处）」。建议下一轮统一成同一说法。
5. npm/stage.mjs:159-160 并句后换行成「安装器 / 从自身包里 import」；npm/migration.test.mjs:98 残句「// global 安装在 --dir 下」无句号；plugins/claude/test/install.test.mjs:201-202「只是内容换成……」失去对比对象（codex 版已剪掉「只是」）。
6. plugins/pi/src/install.mjs:163-165 主会话删段后「只写擦除面内的键」这一设计理由丢失（implement.md 已记「值得在正确的位置补一句」）。
7. index.js:179 `manageable=false` 分支代码仍在（:1493 附近），注释例删后代码与注释不对称（与 F3 同源）。
8. 13a（claude :86 / codex :84「解析不到包内二进制时回退 PATH 上的 specrune」）：按 HEAD 的 `locateBinary`（installer-core.mjs:1915-1919 = `resolveGlobalCli` PATH 优先 ‖ `locateBundledBinary` 兜底），「包内优先、PATH 兜底」的机制确已不成立，判定成立；但 `runSkillsCli` 的 `bundledBinary || "specrune"`（installer-core.mjs:1609）终兜底仍是 PATH，删除有轻微信息损失。

## 逐处删除判定

| 提交 | 位置（旧→HEAD） | 被删内容 | 判定 | 依据 |
|---|---|---|---|---|
| W5 | client.js:6 / :2589 | `(max-width 960 居中)`、` + 居中内容列` | 成立 | `.sp-pageContent{width:100%…}`（client.js:140），:138「不设 max-width」 |
| W5 | client.js:50 | `无默认仓库：跟随信号 / 分组首项自动采用（prd Q1）` | 成立 | 挂在 `const join` 上；「分组首项」无代码；index.js:19「无默认值」 |
| W5 | client.js:976-988 | 悬空 JSDoc（会话绑定任务 ref） | 成立 | 块后无函数；枚举漏权威源（证据栏措辞见 F6） |
| W5 | client.js:1669-1671 | WtTree「refs 字典序逐条 join…」「＋ 新建分支在列表底部」 | 成立 | WtTree 按 bases 递归（:1670-1720）；「＋新建分支」在卡头 :3348 |
| W5 | client.js:2486 | showPanelToast「反色变量」 | 成立 | 实现 bg-layer-2 + label-primary（:2493-2504） |
| W5 | index.js:9 / :20 | 「只读看板，无写路径」「一律 400」 | 成立 | POST 路由 :16-18；REPO_FREE_ROUTES :803、:984-986 |
| W5 | index.js:165 | 「（init 路由按勾选拉起）」 | 成立 | init 路由 :1273-1300 只跑 `init --developer`；表只用于 :1286 校验 |
| W5 | index.js:179 / :1481 | 「dsh 是面板自己的宿主…」「dsh（只显示）+」 | 成立 | HOSTS :181-186 无 dsh，全 manageable:true |
| W5 | index.js:1482 | 「安装器缺失的项带 error」 | 成立 | hostStatus :704 `missing: true` |
| W5 | index.js:234 / :671 | 「固定四」「五级顺序含 npm 平台包档」 | 成立 | DOC_FILES 六项 :240-247；specruneExe 七档 :128-150（nit 2） |
| W5 | index.js:870-873 / :912 / :923 / :1707-1710 | merge-base 推导、`.specrune-base 标记` | 成立 | deriveChildren 只 `readBases`；载体 `specrune-bases.json`（:875-876） |
| W6 | locate.js:4-16 | ①–⑦ 序号、「顺序治理 PATH 漂到旧版 CLI 的实害…」 | 成立 | PATH 优先（d9463daa、npm-distribution.md:223-232）；残留见 F1 |
| W6 | plugin.js:82 | HookBridge「每轮只调一次」 | 成立 | :686-688 两次调用各起进程 |
| W6 | plugin.js:340 | 叠在 prefixPromptWithRole 上的 recordRoleForChild doc | 成立 | recordRoleForChild :351，调用点 :903 |
| W6 | src/install.mjs:327-329 / :338 | templateFiles 旧 doc 三行、「②」 | 成立 | 二进制不进落盘清单 :328-329；搬移见下节 |
| W6 | src/install.mjs:352 | normalizeStateFiles「比让 resolve 拿到 / undefined 崩掉…」 | 成立 | :350-362 坏条目整组 `return null` |
| W6 | panel_follow.js:6 | 「原子写 +」 | 成立 | :18 `writeFileSync` 直接覆盖 |
| W6 | test/install.test.mjs:725 / :986、panel/test/source.test.mjs:631 | bytes 句、「只装中立目录」、「dsh 不进列表」 | 成立 | `.bytes` 零引用；完整安装后 `delete manifest.dsh`；后端 HOSTS 不含 dsh |
| W7 | launcher.js:9、platforms.cjs:3 | 「唯一」 | 成立 | stage.test.mjs:157「TARGETS 与 lib/platforms.cjs 是出处」（nit 4） |
| W7 | claude/pi install.mjs:443 / :174 / :231 / :234 | 「与 Go 的 ScrubClaudeSettings / sameExtensionMount / ScrubPiSettings 同语义」 | 成立 | core/ 无定义，仅 legacycleanup.go:19、149、158 注释提及 |
| W7 | pi install.mjs:163-165（主会话） | 「不照抄 Go 侧出厂模板（它还带 enableSkillCommands）…」 | 成立 | `enableSkillCommands` 全仓零命中（nit 6） |
| W7 | opencode plugin.ts:149-156 | findOnPathBinary 上的顺序表 + viaCmd 段 + win32 回退 | 成立 | viaCmd :178-179 保留；exe→.cmd→.bat :153-163；顺序表与 :167-169 重复 |
| W7 | opencode plugin.ts:954 | 「判据见 INJECTION_SENTINEL 上方的注释」 | 成立 | 判据在 :613-624（下方） |
| W7 | installer-core.mjs:424 | resolveGlobalCli「只在安装期调用」 | 成立 | 调用点 :537、:591、:1918 |
| W7 | platforms.cjs（主会话） | 「唯一」+「为什么是 .cjs」整段 + 「与四份宿主运行时都」 | 成立 | 唯一 import 在 installer-core.mjs:80；运行时各自留镜像 |
| W7 | migration.test.mjs:98 | 「把 HOME 指到临时目录」 | 成立 | 文件内无 HOME 设置 |
| W7 | stage.mjs:159-160 | 「安装器与四份宿主运行时都……import」 | 成立 | 五个安装器；运行时不 import |
| W7 | claude/codex test:86/84、:93/91、bytes 句 | 缺 specrune 依赖用例描述、HOME/SPECRUNE_BIN 用例描述 | 成立 | 用例已删（claude :884 现为「平台包不再被采用」用例）；`.bytes` 零引用 |
| W7 | claude :86 / codex :84（13a） | 「解析不到包内二进制时回退 PATH 上的 specrune」 | 成立（边界） | `locateBinary` = resolveGlobalCli PATH 优先 ‖ locateBundledBinary（installer-core.mjs:1915-1919）；nit 8 |
| 镜像 | .opencode/plugins/specrune.ts、.pi/extensions/specrune/index.ts | — | 纯同步 | blob 与源文件相同，HEAD `cmp` 一致 |

合计 34 处：成立 33，存疑 1（F4「两条豁免」是保留项而非删除项，列此只为让用户裁决），删错了 0。

## 搬移核对（proof/moves.jsonl，本范围 4 条）

| 文件 | 落点 | 内容核实 | 备注 |
|---|---|---|---|
| plugins/dsh/src/install.mjs:316-323 | `export function templateFiles(...)` 上方（:324） | 真：plugin.js:35-36 相对导入 locate.js / panel_follow.js；package.json:24-25 `bundle.patch` 指 cordis.patch.yml | 两段间缺 `//` 分隔（nit 3） |
| plugins/opencode/src/plugin.ts:170-171 | 顺序链末行之后 | 真；req 标记保留、slug 存在 | 残句观感（F5） |
| plugins/opencode/src/plugin.ts:824-831 | `function autoUpdateNotice(root: string)` 上方 | 真：:833 `SPECRUNE_AUTO_UPDATE === "0"`；seen 按 root+fingerprint（:837）；mark 在 :953 | 原块无 @ 行，无损失 |
| plugins/pi/src/extension.ts:858-864 | `function buildAutoUpdateNotice(state)` 上方 | 真：autoupdate.go:316-320、:341-345、:384-391 三种 Reason；extension.ts:898-910 白名单渲染 | 原块无 @ 行，无损失 |

## 非注释改动

无。`git diff -U0 213d201b -- plugins npm .pi .opencode` 全部 +/- 行按「去前缀与缩进后不以 `//`、`/*`、`*`、`#` 开头」过滤为空；`//go:`、nolint、eslint、@ts-、`ponytail:` 零触碰；`req:` 标记集合不变（唯一触碰 req 行的是 opencode 搬移两行）；JSDoc @ 行齐全（client.js:2469-2470 `@param` 两条在，被删的悬空块与搬移块原本都无 @ 行）。

## 疑似代码缺陷裁决（供用户）

| # | 位置 | 注释声称 | 代码实际 | 谁更可能对 | 建议 |
|---|---|---|---|---|---|
| A | plugins/dsh/panel/lib/index.js:1235-1245 | 「offset 是前端已收到的字节数」 | `size = Buffer.byteLength(raw, "utf8")`，却 `raw.slice(from)` 按码元切，返回 `offset: size` | 注释侧。日志含中文（「[面板]」）时下轮起点偏后，新内容开头被跳 | 代码侧修：`Buffer.from(raw).subarray(from).toString()` 或全按码元 |
| B | plugins/dsh/panel/lib/index.js:899-906 | （被删注释描述的 merge-base 推导） | `rows`、`mounted` 定义后未用；每次刷新多跑一次 `git worktree list --porcelain` | 代码是死代码 | 删两行（非本轮范围） |
| C | plugins/dsh/panel_follow.js:18 | 「原子写」 | `writeFileSync` 直接覆盖；读者 index.js:425-431 trim、异常回 "" | 注释过度承诺，代码可接受（撕裂只影响一轮） | 维持现状或 tmp+rename |
| D | plugins/dsh/locate.js:4-16 | 状态 cliPath 先于 PATH、运行时不探测 | PATH 优先，规范同 | 代码侧 | 见 F1，删注释 |
| E | plugins/dsh/src/install.mjs:258 | — | 用户可见文案「运行时按定位链找机器上那份 specrune CLI，找不到才回退 PATH」与 PATH 优先矛盾 | 文案过时 | 字符串字面量，非注释，另开改 |

## 验证

- 测试（WSL node，PATH/SPECRUNE_BIN 指向 bin/specrune_v0.12.1-25-g582f2a3f_linux_amd64）：npm 186/186；claude 45/45；codex 50/50；dsh 202/207（2 败：research-files / record-session-records「真装配」用例依赖已不存在的 .specrune/tasks/11-22-research-demo、11-23-record-demo，夹具缺失，与本轮无关；3 跳）；pi 45/47、opencode 36/39——同环境用 `git archive 213d201b` 跑基线，pi 同 2 败、opencode 同 3 败（「缺少开发者身份」等环境原因），与本轮无关。
- Windows 侧（cmd.exe）跑 panel 测试必败：假 subprocess 以 ":" 切 PATH（clone-route.test.mjs:22、hosts.test.mjs:34），设计只支持 POSIX，与本轮无关。
- 被删句特征片段 grep .specrune/spec、docs、README、AGENTS、skills、.pi/agents、.opencode、.pi：零命中（「只读看板」唯一命中是 specrune-board skill 的离线看板，不相干）。

Candidate: red（仅因 F1；F1 一次纯删除即可转绿，其余 minor 不阻塞）
