# W5 处置报告：与代码对不上的注释（client.js / index.js）

结论：16 条里 14 条删了假的句子或整行，2 条（#8、#16）核实后注释成立、保留；另在清单条目同一注释块里顺带删了 3 处假从句（#1 的第二处、#4 的「＋ 新建分支」、#15 的载体描述）。只删不改，没动代码、测试名、规范和 Markdown。守卫 prove 通过。

行号为改后的当前行号。文件均在 `plugins/dsh/panel/lib/`。

## 逐条处置

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|---|---|---|---|
| 1 | client.js:6、client.js:2589 | pageContent 是 `max-width 960 居中`；工作区根是「pageHeading + 居中内容列」 | `.sp-pageContent{width:100%;margin:0;padding:0 clamp(16px,2.2vw,40px) 48px}`，STYLE 内注释写明「不设 max-width，宽度随主区走」 | 删 client.js:6 的 `(max-width 960 居中) `；同一主题的 client.js:2589 删 ` + 居中内容列`（清单外顺带） |
| 2 | client.js:50（原） | 「无默认仓库：跟随信号 / 分组首项自动采用（prd Q1）」 | 紧贴的是 `const join = (a, b) => …` 路径拼接函数；「跟随信号」「分组首项」全文件只此一处，没有对应代码 | 整行删（挂错位置的残留） |
| 3 | client.js:980-988（原） | 悬空 JSDoc：会话绑定任务 ref 的取法「1. 会话行 task/taskRef/taskId 字段 2. 会话标题里的任务目录名」 | 块后没有函数，直接接 `resolveSessionTask` 的 doc；实际取法：`resolveSessionTask` = 缓存 → `api.sessionTask` → null；`taskRefOfSession` = 缓存 → 异步 → 兜底 `taskRefByTitle`（行对象字段直取 → 标题正则 → 标题包含）；真正的删除理由是：块后没有函数、内容属于别处，且漏了权威来源 `specrune-bases.json` | 整块 9 行删 |
| 4 | client.js:1653-1656 | WtTree：「refs 字典序逐条 join worktree（挂载/纯分支二态）」「『＋ 新建分支』在列表底部，弹层 composer」 | 函数内注释与实现：以 `specrune-bases.json` 的 child→parent 映射递归渲染多级树，只有无父纯分支按字典序分「其他分支」前缀组；WtTree 内没有「＋ 新建分支」按钮（入口在卡头 client.js:3348、2820；WtTree 内只有「＋子分支」） | 删 `refs 字典序逐条 join worktree（挂载/纯分支二态），`；删 `；「＋ 新建分支」在列表底部，弹层 composer（base+name 两字段）`（清单外顺带），留 `// 尾随。`。「detached 兜底尾随」「highlight {path,at}」核实成立，保留 |
| 5 | client.js:2466-2468 | toast「配色沿用主按钮那对反色变量（fill / foreground 成对反转）」 | 实现：`background: …bg-layer-2…` + `color: …label-primary`；函数体注释写「跟随主题而非反色，不像 button-primary-fill/foreground 那样是反色对」。doc 与实现自 ac3b1b77 起就不一致 | 删第一句（整句假），该行留 `* 不能拿`；后两句见「拿不准」 |
| 6 | index.js:9 | 「路由面（只读看板，无写路径）」 | 同一块 index.js:16-18 列着 `POST /specrune/worktrees`、`/merge`、`/delete`，另有 host、project、ui-state 等 POST 路由 | 删 `（只读看板，无写路径）` |
| 7 | index.js:20 | 「缺 repo 一律 400」 | `REPO_FREE_ROUTES`（index.js:803）豁免 15 条路由；index.js:988-990 `if (!isRepoFree && !repo)` 才 400 | 删 `一律 400，`，留「缺 repo 由面板提示用户填写」（对非豁免路由成立）。上一行「repo 来源是显式 ?repo=，无默认值」成立，保留 |
| 8 | index.js:148 | `/* 探测失败落 PATH */` | `specruneExe` 七档都不中时返回裸名 `"specrune"`（index.js:150），下游 `subprocess.resolveExecutable` 按宿主 PATH 解析（index.js:495-498、576-581 注释） | **保留**。在调用方效果层面成立：裸名就是交给 PATH 解析，属不够精确而非假 |
| 9 | index.js:165 | 「宿主安装器（init 路由按勾选拉起）」 | `PROJECT_HOST_INSTALLERS` 只在 index.js:1281 用于校验平台名；init 路由只跑 `specrune init`，不拉安装器（index.js:1276-1277 注释「勾选本身不再触发安装器」） | 删 `（init 路由按勾选拉起）` |
| 10 | index.js:179、index.js:1473 | 「manageable=false 的只显示状态：dsh 是面板自己的宿主」；「状态路由：全局三个 + dsh（只显示）+ …」 | `HOSTS`（index.js:181-186）只有 pi/opencode/claude/codex，全部 `manageable: true`，没有 dsh；hosts 路由 rows = `GLOBAL_HOSTS` + 有 dir 时的 codex，没有 dsh 行 | 删 `：dsh 是面板自己的宿主，卸了面板跟着坏`；删 `dsh（只显示）+ `。「manageable=false 的只显示状态」机制本身成立（index.js:1493 后端拒绝、client.js:3419 前端过滤），保留 |
| 11 | index.js:1474 | 「安装器缺失的项带 error，照样列出」 | `hostStatus` 缺安装器返回 `missing: true`（index.js:704）；`error` 是「安装器在但跑挂了」（index.js:712，doc 见 index.js:694-696） | 删 `；安装器缺失的项带 error，照样列出` |
| 12 | index.js:234-235 | 「docs 固定四文档」 | `DOC_FILES`（index.js:240-247）六项：prd/design/implement/record/research/review；下一块注释自己写「任务产物六维」 | 删 `固定四`，留「docs 文档、1MiB 字节生切」 |
| 13 | index.js:669 | 「五级顺序含 npm 平台包档」 | `specruneExe`（index.js:128-150）七档来源 + 裸名兜底；locate.js 头注释也按 ①-⑦ 列 | 删 `五级顺序含 npm 平台包档，`。「与宿主桥 plugin.js 同一契约，见顶层注释」成立（plugin.js:35 `import { locateSpecruneBinary } from "./locate.js"`），保留 |
| 14 | index.js:866-869、index.js:905、index.js:915 | 「派生关系推导…用 merge-base --is-ancestor 判『X 派生自 M』…只把 bare 分支挂到已挂载/主检出的父下（mounted×bare）」；「① 权威：面板创建时写的 `<worktree>/.specrune-base` 标记文件」；「面板创建的分支（有 .specrune-base 标记）显示挂靠」 | `deriveChildren`（index.js:899-918）只读 `specrune-bases.json`，没有 merge-base 推导（index.js:913-915 括号里自己写「拓扑兜底推导已删」）；`mounted`/`rows` 定义后未使用；载体是 `<git-common-dir>/specrune-bases.json`（index.js:876-879），不是 worktree 内的 `.specrune-base`；「①」没有「②」 | index.js:866 删 `：git`；三行 merge-base 描述整行删；index.js:905 原「① 权威…」整行删；index.js:915 删 `（有 .specrune-base 标记）`。主题句「派生关系推导（10-19 用户需求…）」「挂靠标记的集中存储」「两个翻过车的载体」「必须用 --git-common-dir」核实成立，保留 |
| 15 | index.js:905、index.js:915、index.js:1697-1700（原） | 同 #14 的两处；「载体用 worktree 目录内的标记文件而非 git config…`.worktrees/` 已整体 gitignore，标记文件不污染 status」 | `writeBase` 写 `<git-common-dir>/specrune-bases.json`（index.js:876-896），在 `.git/` 内，不在 `.worktrees/` 内 | 同 #14；index.js:1697-1700 四行整行删。前两行「记录派生基准：挂靠关系的权威来源…创建时基准是明确知道的」成立，保留 |
| 16 | index.js:1235 | 「offset 是前端已收到的字节数，只回新内容」 | 服务端 `offset: size` 确是 `Buffer.byteLength(raw)`（index.js:1244），前端原样回传（client.js:3185-3191）；但 `raw.slice(from)`（index.js:1245）按 UTF-16 码元切 | **保留**。注释说的协议（字节游标）与返回值一致，没说谎；实现把字节数当码元下标用，是代码缺陷，见下节 |

