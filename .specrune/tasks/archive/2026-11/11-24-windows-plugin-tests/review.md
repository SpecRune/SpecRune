# 11-24-windows-plugin-tests 审查 · Round 1

**结论：绿候选（Candidate: green）** —— 改动面干净、断言没有被放宽、9 处改动逐处验证过「去掉就红」、Linux 上语义不变；没有 blocker / major，只有 1 条 nit（规范小节标题没覆盖新增的第二类坑，已记理由 deferred）。第 5 条验收（PR 的 CI 通过并合入 master）此刻无法验证，待主会话。

审查方式：只读代码与规范 + 实跑测试 + 对工作区做变异验证（全部按字节还原并核对 SHA-256）+ WSL2 上的 Linux 对照。除本文件外没有写任何仓库文件。

## Round 1

- Diff: `git diff master`（改动未提交，基线 master `23789e09`），7 个文件，+45 / −7
  - `plugins/claude/test/install.test.mjs` 5 / 0
  - `plugins/codex/test/install.test.mjs` 5 / 0
  - `plugins/dsh/test/install.test.mjs` 6 / 1
  - `plugins/dsh/test/package.test.mjs` 5 / 2
  - `plugins/opencode/test/install.test.mjs` 6 / 2
  - `plugins/pi/test/install.test.mjs` 6 / 2
  - `.specrune/spec/backend/testing-guidelines.md` 12 / 0
- Reviewer: specrune-check（fresh 子代理，第 1 轮）
- Candidate: green
- Verdict: green（主会话确认 Round 1 候选：无 blocker/major，R1-F1 当时为 deferred。确认之后主会话改判 R1-F1 现在就修，事件记在该 finding 下；最终结论以 Round 2 为准。）
- New: R1-F1（nit，deferred）
- Verified: 无（首轮，没有既往 finding）
- Notes: 本轮只写了本文件；代码、规范、任务工件都没动。主会话的两份门禁日志我读过，行结构与我的重跑一致。

## 验收标准逐条核对表

| # | 验收标准（`.specrune/tasks/11-24-windows-plugin-tests/prd.md:62-69`） | 判定 | 证据 |
|---|---|---|---|
| ① | 默认 PATHEXT 的 Windows 上 `task pr` 退出 0 并走到 build；六个套件 fail 0，用例数不减 | 已验证 | 我在当前工作区重跑 `task pr`（PATHEXT 为机器默认的 `.COM;.EXE;.BAT;.CMD;.VBS;…`），退出 0，日志以 `[build] … -o ../bin/specrune.exe ./cmd/specrune` 收尾（`:498`），没有 `task: Failed`。opencode 36/36、pi 43/43、dsh 93（90 过 / 0 败 / 3 跳过）、dsh-panel 57/57、claude 43/43、codex 48/48。3 个跳过都在没改动的 `plugins/dsh/test/goal-host-contract.test.mjs`（`:103` 本机没有 DSH 的 app.asar；`:810` 与 `:942` 的提示是「bin/specrune 未构建，跳过…」），master 上就有。用例数与断言数见问题 2 |
| ② | 小写 PATHEXT 的 Windows 上同一条 `task pr` 同样退出 0 | 已验证 | 我在当前工作区重跑 `task pr`（`$env:PATHEXT = '.com;.exe;.bat;.cmd'`，跑完回显的值一致），退出 0，日志同样以 `[build] … ./cmd/specrune` 收尾（`:498`）。lint `0 issues.`、规范闸门 `ok specrune/internal/specrune 0.531s`、`go test ./...` 全 ok、npm:test 102（101 过 / 1 跳过）；plugins:test 六套件与①逐项相同：opencode 36/36、pi 43/43、dsh 93（90 过 / 0 败 / 3 跳过）、dsh-panel 57/57、claude 43/43、codex 48/48。主会话 18:09 的那份小写日志我也读过，行结构一致。 |
| ③ | `git diff --stat master..HEAD` 只有 6 个测试文件与 `.specrune/spec/backend/testing-guidelines.md` | 已验证（以工作区代替，提交后请主会话按字面复核） | 改动还没提交，`master..HEAD` 此刻是空的。等价检查：`git diff --stat master` 就是上面 7 个文件；`git status --short --untracked-files=all` 只有这 7 行 ` M` 加任务目录里的 4 个未跟踪文件（`check.jsonl`、`implement.jsonl`、`prd.md`、`task.json`；这是本文件写入之前的状态），没有别的 |
| ④ | 去掉任一处固定后，对应用例在默认 PATHEXT 下翻红；探针改回绝对路径后 `plugins/dsh/test/package.test.mjs:150` 翻红 | 已验证 | 9 处变异逐处翻红，合计 16 个用例，与 prd 的失败面一一对应，见问题 6 |
| ⑤ | PR 的 CI（ubuntu，`task pr`）通过并合入 master | 待主会话 | 此刻无法验证。旁证：Linux 上 master 与工作区的 2×2 对照完全相同，见问题 5 |

## Findings

### R1-F1 [nit] 「Windows 夹具」小节的标题没有覆盖新增的第二类坑

