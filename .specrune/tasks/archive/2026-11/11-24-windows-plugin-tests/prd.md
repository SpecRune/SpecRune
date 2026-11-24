# 修复 Windows 默认 PATHEXT 下 16 个插件测试的本机依赖

## Goal

`task pr` 在 PATHEXT 为 Windows 默认值（大写 `.CMD`）的开发机上永远红，卡在 `plugins:test`：
16 个用例失败。失败与产品行为无关，是测试自带的本机依赖：15 个把「安装器按 PATHEXT 回显的
路径」写死成小写，1 个的探针对绝对路径做 `import()`。修完后 Windows 与 ubuntu 跑同一条命令
同绿，本地发版门禁（v0.11.4）的结论才可信；断言仍锁住原本要抓的回归。

## 拆分判定

单任务，不拆：同一类夹具问题，改动面是 6 个测试文件约 20 行，验收点只有一条门禁命令，
拆开没有独立可验收的子集。理由已用 `specrune task set-decompose` 登记。

## Confirmed Facts

- 失败面（2026-11-24，master `23789e09`，Windows / node 26.13.1，PATHEXT =
  `.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC;.CPL`）：`plugins:test` 16 个失败——
  opencode 4（`plugins/opencode/test/install.test.mjs` :238 / :404 / :436 / :562）、pi 4、
  codex 3、dsh install 2、claude 2、dsh package 1（`plugins/dsh/test/package.test.mjs:150`）。
  lint / go test / npm:test / dsh-panel / build 在本机全绿。
- 同一提交在 ubuntu CI（run 45350038082）门禁通过。
- 根因 A（15 个）：`findCommandOnPath`（`npm/cli/lib/installer-core.mjs:982-1004`）在 win32 上把
  PATHEXT 条目**原样**拼进候选文件名（`join(dir, name + ext)`），NTFS 不分大小写，于是
  `specrune.CMD` 命中并被注入。五个夹具把垫片写成小写 `specrune.cmd`，期望值也写死小写
  （`DEFAULT_CLI`：opencode :50-53、pi :56-59、codex :89-92、dsh :80-83、claude :172-174）。
  实际值与期望值只差扩展名大小写。
- 根因 B（1 个）：`plugins/dsh/test/package.test.mjs:167` 的探针对绝对路径做 `import()`。Windows
  上 ESM 只认 `file:` / `data:` / `node:` 地址，报 `ERR_UNSUPPORTED_ESM_URL_SCHEME … Received
  protocol 'c:'`；探针 status=1，被测的 `plugins/dsh/locate.js` 根本没执行。
- 对照实验（仓库外的临时副本，未动工作区）：进程级把 PATHEXT 换成 `.COM;.EXE;.BAT;.cmd` →
  opencode 36/36、pi 43/43、claude 43/43、codex 48/48，dsh 只剩根因 B 的 1 个；探针改成
  `pathToFileURL(...).href` → `package.test.mjs` 12/12，默认与小写 PATHEXT 下都成立。
- 这些测试文件、`plugins/dsh/locate.js`、`npm/cli/lib` 与已发布的 v0.11.3 逐字节相同
  （`git diff --quiet v0.11.3 HEAD -- …` 退出 0）。产品行为在 Windows 上功能正常
  （`isCmdShim` 对扩展名不分大小写，`installer-core.mjs:1017`、`:1186`）。
- 既有先例：`npm/cli/test/global-cli.test.mjs:149`、`:448` 在用例里显式固定 PATHEXT；
  `pathToFileURL(...).href` 动态导入见 `plugins/dsh/test/goal-host-contract.test.mjs:107`。
- 五个夹具启动安装器的入口：`run()`（五个文件都有）与 `installFrom()`（opencode :121、
  pi :125）。env 都是 `{ ...process.env, HOME, USERPROFILE, ...opts.env }`，PATHEXT 随
  `process.env` 透传。没有任何测试在 Linux 上模拟 win32（`ctx.platform` 只来自
  `process.platform`，`installer-core.mjs:1460`）。
- 规范 `.specrune/spec/backend/testing-guidelines.md` 的「Windows 夹具」一节（:260-285）已收
  权限、链接、假命令 `%~1` 三类坑，没有这两类。

## Requirements

1. 五个 `install.test.mjs`：在夹具里定义固定的 PATHEXT（`.COM;.EXE;.BAT;.cmd`，只把 `.cmd`
   条目写成与垫片同名的小写），在 `run()` 与 `installFrom()` 传给安装器的 env 里显式给出，
   位置在 `...process.env` 之后、`...opts.env` 之前（用例自传的 env 仍然优先）。