## 疑似代码缺陷（未改代码）

1. **升级日志增量轮询丢字**（index.js:1244-1245）：`size` 是 UTF-8 字节数，`raw.slice(from)` 的 `from` 却是上次返回的字节数，被当成字符串下标。日志含中文（`[面板]`、`specrune 退出码`）时 `raw.length < size`，下一轮从码元 `size` 起切，新内容开头会被跳过一段；纯 ASCII 日志不受影响。注释（字节协议）是对的，错的是实现：应当统一按码元（`raw.length`）或按字节切（`Buffer` 上切再解码）。哪一侧可能对：注释侧。
2. **`deriveChildren` 的死变量与白跑的 spawn**（index.js:900、903）：`const rows = await porcelainRows(repo)` 和 `const mounted = rows.filter(…)` 都没人用——它们是给已删掉的 merge-base 推导准备的。每次刷新 worktree 列表多跑一次 `git worktree list --porcelain`。被删的那段注释（#14）描述的正是这套已不存在的推导。
3. **showPanelToast 的 doc 与实现互相矛盾**（client.js:2458-2474）：doc 否决「label-primary 当背景配 bg-base」，实现正是 label-primary 作字色（底是 bg-layer-2），函数体注释又否决「fill/foreground 反色对」。三处口径不一；代码与函数体注释一致，doc 滞后。哪一侧可能对：实现侧。见「拿不准」第 1 条。