- severity: nit
- status: deferred
- 位置：`.specrune/spec/backend/testing-guidelines.md:260`（标题）、`:293-295`（新增段）
- 追溯：prd R6（把两类坑补进「Windows 夹具」一节）与 `check.jsonl` 的 testing-guidelines 项
- 证据：标题是「Windows 夹具：权限、链接与假命令」。新增的两段里，PATHEXT 那段（`:287-291`）还算「假命令」；动态 `import()` 必须经 `pathToFileURL` 那段（`:293-295`）讲的是 Windows 路径怎么变成地址，跟权限、链接、假命令都不相干。按标题找这一类坑的人找不到它。
- 为什么现在不改：prd R6 指定放进这一节，没有要求改标题；本轮 reviewer 不改规范。
- 处置（二选一，由主会话定）：把标题补成能覆盖两类，例如「Windows 夹具：权限、链接、假命令与路径形态」；或者把 `:293-295` 提成同级的 `###` 小节。两种做法都不碰锚点 `{#windows-fixture-forms}`，全 `.specrune/spec` 只有 `:260` 一处用到它。
- 事件（主会话，Round 1 确认之后）：status: reopened（视为 open）。理由：这条出在本任务自己新增的内容上，改的又是本次已经在改的同一页，推迟没有收益。处置取上面第二种：把动态 `import()` 那段提成紧随「Windows 夹具」之后的同级 `###` 小节，原标题与锚点 `{#windows-fixture-forms}` 不动（本页其余 `###` 都是一条规则一个标题）。按 phase2-review 的 R4 交 implement 子代理修，修完由 Round 2 的 fresh check 验证。
- 另一条观察的处置（主会话）：问题 7 里「`:290` 的措辞与范本条数」不记 finding，维持原文——正文说的是「给出与垫片同名的那一条」，没有说只给一条，范本就在同一句的括号里。
- 修复记录（implement 子代理，Round 1 确认之后）：status: fixed（待 Round 2 的 fresh check 验证）。改了哪一行：`.specrune/spec/backend/testing-guidelines.md` 在原 :292 空行之后、动态 `import()` 段正上方新增 2 行——:293 标题、:294 空行；新标题原文 `### 对绝对路径做动态 import()：Windows 上必须经 pathToFileURL`（逐字，无锚点）。其余字节未动：:260 原标题与锚点 `{#windows-fixture-forms}`、PATHEXT 段（:287-291）、动态 `import()` 段正文（现 :295-297）、`---`（:299）与 `## 校验与错误矩阵 {#validation-error-matrix}`（现 :301）。验证数字：`git diff --numstat master -- .specrune/spec/backend/testing-guidelines.md` = `14 0`（派发写的是 `13 0`，但括号里的口径是「原 12 行新增 + 这 2 行」，即 14；实测新增 14、删除 0，标题行本身占 76 字节，与文件增量 20573 − 20497 = 76 吻合）；文件 20573 字节（< 24576），SHA-256 前 12 位 `6D0ADDCC2668`，CRLF 0 个、无 BOM、标题无行尾空白、标题全文只出现 1 次；`go run ./cmd/specrune specs --check`（只读，未加 `--fix`；按 quality-guidelines 用当前代码的 `go run`，没用发版产物）exit 0，输出「规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。文档示例 79 条」「spec 体积：53 文件 / 699.3 KB / 10494 行」；`core/` 下 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` → `ok specrune/internal/specrune 0.496s`，exit 0（跑前已剥离 `SPECRUNE_REPO`）；其余 6 个改动文件的字节数 / SHA-256 前 12 位与派发给的值逐一相同（claude install 45508 / 3C14652AAF4B、codex install 45249 / 6E278885393A、dsh install 71749 / DE7CD4780A46、dsh package 16317 / 7388C23BB93C、opencode install 37535 / 2D0A0E68DD3F、pi install 42925 / 346B04D8AF47）；`git status --short` 仍是 7 行 ` M` 加 `?? .specrune/tasks/11-24-windows-plugin-tests/`。未做：提交、push、`task pr` / `task build`、变异验证、WSL 对照。
- 事件（Round 2 fresh check）：status: verified。证据：(1) `.specrune/spec/backend/testing-guidelines.md:293` 与要求的标题逐码点相同——`### 对绝对路径做动态 import()：Windows 上必须经 pathToFileURL`（48 字符 / 74 UTF-8 字节，全文只出现 1 次），:294 是空行，:295-297 的动态 `import()` 正文未变；位置在 PATHEXT 段（:287-291）之后、`---`（:299）与 `## 校验与错误矩阵 {#validation-error-matrix}`（:301）之前；:260 的原标题与锚点 `{#windows-fixture-forms}` 未动。处置就是上面 reopen 事件里选的第二种（提成紧随「Windows 夹具」之后的同级 `###`）；新标题无锚点，与本页同级的 :242、:254 形态一致；prd R6 改写后的要求（PATHEXT 一类留在「Windows 夹具」，动态 `import()` 一类提成紧随其后的同级小节，两条判据都在校验矩阵 :311-312）逐项对得上。(2) 相对 Round 1 审查过的那一版（仓库外副本，20497 字节 / `075C0028EA1C`）：`git diff --no-index --numstat` = `2 0`，唯一 hunk `@@ -290,6 +290,8 @@`，新增的正是 :293 与 :294 两行；现文件 20573 字节 / `6D0ADDCC2668`，纯 LF、无 BOM、无行尾空白（`git diff --check master` 退出 0），小于 24576 字节的上限。(3) 闸门复跑：`core/` 下 `go run ./cmd/specrune specs --check`（只读，未加 `--fix`）exit 0；`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` ok（13 个顶层测试加 3 个子测试全 PASS）。(4) 其余 6 个测试文件的字节数 / SHA-256 前 12 位与 Round 1 收尾表逐一相同。按本轮口径终态 verified，本轮没有新 finding。附注（不改上面的原文）：上一行「标题行本身占 76 字节」措辞偏松——标题 74 字节，加自身换行、再加空行的换行才是 76，数字对。

## 十个问题

### 1. 改动面 —— 成立

- `git diff --name-only master -- npm core Taskfile.yml 'plugins/*/src' 'plugins/*/bin' 'plugins/*/lib' 'plugins/dsh/locate.js' 'plugins/*/plugin.js'` 输出为空：产品代码一行没动。
- `git status --short --untracked-files=all`：7 行 ` M` 加任务目录的 4 个未跟踪文件（本文件写入之前；写入后只多出本文件这一个），仓库别处没有新增文件。

### 2. 删掉的 7 行 —— 全部是等价替换，没有删用例、加 skip 或放宽断言

