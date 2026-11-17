# Implement: 让 plugins/dsh 测试在 Windows 上跑通

唯一改动的文件：`plugins/dsh/test/install.test.mjs`（+103 −57）。产品代码、`Taskfile.yml`、
`plugins/dsh/panel/test/hosts.test.mjs` 均未动（`git status` 只有这一个文件 + 本任务目录）。

## 改动清单（对应 design.md 决定 1-6）

### 决定 2：测试造链接改用 `makeDirLink`（等价链接，不求权限）

- [x] `plugins/dsh/test/install.test.mjs:280-291` 新增加本地辅助 `makeDirLink(target, dest)`：
      POSIX 走 `symlinkSync(target, dest)`、target 原样传入（相对写法是 POSIX 断言的素材）；
      win32 先 `isAbsolute(target) ? target : resolve(dirname(dest), target)`，
      再 `symlinkSync(absolute, dest, "junction")`。
- [x] `plugins/dsh/test/install.test.mjs:292-294` 新增 `linkTarget(dest)` =
      `resolve(dirname(dest), readlinkSync(dest))`：把 junction 的绝对 readlink 与 POSIX 的
      相对 readlink 拉到同一个坐标系。
- [x] `plugins/dsh/test/install.test.mjs:7` import 加 `isAbsolute`。
- [x] 替换全部「用例自己造夹具」的 `symlinkSync` 调用点（共 9 处，横跨 7 个用例）：
  - `566-571`（uninstall 取消组合包登记…，原 533 行用例）node_modules 两条宿主链接；
  - `980-981`（status 区分 linked / broken / market）同上；
  - `1429`（用户自己的同名条目不被覆盖）外来链接；
  - `1474`（绝对目标的链接…）用绝对目标重建；
  - `1566`（升级删掉技能）悬空链接；
  - `1597-1599`（清理悬空链接只碰本安装器的）三条悬空链接；
  - `1654-1655`（uninstall 只摘本安装器的链接）CLI 与用户链接。
- [x] 这些用例里凡是断言 `readlink` 字面量的，一并改成断言 `linkTarget()`：`1432`、`1486`、
      `1661`、`1665`。
- [x] （fix round，修 review F2）`1479`：绝对目标用例的夹具守卫补
      `assert.ok(isAbsolute(readlinkSync(link)), "夹具目标必须是绝对路径")`。原守卫只观测
      `isSymbolicLink()`，注释承诺的「两平台都表达绝对目标」实际没被验证；POSIX 分支
      （`281-283`）原样透传 target，被改成相对写法时夹具会静默退化、用例仍绿。
      import 无需改动：`isAbsolute` 已在 `22` 行、`readlinkSync` 已在 `15` 行。

### 决定 1：发现链接按「共同契约 + 平台细节」断言

- [x] `plugins/dsh/test/install.test.mjs:1354-1383`（install 为插件技能建发现链接）：
  - 共同契约：`lstat().isSymbolicLink()` 为真 + `linkTarget(link) === join(s.home,"specrune","skills","specrune-goal")`；
  - win32 额外：`isAbsolute(readlinkSync(link))`（junction 不接受相对目标，这条是必须成立的）；
  - POSIX 额外：`readlinkSync(link) === "../specrune/skills/specrune-goal"`（相对写法，真源在中立目录）。
- [x] 未用任何 `process.platform === "win32" && return`；分支两侧都各有断言（不存在空分支）。

### 决定 3：建链失败用例改成确定性注入

- [x] `plugins/dsh/test/install.test.mjs:1532-1551`：删掉 `chmodSync(skillsDir, 0o555)` 与
      `canRefuse` 探测，改为把 `<home>/skills` 预置成**普通文件**（`writeFileSync`）。
      安装器 `linkSkillOrWarn`（`install.mjs:885/891`）建链前 `mkdirSync(dirname(dest))` 必抛
      `EEXIST`，win32 的 junction 回退同样倒在 mkdir 上，两平台确定性地走进告警分支。
- [x] 该用例三条断言（`建发现链接失败` / 目标路径 / `join("specrune","skills","specrune-goal")`）
      全部保留；源的写法改用 `join` 拼，避免反斜杠平台漂。
- [x] 未与下方 `1681`「`<home>/skills` 是普通文件时：安装不崩，且不刷『读不了』告警」重复：
      那条锁 ENOTDIR 不刷告警，本条锁「建链失败要出声」，断言面不同。

### 决定 4：假 pnpm 参数位置用 `%~1`

- [x] `plugins/dsh/test/install.test.mjs:111`：`if /I "%1"=="remove"` → `if /I "%~1"=="remove"`。
- [x] 实测确认 remove 分支真的执行（见下方「假 pnpm 行为实测」）。

### 决定 5：`normalizeLinkPath` 断言不变量

- [x] `plugins/dsh/test/install.test.mjs:1499-1530`：
  - 分隔符：`"..\\specrune\\skills"` 与 `"../specrune/skills"` 归一后相等（两平台）；
    绝对路径同形（`C:\\u\\.dsh\\...` vs `C:/u/.dsh/...`）。
  - 大小写：win32 断言大/小写归一后**相等**；POSIX 断言**不相等**（区分大小写是预期语义）。