## 不是注释问题（未动）

- 上面第 2 条（死变量）、第 3 条（doc 滞后于实现）的代码侧。
- index.js:143-150：`existsSync` 不抛异常（只会返回 false），`try { if (existsSync(bin)) return bin; } catch { … }` 的 catch 分支几乎不可达——代码问题，注释「探测失败落 PATH」在效果上仍成立。
- 既有失败测试 11 个（`node --test plugins/dsh/panel/test/`，99 个里 88 过 11 失败）：clone 路由 4 个、宿主状态/卸载 4 个、升级端到端 1 个、任务详情真装配 2 个，报错均为夹具 subprocess 的 `command "git" was not found on PATH` / `command "…\bin\specrune.exe" was not found on PATH`。把我的改动还原到 HEAD 后基线同样是 88/11，与注释无关。
- 清单数字：REPO_FREE_ROUTES 实际 15 条（清单写 16 条）。
- index.js:234「旧壳 data.rs task_detail 同契约」、index.js:827 附近「契约对齐旧壳 worktrees.rs」：`data.rs` / `worktrees.rs` 已不在仓库（旧 Rust 壳），属历史参照。清单外，未动；要不要留交主会话。

## 被规范 / 文档引用

无。P4 片段命中 0。`.agents/skills/specrune-board/assets/specrune-board.html:9` 含「只读看板」四字，是离线看板自述的另一句话，不是对 index.js:9 的引用，prove 也未判命中。

## 拿不准

1. client.js:2466-2468「不能拿 label-primary 当背景配 bg-base——它们在深浅色下不同步反转，会得到『深底深字 / 浅底浅字』」：这是旧实现语境下的否决理由，不是行为描述。它说的机制与函数体注释矛盾（函数体说 fill/foreground 才是反色对、会与面板底色相反），按 `.sp-page` 的 `color: label-primary; background: bg-base` 也推不出「深底深字」；但 dsw 变量定义在外部包，查不到两主题下的实际取值，无法确证。按「拿不准就保留」留下；建议在 DSH DevTools 里核 `--dsw-alias-label-primary` / `--dsw-alias-bg-base` 在深浅主题的值，若确认机制不成立就连这 3 行一起删。
2. index.js:174-175「与上面的 init 表刻意分开——init 只建核心，不再按勾选装宿主」：句子为真（两张表确实刻意分开），但删掉 #9 的括注后，「init 表」这个叫法没有出处了（上面那张表现在只叫「可在项目级装配的宿主安装器」）。要改属改写，超出只删不改，未动。
3. index.js:178「dsh 只有 global 且 allowDir=false（传 --dir 直接 usagef）」：说的是 dsh 安装器的属性，`npm/cli/lib/installer-core.mjs:1097` 证实 `adapter.allowDir === false` 时 `failUsage`，为真；但 dsh 不在 `HOSTS` 表里，这个例子悬空。清单只点了下一行，未动。
4. index.js:985「两条豁免：项目列表是『填 repo 之前』的首屏数据源，宿主管理只看全局」：「两条」指两类理由，不是两个路由（`REPO_FREE_ROUTES` 实际 15 条，还有初始化链、升级轮询、ui-state）。不够精确，不算假，未动。
5. index.js:913-915 括号段「拓扑兜底推导已删，10-19 两轮实录证伪…」：是变更历史（按 quality-guidelines 不该留在注释里），但句句属实，不是「与代码对不上」。本轮主题外，未动。
6. index.js:905「零提交分支也有确定父。（曾是 git config，共享键互覆事故后改文件。）」：删掉上一行「① 权威…」后它成了无主语的开头，靠下一行 `const bases = await readBases(repo)` 补足主语；内容为真（`writeBase` 在创建 worktree 时写入，与有没有提交无关），保留。