| 删掉的行（master） | 换成的行（改后） | 变化 |
|---|---|---|
| `plugins/opencode/test/install.test.mjs:74`、`:124`；`plugins/pi/test/install.test.mjs:77`、`:126` | 同一文件 `:77`、`:128`；`:81`、`:132` | `const env = { ...process.env, HOME: home, USERPROFILE: home, ...opts.env };` 中间插入 `PATHEXT: FIXTURE_PATHEXT,`，其余逐字不变 |
| `plugins/dsh/test/install.test.mjs:169` | `:173` | `const env = { ...process.env, HOME: DEFAULT_HOME, USERPROFILE: DEFAULT_HOME };` 末尾加 `, PATHEXT: FIXTURE_PATHEXT` |
| `plugins/dsh/test/package.test.mjs:8` | `:8` | `import { fileURLToPath } from "node:url";` 的花括号里加 `pathToFileURL` |
| `plugins/dsh/test/package.test.mjs:167` | `:170` | `JSON.stringify(join(neutral, "locate.js"))` 换成 `JSON.stringify(pathToFileURL(join(neutral, "locate.js")).href)`，模板串其余部分不变 |

- `git diff -U0 master -- plugins` 的全部增删行里没有 `assert` 行，也没有 `test(` 行。
- `git grep -c "^test("`，master 对工作区：claude install 41/41、codex install 45/45、dsh install 54/54、dsh package 12/12、opencode install 34/34、pi install 41/41。
- `git grep -c "assert\."`，master 对工作区（顺序同上）：231/231、250/250、330/330、64/64、174/174、203/203。
- 六个文件里 `skip|only|todo` 的命中只有夹具字段（`skipped: []` 这类）和 `plugins/dsh/test/package.test.mjs:254` 的一句注释，没有 `.skip(`、`{ skip:`、`only`、`todo`。
- `git diff --check master` 退出 0。

### 3. 固定点的位置与暂时性死区 —— 成立

| 固定点 | 形态 | 自传 env 能否覆盖 |
|---|---|---|
| `plugins/opencode/test/install.test.mjs:77`（`run()`）、`:128`（`installFrom()`）；`plugins/pi/test/install.test.mjs:81`、`:132` | `{ ...process.env, HOME: home, USERPROFILE: home, PATHEXT: FIXTURE_PATHEXT, ...opts.env }` | 能，`...opts.env` 在后 |
| `plugins/codex/test/install.test.mjs:123`；`plugins/claude/test/install.test.mjs:117`（都在 `run()` 的多行字面量里） | `{ ...process.env, SPECRUNE_BIN: "", HOME: home, USERPROFILE: home, PATHEXT: FIXTURE_PATHEXT, ...opts.env }` | 能 |
| `plugins/dsh/test/install.test.mjs:173`（`run()`） | `{ ...process.env, HOME: DEFAULT_HOME, USERPROFILE: DEFAULT_HOME, PATHEXT: FIXTURE_PATHEXT }`，随后 `:179` 是 `Object.assign(env, opts.env ?? {})` | 能 |
| `plugins/dsh/test/install.test.mjs:838`（直接跑 `install`） | `{ ...process.env, PATH: …, SPECRUNE_FAKE_PNPM_LOG: …, SPECRUNE_BIN: "", PATHEXT: FIXTURE_PATHEXT }` | 这一处没有自传 env |

- 8 处都在 `...process.env` 之后。常量定义在 `plugins/opencode/test/install.test.mjs:57`、`plugins/pi/test/install.test.mjs:63`、`plugins/codex/test/install.test.mjs:96`、`plugins/dsh/test/install.test.mjs:87`、`plugins/claude/test/install.test.mjs:179`。
- 没有用例自传 PATHEXT，也没有人改 `process.env.PATHEXT`：`plugins/` 下 `PATHEXT` 的命中只有 5 处常量定义、每个常量上方的注释（各 2 行）、8 处固定点、两处原有注释（`plugins/dsh/test/install.test.mjs:107`、`plugins/dsh/test/package.test.mjs:197`）和产品代码 `plugins/dsh/src/install.mjs:522`。
- 暂时性死区：claude 的 `run()` 定义在 `:109`，常量在 `:179`，第一个顶层 `test(` 在 `:212`；`:80` 到 `:179` 之间的顶层语句只有 `copyPackage`、`provideInstallerCore`、`tempDir`、`fakeSkillsCli` 的调用和函数声明，没有调用 `run()`。另外四个文件的常量都在第一个 `test(` 之前。实测佐证：五个文件在三种 PATHEXT 下全绿，定义前取值会抛 `ReferenceError`，整个文件都会红。

### 4. 启动安装器的位置 —— 13 处，8 处已固定，5 处确实不依赖路径大小写

五个文件只用 `spawnSync`，没有 `execSync`、`execFileSync`、`execFile`、`fork`、`spawn`。

| 文件 | 位置 | 结论 |
|---|---|---|
| `plugins/opencode/test/install.test.mjs` | `:79`（`run()` 内）、`:130`（`installFrom()` 内） | 已固定 |
| | `:857`（直接跑 `status`） | 不依赖大小写 |
| `plugins/pi/test/install.test.mjs` | `:83`、`:134` | 已固定 |
| | `:990` | 不依赖大小写 |
| `plugins/codex/test/install.test.mjs` | `:127` | 已固定 |
| | `:1074` | 不依赖大小写 |
| `plugins/claude/test/install.test.mjs` | `:121` | 已固定 |
| | `:1081` | 不依赖大小写 |
| `plugins/dsh/test/install.test.mjs` | `:182`、`:823` | 已固定 |
| | `:1340` | 不依赖大小写 |