- [x] 用例标题同步为「链接判定忽略分隔符与大小写差异（平台的路径归一语义）」。

### 决定 6：dry-run 计划行按平台分隔符断言

- [x] `plugins/dsh/test/install.test.mjs:1678-1685`：期望值改为
      `${pluginSkillLink(s.home)} -> ${join("..", "specrune", "skills", "specrune-goal")}`。

### 注释

- [x] 新增/改写的注释全部中文，且只写「为什么这样写才能跨平台」：EPERM 与 junction 的
      权限差、junction 只收绝对目标、`/s` 剥引号导致 `%1` 为空、`chmod` 在 Windows 不改 ACL
      从而会假绿、`relative()` 的分隔符跟本机走、大小写归一为何两平台必须相反。
      没有「Windows 就这样」这类不解释机制的话。

## 未在 10 失败列表内、本次刻意不动的两处

- `plugins/dsh/test/install.test.mjs:1698` `<home>/skills 读不了时：卸载告警`：靠
  `chmodSync(0o000)` + `readdirSync` 探测。Windows 上 chmod 不改 ACL，探测返回 false 后
  `return`，用例体在 Windows 上是空转（POSIX 上照常生效）。它不属于 design.md 的决定 3
  （决定 3 只针对建链失败那条），且**没有**可移植的等价注入：`<home>/skills` 占成文件只会给
  `ENOTDIR`，而产品对 `ENOTDIR` 是刻意静默的（`install.mjs:951/999`），要造非 `ENOTDIR` 的读失败
  在 Windows 上只能改 ACL（`icacls`），既侵入环境又不可靠。此处按 dispatch 给的处置保留原样：
  用例数 54、`skipped 0`，行为与改动前一致，未新增假绿面。
  若后续要补，建议把产品对「读不了」的判定与注入点一起重新设计，单开任务。
- `plugins/dsh/panel/test/hosts.test.mjs` 的 5 个 Windows 失败（依赖 `/bin/sh`、`:` 分隔 PATH）
  在 `prd.md` 的 Out of Scope 里，`plugins:test` 闸门也不含它。

## 实测证据

### 1. `node --test plugins/dsh/test/install.test.mjs`（本机 Windows，node 26.13.1，无开发者模式）

```
ℹ tests 54
ℹ pass 54
ℹ fail 0
ℹ skipped 0
ℹ cancelled 0
ℹ duration_ms 39017.6019
```

（改动前基线：`tests 54 / pass 44 / fail 10 / skipped 0`。用例总数未减。）

### 2. `task pr`（本机 Windows，整条闸门）

```
EXIT=0
task: [lint] go fix -diff ./...
task: [lint] golangci-lint run ./...
task: [test] go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/
task: [test] go test ./...
task: [npm:test] node --test npm/stage.test.mjs npm/publish.test.mjs npm/cli/test/installer-core.test.mjs
  fail 0
task: [plugins:test] node --test plugins/opencode/test/...        fail 0
task: [plugins:test] node --test plugins/pi/test/...              fail 0
task: [plugins:test] node --test plugins/dsh/test/...             fail 0
task: [plugins:test] node --test plugins/dsh/panel/test/...       fail 0
task: [plugins:test] node --test plugins/claude/test/...          fail 0
task: [plugins:test] node --test plugins/codex/test/...           fail 0
task: [build] go build -trimpath -ldflags "-w -s -X main.version=..." -o ../bin/specrune.exe ./cmd/specrune
```

### 3. 平台事实复核（改动前探针，node 26.13.1 / Windows）

- `symlinkSync(t, d, "junction")` 的相对目标按 **dest 所在目录**解析（`readlink` 等于
  `resolve(dirname(dest), t)`）；node 文档描述的是按 cwd，故 `makeDirLink` 显式 `resolve`，
  两种实现下都指向同一处。
- 悬空 junction 可建、`lstat` 认作链接、`existsSync` 为 false —— 支撑「升级删掉技能」用例。
- 假 pnpm（`windowsVerbatimArguments: true` + 外层再包引号）实测：`%~1` 拿到 `remove`，
  两条 `node_modules` junction 被 `rmdir /s /q` 摘掉，中立目录内容保留；
  `%1` 在 `/s` 剥引号后为空串，remove 分支不执行——这正是改动前用例 533 失败的原因。

### 4. 反证检查（避免把断言改成永真）

- 发现链接用例的 `linkTarget` 断言在 win32 下走的是 junction 的绝对 readlink，路径里含
  `<home>/specrune/skills/specrune-goal`；若产品把 `relative` 指错目录，`resolve` 结果不同，
  断言会红（不是「只要相等即可」的自反断言）。
- 建链失败用例断言的三段文本都来自 `install.mjs:898-901` 的告警模板；若 mkdir 不再失败，
  告警不出现，`assert.ok(out.includes("建发现链接失败"))` 会红。
- `normalizeLinkPath` 的大小写分支在 horn 两侧都断言了**具体关系**（相等 / 不相等），
  任一侧写成「恒相等」都会在另一平台翻红。

## 结论

6 条 design 决定全部按原意落地，无需偏离；两条硬约束（无整段平台跳过、用例数 ≥ 54）满足。