2. `plugins/dsh/test/package.test.mjs`：在测试进程里用 `pathToFileURL(join(neutral, "locate.js")).href`
   算出地址，嵌进探针代码；探针自己不需要导入。
3. 只改测试与规范：不动 `npm/cli/lib`、`plugins/*/src`、`plugins/*/locate.js`、
   `plugins/*/plugin.js`；不删用例、不加 skip、不放宽断言，期望值仍是精确的路径字符串。
4. ubuntu 语义不变：安装器在非 win32 上不读 PATHEXT；`pathToFileURL` 在 POSIX 上给出同样的
   `file://` 地址。
5. 注释写「为什么要固定」（PATHEXT 原样拼进文件名 + NTFS 不分大小写），不写「Windows 就这样」。
6. 把这两类坑与判据补进 `testing-guidelines.md`：PATHEXT 一类进「Windows 夹具」一节，动态 `import()`
   一类提成紧随其后的同级小节；判据进校验矩阵。

## Acceptance Criteria

- [x] 默认 PATHEXT 的 Windows 上 `task pr` 退出 0 并走到 build；`plugins:test` 六个套件 fail 0
      （opencode 36、pi 43、dsh 93 含 3 skip、dsh-panel 57、claude 43、codex 48，用例数不减）。
- [x] 小写 PATHEXT 的 Windows 上同一条 `task pr` 同样退出 0。
- [x] `git diff --stat master..HEAD` 只有 6 个测试文件与
      `.specrune/spec/backend/testing-guidelines.md`（任务目录的收尾文件不计）。
- [x] 变异验证：去掉任一处固定后，对应用例在默认 PATHEXT 下翻红；探针改回绝对路径后
      `package.test.mjs:150` 翻红。
- [ ] PR 的 CI（ubuntu，`task pr`）通过并合入 master。
      按仓库流程归档先于建 PR，勾选时点这一条尚未发生；由同一会话接着执行，结果看分支
      `fix/windows-plugin-tests` 的 PR 与随后的会话记录。

## Deliverables

- 六个测试文件的修复（五个 `install.test.mjs` 固定 PATHEXT；`package.test.mjs` 探针改 `file://` 地址）
- `testing-guidelines.md` 补两类坑与判据

## Out of Scope

- 改安装器让它回显磁盘上的真实文件名（`specrune.cmd` 而不是 `specrune.CMD`）——产品行为，
  功能上无害，要做另开任务。
- dsh 运行时 `locate.js` 的 `findOnPath("specrune.cmd")`（字面小写）与安装器的 PATHEXT 展开
  （随环境大小写）对同一条路径给出两种写法——同样只是观感。
- 五个文件里直接跑 `status` 的启动点（master 上 opencode :853、pi :986、codex :1069、claude :1076、
  dsh :1335）：今天在本机全绿，断言不涉及路径大小写，不动。dsh 里直接跑 `install` 的那一处
  （master 上 :819，用例「依赖树里的平台包不再被采用：一律用整机上的共享 CLI」）不在此列——
  它是 16 个失败之一，按根因 A 一并固定。
- v0.11.4 发版本身（合并后的后续操作）。

## Open Questions

（无——两个根因都已在本机复现并各自验证了修法；「只改测试、不改安装器」来自用户裁决的
「先修测试再发」。）

## 覆盖清点

| 类别 | 判定 |
|---|---|
| Goal & scope | 已覆盖 |
| Domain & data | 不适用（无数据模型） |
| Interaction & states | 不适用 |
| Non-functional quality | 已覆盖：测试结论不再取决于开发机环境 |
| Integration & dependencies | 已覆盖：被测契约是 `installer-core.mjs:982-1004` 与 Node 的 ESM 地址规则 |
| Edge cases & failure handling | 已覆盖：PATHEXT 大写、小写两种开发机 |
| Constraints & trade-offs | 已覆盖：不改产品代码，ubuntu 不变 |
| Completion signals | 已覆盖：上面五条验收 |

| 隐性需求 | 判定 |
|---|---|
| 崩溃后不丢不重的数据 | 不适用（纯测试改动） |
| 敏感或个人数据 | 不适用（夹具只用临时目录） |
| 权限 | 不适用 |
| 审计 | 适用：改动经 PR 留痕，提交信息写明根因 |
| 失败时用户看到什么 | 不适用（不改变产品输出） |
| 谁依赖现有行为 | 适用：产品行为不变，测试断言不变 |
| 无障碍、本地化、合规 | 不适用 |