5 处直接跑 `status` 的都是同一个用例「包内缺 installer-core 时提示重装插件，而不是抛裸模块错误」。读到断言为止：env 是 `{ ...process.env, HOME: root, USERPROFILE: root, SPECRUNE_BIN: "" }`，断言 `res.status === 1`，stderr 匹配 `/插件包不完整/`、`/请重新安装本插件/`。夹具是 `copyPackage` 之后不补 `lib/installer-core.mjs`。被测路径上，`src/install.mjs` 顶层的 `const core = await loadInstallerCore();`（`plugins/dsh/src/install.mjs:58`，另外四个插件同构）在 `main()` 之前就抛了，`findCommandOnPath` 不会被调用，断言里也没有路径。prd 的「不动」成立。

### 5. 非 Windows 语义不变（prd R4）—— 成立

- 被测代码里读 PATHEXT 的只有两处，都带 win32 判断：`npm/cli/lib/installer-core.mjs:989`（`findCommandOnPath`）和 `plugins/dsh/src/install.mjs:522`（`findOnPath`）。两处都是三元表达式，非 win32 一侧恒为 `[""]`，根本不读 PATHEXT。所以「设了但匹配不到」和「没设」在 POSIX 上是同一条分支，不是碰巧等价。全仓其余命中都是注释，Go 代码没有命中。
- 夹具只是在传给安装器的 env 里多放一个键，POSIX 上是子进程多一个没人读的变量。
- `pathToFileURL`：Linux 上 `pathToFileURL("/tmp/sr-posix/probe/locate.js").href` 是 `file:///tmp/sr-posix/probe/locate.js`；`import(abs)` 与 `import(href)` 解析到同一个地址，拿到的是同一个模块实例。
- 2×2 对照（WSL2 Arch，Linux 6.18.58.1，node v26.13.1，Linux 原生 `/tmp`；master 来自 `git archive master plugins npm`，工作区来自 `cp -r`，6 个文件的 SHA-256 与 Windows 基线一致）。每格是 tests / pass / fail / skipped：

| 文件 | master · 未设 | master · 设 | 工作区 · 未设 | 工作区 · 设 |
|---|---|---|---|---|
| `plugins/opencode/test/install.test.mjs` | 34/34/0/0 | 34/34/0/0 | 34/34/0/0 | 34/34/0/0 |
| `plugins/pi/test/install.test.mjs` | 41/41/0/0 | 41/41/0/0 | 41/41/0/0 | 41/41/0/0 |
| `plugins/codex/test/install.test.mjs` | 45/45/0/0 | 45/45/0/0 | 45/45/0/0 | 45/45/0/0 |
| `plugins/claude/test/install.test.mjs` | 41/41/0/0 | 41/41/0/0 | 41/41/0/0 | 41/41/0/0 |
| `plugins/dsh/test/install.test.mjs` | 54/54/0/0 | 54/54/0/0 | 54/54/0/0 | 54/54/0/0 |
| `plugins/dsh/test/package.test.mjs` | 12/12/0/0 | 12/12/0/0 | 12/12/0/0 | 12/12/0/0 |

「设」的值是 `.COM;.EXE;.BAT;.cmd`。24 次运行全部退出 0。这是 WSL2 上的 Linux，不是 GitHub 的 ubuntu runner，两者同为 Linux x86_64，结论应当一致；第 5 条验收仍以 CI 为准。

### 6. 变异验证 —— 9 处，逐处翻红

全部在当前工作区、默认 PATHEXT 下做的，每处做完立刻按字节写回。

| 变异 | 位置 | 改法 | 该文件 tests / pass / fail | 翻红的用例 |
|---|---|---|---|---|
| M1 | `plugins/opencode/test/install.test.mjs:77` | 去掉 `PATHEXT: FIXTURE_PATHEXT,` | 34 / 32 / 2 | `:242`「全新 global 安装：落插件、代理、命令与状态文件」、`:566`「install 默认保留改过的文件，--force 才覆盖」 |
| M2 | `plugins/opencode/test/install.test.mjs:128` | 同上 | 34 / 32 / 2 | `:408`、`:440` 两条「依赖树里的平台包不再被采用…」 |
| M3 | `plugins/pi/test/install.test.mjs:81` | 同上 | 41 / 39 / 2 | 「全新 global 安装…」「install 默认保留改过的文件…」 |
| M4 | `plugins/pi/test/install.test.mjs:132` | 同上 | 41 / 39 / 2 | 两条「依赖树里的平台包不再被采用…」 |
| M5 | `plugins/codex/test/install.test.mjs:123` | 去掉那一行 | 45 / 42 / 3 | 「全新项目安装…」「SPECRUNE_BIN 指向不存在的文件…」「重装时换了另一份 CLI…」 |
| M6 | `plugins/claude/test/install.test.mjs:117` | 去掉那一行 | 41 / 39 / 2 | 「全新 global 安装…」「依赖树里的平台包不再被采用…」 |
| M7 | `plugins/dsh/test/install.test.mjs:173` | 去掉 `, PATHEXT: FIXTURE_PATHEXT` | 54 / 53 / 1 | 「SPECRUNE_BIN 指向读不到的文件：告警回显并退到 PATH 上的 CLI」 |
| M8 | `plugins/dsh/test/install.test.mjs:838` | 去掉那一行 | 54 / 53 / 1 | 「依赖树里的平台包不再被采用：一律用整机上的共享 CLI」 |
| M9 | `plugins/dsh/test/package.test.mjs:170` | `pathToFileURL(join(…)).href` 改回 `join(…)` | 12 / 11 / 1 | `:150`「locate.js 的状态档：只认存在的文件，其余落下一档」 |

- 翻红的用例合计 2+2+2+2+3+2+1+1+1 = 16 个，互不重叠，正好是 prd 说的改前 16 个失败（opencode 4、pi 4、codex 3、dsh install 2、claude 2、dsh package 1）。每一处单独不可省，也没有哪一处被别处掩盖。
- 15 个路径类失败都红在断言上：actual 是 `…\fake-cli\specrune.CMD`，expected 是 `…\fake-cli\specrune.cmd`；M2、M4 是 `assert.ok`，actual false、expected true。M9 红在 `assert.equal(probe.status, 0, probe.stderr)`，stderr 是 `ERR_UNSUPPORTED_ESM_URL_SCHEME … Received protocol 'c:'`。

### 7. 规范改动 —— 与代码事实一致；1 条 nit

- 与代码事实逐项对得上：`findCommandOnPath` 在 `npm/cli/lib/installer-core.mjs:982`，拼接是 `join(dir, name + ext)`，读 PATHEXT 的是 `:989`；`specrune.CMD` 就是 M1、M3、M5、M6、M7、M8 的 actual 值；`ERR_UNSUPPORTED_ESM_URL_SCHEME` 与协议 `c:` 是 M9 的 stderr 原文；两个范本（`plugins/opencode/test/install.test.mjs:57` 的 `FIXTURE_PATHEXT`、`plugins/dsh/test/package.test.mjs:165-174` 的 locate 探针）都在。「探针没有测试文件的绑定」也成立：探针是 `node --input-type=module -e` 跑一段代码串，里面只有内建的 `import()`。
- 查重：`PATHEXT|pathToFileURL|file://|ERR_UNSUPPORTED_ESM` 和 `import\(|动态导入|动态 import|URL\(` 在整个 `.specrune/spec` 里只命中新增的 `:287`、`:288`、`:291`、`:293`、`:294`、`:309`、`:310`，没有换一种说法的重复。
- 标题与锚点：`:260` 的 `{#windows-fixture-forms}` 和 `:299` 的 `{#validation-error-matrix}` 都在。前者全 spec 只有这一处；后者是各规范文件各自一个的同名锚，本文件只有 `:299` 一处。
- 矩阵：表头是 `| 条件 | 结果 | 谁发现 |`，`:309`、`:310` 都是三列。
- 体量：20497 字节，小于 24576（上限来自 `core/internal/specrune/config.go:18` 的 `DefaultContextInjectionMaxFileBytes`）。
- 规范闸门：core 目录 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 通过（单跑 16 个全过；`task pr` 里同一条是 `ok specrune/internal/specrune 0.699s`）。
- 口吻与密度：两段都是「现象 → 机制 → 钉法（范本）」，与 `:262-285` 原有四段同构，同样约 100 列硬换行、同样用「——」和「（范本 …）」。
- 一处观察，没有记 finding：`:290` 写「给出与垫片同名的那一条」，范本给的却是四条（`.COM;.EXE;.BAT;.cmd`）。我在仓库外的副本上把五个文件的常量改成只剩 `".cmd"` 一条，opencode 36/36、pi 43/43、claude 43/43、codex 48/48，dsh 的 install 与 package 也全过。按字面只给一条在这些夹具里够用，正文没有说错。（dsh 套件在副本里有 1 个失败「H. 评审轮上限与 specrune-review 技能一致」，是副本里没有 `.agents/` 目录造成的 `ENOENT`，跟 PATHEXT 无关。）

### 8. 注释 —— 只解释「为什么」；`plugins/dsh/test/package.test.mjs:162-164` 值得留

- 五个 install.test.mjs 常量上方的三行讲的是机制（条目原样拼接加 NTFS 不分大小写，回显就成了 `specrune.CMD`）和为什么要钉（夹具与断言都按小写写），没有复述代码。按 `.specrune/spec/backend/quality-guidelines.md:210-221` 的判据「删掉这行注释，读者会不会做出错误改动」：会，最可能的两种错误改动（把固定删掉、把值改成别的形态）正好被这段话挡住。符合 prd R5。
- `plugins/dsh/test/package.test.mjs:162-164` 两句话：第一句解释为什么必须经 `pathToFileURL`，第二句解释为什么地址在测试进程里算而不是在探针里算（探针没有本文件的绑定）。对应两种错误改动：改回 `join(...)`、把转换挪进代码串。值得留。
- 同一段三行注释在五个文件里各有一份：五个测试文件各自独立、各自定义 `DEFAULT_CLI` 等常量，这是既有做法。

### 9. 提交就绪 —— 干净

- 仓库根 `task lint`：`go fix -diff ./...` 无输出，`golangci-lint run ./...` 输出 `0 issues.`，退出 0。
- core 目录：`gofmt -l .` 无输出，`go vet ./...` 无输出。
- 这次改动不涉及 Go，前三项不受影响；JS 侧仓库没有 lint 任务，靠 `node --test` 全绿和 `git diff --check` 退出 0。
- 完整 `task pr`（默认 PATHEXT）我在当前工作区重跑，退出 0：lint → 规范闸门 → `go test ./...`（`internal/cli` 377.543s、`internal/specrune` 141.991s，其余 cached）→ npm:test 102（101 过 / 1 跳过）→ plugins:test 六套件 → build。

### 10. 验收标准

见上面的核对表。

## 工作区恢复证据

- 变异前 7 个文件的大小与 SHA-256 前 12 位，与派发提示逐项一致（开工时先复核过）。
- 每处变异的做法：读原始字节 → 按行定位，并断言目标子串在该行恰好出现 1 次 → 只改那一行 → 跑测试 → `finally` 里写回原字节 → 重读比对 SHA-256 与长度，不一致就抛 `RESTORE FAILED`。9 次都是 restored=True。
- 字节数轨迹：opencode 37535→37509→37535；pi 42925→42899→42925；codex 45249→45219→45249；claude 45508→45478→45508；dsh install 71749→71723→71749（`:173`）和 71749→71715→71749（`:838`）；dsh package 16317→16297→16317。
- 收尾核对（所有检查与门禁重跑都结束之后、写本文件之前取的）：

| 文件 | 大小（字节） | SHA-256 前 12 位 | 与派发时的基线 |
|---|---|---|---|
| `.specrune/spec/backend/testing-guidelines.md` | 20497 | `075C0028EA1C` | 一致 |
| `plugins/claude/test/install.test.mjs` | 45508 | `3C14652AAF4B` | 一致 |
| `plugins/codex/test/install.test.mjs` | 45249 | `6E278885393A` | 一致 |
| `plugins/dsh/test/install.test.mjs` | 71749 | `DE7CD4780A46` | 一致 |
| `plugins/dsh/test/package.test.mjs` | 16317 | `7388C23BB93C` | 一致 |
| `plugins/opencode/test/install.test.mjs` | 37535 | `2D0A0E68DD3F` | 一致 |
| `plugins/pi/test/install.test.mjs` | 42925 | `346B04D8AF47` | 一致 |

`git diff --numstat master`（增 / 删）：testing-guidelines 12 / 0、claude install 5 / 0、codex install 5 / 0、dsh install 6 / 1、dsh package 5 / 2、opencode install 6 / 2、pi install 6 / 2。`git diff --shortstat master` 是 `7 files changed, 45 insertions(+), 7 deletions(-)`。`git diff --check master` 退出 0。

`git status --short` 恰好是 7 行 ` M` 加一行 `?? .specrune/tasks/11-24-windows-plugin-tests/`，没有别的条目；HEAD 与 master 都是 `23789e09aaf0`；7 个文件仍是 `i/lf w/lf`。本文件写进任务目录之后我又核对了一次，结果相同。

## 日志（都在仓库外）

目录 `C:\Users\jiasui\AppData\Local\Temp\opencode\specrune-win-plugin-tests\`：

- `out\review-gate-pr-default.log`、`out\review-gate-pr-lower.log`：我重跑的两份 `task pr`。用 `*>` 重定向采集，中文是乱码，数字行和退出码不受影响。
- `out\review-<default|lower|comexe>-<suite>.log`：三种机器 PATHEXT 下的五套件（默认、全小写、只有 `.COM;.EXE`），全部 exit 0，数字与门禁一致。
- `out\review-mut-<Tag>.log`：9 处变异，Tag 是 `M1-opencode-run` 到 `M9-dsh-locate-probe`。
- WSL 的 `/tmp/sr-posix/out/`：Linux 2×2 对照。
- 副本实验：`copy-single\out-<suite>.log`。

Candidate: green

## Round 2

- Diff: `git diff master`（改动未提交，基线 master `23789e09`），7 个文件，+47 / −7
  - `.specrune/spec/backend/testing-guidelines.md` 14 / 0
  - `plugins/claude/test/install.test.mjs` 5 / 0
  - `plugins/codex/test/install.test.mjs` 5 / 0
  - `plugins/dsh/test/install.test.mjs` 6 / 1
  - `plugins/dsh/test/package.test.mjs` 5 / 2
  - `plugins/opencode/test/install.test.mjs` 6 / 2
  - `plugins/pi/test/install.test.mjs` 6 / 2
- Reviewer: specrune-check（fresh 子代理，第 2 轮）
- Candidate: green
- Verdict: green（主会话确认 Round 2 候选：R1-F1 已由 fresh check 验证为 verified，没有新 finding；两轮都是 fresh check，R1-F1 是唯一一条 finding，已处终态。另记最终内容上的完整门禁：主会话在 19:56–20:13 以机器默认 PATHEXT 对当时的工作区跑 `task pr`，退出 0，耗时 1054 秒，日志 501 行、11 条步骤行齐全，npm:test 102（101 过 / 1 跳过）、opencode 36/36、pi 43/43、dsh 93（90 过 / 0 败 / 3 跳过）、dsh-panel 57/57、claude 43/43、codex 48/48；7 个改动文件在门禁结束后复核，与本轮收尾哈希表逐项相同。日志在仓库外 `C:/Users/jiasui/AppData/Local/Temp/opencode/specrune-gate-pr-final.log`。）
- New: 无
- Verified: R1-F1（nit）→ verified
- Notes: 本轮是 fresh check，只审 Round 1 之后的增量：规范页多出的 2 行（:293 标题、:294 空行）、prd R6 的改写、本文件里的账本事件。带过来的 finding R1-F1 已按当前 diff 验证；一致性、提交就绪的静态检查、规范闸门都重跑了。Round 1 的重活（两种 PATHEXT 下的 `task pr`、9 处变异、WSL2 上的 Linux 对照）没有重做——主会话此刻在后台跑 `task pr`，本轮不碰 `task pr` / `task build`；它们的结论只在「输入没变」的前提下沿用，前提逐项核过（见核对表）。除本文件外没有写任何仓库文件；代码、规范、任务工件都没动。

本轮口径：新 finding 只在增量里找，每条都要能追溯到 prd 的验收标准、`check.jsonl` 里的规范或审查清单。结果是没有新的 blocker / major，也没有新的 nit。

## Round 2 验收标准逐条核对表

| # | 验收标准（`.specrune/tasks/11-24-windows-plugin-tests/prd.md:63-70`） | 判定 | 证据 |
|---|---|---|---|
| ① | 默认 PATHEXT 的 Windows 上 `task pr` 退出 0 并走到 build；六个套件 fail 0，用例数不减 | 已验证（沿用 Round 1 的实跑，本轮确认输入未变） | 本轮没有重跑 `task pr`（主会话在后台跑，避免抢 `bin/specrune.exe`）。沿用的前提逐项核过：六个测试文件的字节数 / SHA-256 前 12 位与 Round 1 收尾表逐一相同（见下面的哈希表）；产品代码相对 master 零改动；工作区除这 7 个文件和任务目录外没有别的改动或未跟踪文件；本机 PATHEXT 仍是机器默认（`.COM;.EXE;.BAT;.CMD;.VBS;…`）。相对 Round 1 唯一的内容差异是规范页多了一个 `###` 标题和一个空行，它不是任何测试的输入（理由见「检查证据」第 2 节）。Round 1 的数字：退出 0、日志以 `[build]` 收尾；opencode 36/36、pi 43/43、dsh 93（90 过 / 0 败 / 3 跳过）、dsh-panel 57/57、claude 43/43、codex 48/48 |
| ② | 小写 PATHEXT 的 Windows 上同一条 `task pr` 同样退出 0 | 已验证（沿用 Round 1 的实跑，本轮确认输入未变） | 前提同①。Round 1 的数字：退出 0，六套件与①逐项相同 |
| ③ | `git diff --stat master..HEAD` 只有 6 个测试文件与 `.specrune/spec/backend/testing-guidelines.md` | 待主会话提交后按字面复核 | 改动还没提交，`master..HEAD` 此刻是空的。等价检查：`git diff --numstat master` 就是上面 7 个文件（+47 / −7）；`git status --short --untracked-files=all` 只有这 7 行 ` M` 加任务目录里的 5 个未跟踪文件（`check.jsonl`、`implement.jsonl`、`prd.md`、`review.md`、`task.json`），没有别的 |
| ④ | 去掉任一处固定后，对应用例在默认 PATHEXT 下翻红；探针改回绝对路径后 `plugins/dsh/test/package.test.mjs:150` 翻红 | 已验证（沿用 Round 1 的 9 处变异，本轮确认输入未变） | 9 处变异都落在六个测试文件里，这六个文件与 Round 1 做变异时逐字节相同；被测的产品代码相对 master 零改动；规范页不参与（同①）。Round 1 的数字：9 处逐处翻红，合计 16 个用例，与 prd 的失败面一一对应（opencode 4、pi 4、codex 3、dsh install 2、claude 2、dsh package 1） |
| ⑤ | PR 的 CI（ubuntu，`task pr`）通过并合入 master | 待主会话 | 此刻无法验证。旁证不变：Round 1 的 Linux 2×2 对照 24 次全 0 |

## Round 2 检查证据

### 1. 带过来的 finding：R1-F1

| 检查 | 结果 |
|---|---|
| :293 标题逐字 | `### 对绝对路径做动态 import()：Windows 上必须经 pathToFileURL`，48 字符 / 74 UTF-8 字节，与要求逐码点相同；全文只出现 1 次 |
| :294 | 空行 |
| :295-297 | 动态 `import()` 正文未变（相对 Round 1 副本与相对 master 的差异都不在这一段） |
| 位置 | 在 PATHEXT 段（:287-291）之后、`---`（:299）与 `## 校验与错误矩阵 {#validation-error-matrix}`（:301）之前 |
| :260 | `### Windows 夹具：权限、链接与假命令 {#windows-fixture-forms}` 未动；锚点 `{#windows-fixture-forms}` 在全 `.specrune/spec` 只有这一处，没有别的页面引用它 |
| 相对 Round 1 审查过的版本 | `git diff --no-index --numstat -- <仓库外副本> .specrune/spec/backend/testing-guidelines.md` = `2 0`（退出码 1 属正常）；唯一 hunk `@@ -290,6 +290,8 @@`，新增的正是 :293、:294 |
| 相对 master | `14 0`：PATHEXT 段 :287-291、空行 :292、新标题 :293、空行 :294、动态 `import()` 段 :295-297、空行 :298、校验矩阵 :311-312；hunk 是 `@@ -286,0 +287,12 @@` 与 `@@ -298,0 +311,2 @@` |
| 字节形态 | 20573 字节（< 24576），312 行，纯 LF（CRLF 0、CR 0），无 BOM，严格 UTF-8 可解码，行尾空白 0 行，以单个 LF 结尾；`git ls-files --eol` 为 `i/lf w/lf`；`git diff --check master` 退出 0 |
| prd R6 | PATHEXT 一类留在「Windows 夹具」一节（:287-291）；动态 `import()` 一类提成紧随其后的同级 `###`（:293）；两条判据都在校验矩阵（:311、:312，三列齐全）。逐项对得上 |
| 小节形态 | 本页 `## 夹具与落盘形态 {#fixtures}` 下的 `###`：:242、:254 无锚点，:260 有锚点；新标题无锚点，与 :242、:254 一致。带「：」副标题的 `###` 先例：:53「测试隔离家目录：Windows 上必须同时设 `HOME` 与 `USERPROFILE`」、:69、:129、:260 |
| 标题与正文 | 自洽：正文先给规则（必须经 `pathToFileURL(...).href`），再给 Windows 上的原因（`C:\…` 被当成协议 `c:`，报 `ERR_UNSUPPORTED_ESM_URL_SCHEME`），标题就是对这两句的概括 |
| 与其它规范页重复 | 按 `pathToFileURL`、`PATHEXT`、`ERR_UNSUPPORTED_ESM`、`file://`、动态 import、`node -e`、`--input-type` 这些关键词在全 `.specrune/spec` 检索，只命中本页；`.specrune/spec/guides/index.md:19` 按文件收录本页，不逐小节列举，不需要跟着改 |

### 2. 规范页多一个标题，为什么不影响测试结论

- 插件与 npm：`git grep -n -I -E '\.specrune[/\\]spec|spec[/\\]backend' -- plugins npm` 的命中只有 skills / agents 的 markdown、产品注释（`plugins/*/src/install.mjs`）和面板的读文件接口（`plugins/dsh/panel/lib/index.js:1563-1570`）。`plugins/` 与 `npm/` 下没有任何测试或产品代码读取 `testing-guidelines.md` 的内容，`plugins:test` 的输入只有测试文件、被测代码和夹具。
- Go 测试：非门禁测试里提到 `testing-guidelines` 的只有 4 处注释（`core/internal/ui/env_test.go:62`、`core/internal/specrune/paths_case_test.go:13`、`core/internal/specrune/agents_consistency_test.go:409`、`core/internal/mem/time_test.go:307`）。读真实仓库树的其它测试读的是 `agent-plugin-contract.md`（`core/internal/specrune/protocol_test.go:23`）、`quality-guidelines.md`（`core/internal/specrune/workflow_consistency_test.go:486`）或夹具路径（`core/internal/specrune/undistributed_test.go:100`、`core/internal/specrune/host_runtime_matrix_test.go:35`），不读 `testing-guidelines.md`。读真实规范树的只有 `TestSpecCheckGate` 一族，本轮已带 `-count=1` 重跑并通过，会因规范页变大而变化的体积上限检查（`SpecFilesFitMaxFileBytes`）也在其中。
- 产品代码里解析规范标题的只有三处：`core/internal/specrune/appendix.go:21`（只切文件末段的 `## 附录`；本页没有附录标题，代码围栏里也没有标题）、`core/internal/specrune/spec.go:153-157` 与 `core/internal/specrune/speccheck.go:528`（识别 `## ` / `### ` / `#### `）。后两处由 `specs --check` 和规范闸门覆盖，都通过。
- 所以 Round 1 关于六个套件与 9 处变异的结论，在「六个测试文件逐字节相同、产品代码零改动」的前提下原样成立。

### 3. 一致性与任务工件

- prd：R6（`prd.md:58-59`）现在要求「PATHEXT 一类进「Windows 夹具」一节，动态 `import()` 一类提成紧随其后的同级小节；判据进校验矩阵」，与实际结果逐项对得上（见上表）。prd 相对 Round 1 时期的副本只动了这一处（`2 1`，`@@ -58 +58,2 @@`）：其余需求、验收标准、交付物都没受影响。`check.jsonl`、`implement.jsonl`、`task.json` 与副本逐字节相同。
- prd `:43` 的 Confirmed Facts 写「Windows 夹具」一节在 `:260-285`：那是 master 上的行号（master 上该页 19115 字节、298 行，`:287` 是 `---`），仍然成立。
- 观察（不记 finding，不改原文）：`implement.jsonl` 里 `testing-guidelines.md` 的 reason 写「写回同一节」，与 prd R6 的「同级小节」字面不完全一致；新标题没有锚点，与同级的 :242、:254 一致，也没有规范要求每个 `###` 都带锚点。

### 4. 命令与退出码（都是本轮实跑）

| 命令 | 目录 | 退出码 | 关键输出 |
|---|---|---|---|
| `git diff --check master` | 仓库根 | 0 | 无输出 |
| `task lint` | 仓库根 | 0 | `go fix -diff ./...`、`golangci-lint run ./...`、`0 issues.` |
| `gofmt -l .` | `core/` | 0 | 无输出 |
| `go vet ./...` | `core/` | 0 | 无输出 |
| `go run ./cmd/specrune specs --check`（只读，未加 `--fix`） | `core/` | 0 | 规格引用校验通过；文档示例 79 条；spec 体积 53 文件 / 699.3 KB / 10494 行 |
| `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` | `core/` | 0 | `ok specrune/internal/specrune 0.603s`；13 个顶层测试加 3 个子测试全 PASS |

这些检查是对着工作区跑的。要提交的内容就是工作区里这 7 个文件，Go 源码相对 master 零改动。quality-guidelines 要求建 PR 前的静态检查对着要推的那份提交绿、动手前 `git status --short` 干净，这一步留给主会话在提交之后确认。

### 5. 日志（都在仓库外）

`C:\Users\jiasui\AppData\Local\Temp\opencode\specrune-win-plugin-tests\out\` 下的 `r2-task-lint.log`、`r2-go-vet.log`、`r2-specs-check.log`、`r2-gate-test.log`。用 `*>` 重定向采集，按控制台编码落盘（不是 UTF-8），数字行和退出码不受影响。

### 6. 收尾哈希与工作区状态（所有检查都结束之后、写本节之前取的）

| 文件 | 大小（字节） | SHA-256 前 12 位 | 与 Round 1 收尾表 |
|---|---|---|---|
| `.specrune/spec/backend/testing-guidelines.md` | 20573 | `6D0ADDCC2668` | 不同（20497 / `075C0028EA1C`）：差的就是 R1-F1 修复的 2 行，与派发给的值一致 |
| `plugins/claude/test/install.test.mjs` | 45508 | `3C14652AAF4B` | 一致 |
| `plugins/codex/test/install.test.mjs` | 45249 | `6E278885393A` | 一致 |
| `plugins/dsh/test/install.test.mjs` | 71749 | `DE7CD4780A46` | 一致 |
| `plugins/dsh/test/package.test.mjs` | 16317 | `7388C23BB93C` | 一致 |
| `plugins/opencode/test/install.test.mjs` | 37535 | `2D0A0E68DD3F` | 一致 |
| `plugins/pi/test/install.test.mjs` | 42925 | `346B04D8AF47` | 一致 |

`git diff --numstat master`（增 / 删）：testing-guidelines 14 / 0、claude install 5 / 0、codex install 5 / 0、dsh install 6 / 1、dsh package 5 / 2、opencode install 6 / 2、pi install 6 / 2。`git diff --shortstat master` 是 `7 files changed, 47 insertions(+), 7 deletions(-)`。产品代码（`npm/`、`core/`、`Taskfile.yml`、`plugins/*/src`、`plugins/*/bin`、`plugins/*/lib`、`plugins/dsh/locate.js`、`plugins/*/plugin.js`）相对 master 的 diff 为空。

`git status --short` 原文：

```
 M .specrune/spec/backend/testing-guidelines.md
 M plugins/claude/test/install.test.mjs
 M plugins/codex/test/install.test.mjs
 M plugins/dsh/test/install.test.mjs
 M plugins/dsh/test/package.test.mjs
 M plugins/opencode/test/install.test.mjs
 M plugins/pi/test/install.test.mjs
?? .specrune/tasks/11-24-windows-plugin-tests/
```

HEAD 与 master 都是 `23789e09aaf0`；7 个文件仍是 `i/lf w/lf`。

Candidate: green
