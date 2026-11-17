# 让 plugins/dsh 测试在 Windows 上跑通

## Goal

`task pr` 在本机（Windows，无开发者模式）永远红，卡在 `plugins:test` 的
`plugins/dsh/test/install.test.mjs`：10 个用例失败。失败与产品行为无关，全是测试自带
的平台假设：假 pnpm 的 `%1` 分支在 `cmd /s /c` 下取不到参数、测试自己用
`symlinkSync` 建链接在无权限的 Windows 上 EPERM、断言把 POSIX 的相对链接与路径大小写
当成契约。修完后 Windows 与 ubuntu 跑同一条命令同绿，且断言仍能抓住原本要抓的回归。

## Confirmed Facts

- 失败面：`plugins/dsh/test/install.test.mjs` 54 个用例中 10 个失败，行号 533 / 1343 /
  1378 / 1436 / 1472 / 1480 / 1515 / 1543 / 1602 / 1626。
- 同一份文件在 ubuntu（CI，`runs-on: ubuntu-latest`）全绿；`plugins/dsh` 的
  `npm test` 曾在 164 tests / 0 fail 下通过，但 implement.md 已注明「Windows junction
  分支未做真机验收：CI 只跑 ubuntu」。
- 本机实测的四个平台事实（node 26.13.1 / Windows）：
  - `symlinkSync(target, dest)`（目录、不指定类型）抛 `EPERM`；`symlinkSync(t, d, "junction")`
    成功，且允许目标不存在（悬空 junction 可建）。
  - junction 的 `lstatSync().isSymbolicLink()` 为 `true`，`readlinkSync` 返回**绝对路径**；
    `existsSync` 对悬空 junction 返回 `false`。
  - `cmd /d /s /c "\"pnpm.cmd\" \"remove\" x"` 里批处理脚本 `%1` 取到空串，`%~1` 取到
    `remove`——`/s` 吃掉首尾引号后参数位置错位。
  - `rmdir /s /q` 与 `rmSync(..., {force:true})` 作用在 junction 上只摘链接，不删目标内容。
- 产品侧行为（`plugins/dsh/src/install.mjs`）：`linkSkillOrWarn`（install.mjs:883）先试
  相对符号链接，win32 失败后回退 junction（绝对目标），两级都失败才告警；因此 Windows
  上真实产出就是绝对目标的 junction，相对 readlink 不可能是契约。
- `normalizeLinkPath`（install.mjs:864）在 win32 上整串小写，用来做「忽略大小写与分隔符」
  的归属比较；它不是格式化函数，输出不该被当成字面量断言。
- `plugins:test` 的 DSH 一行（Taskfile.yml）只跑 `plugins/dsh/test/*`，**不**包含
  `plugins/dsh/panel/test/hosts.test.mjs`；后者在本机另有 5 个失败（用例依赖 `/bin/sh`
  与 `:` 分隔的 PATH），不在闸门内。

## Requirements

1. 十处失败逐个修到根因，不靠 `process.platform === "win32" && return` 整段跳过。
2. 断言继续锁住原意图：发现链接指向中立目录、卸载摘链、悬空链接清理只碰本安装器的、
   dry-run 打印计划、pnpm remove 被真实调用。
3. 建链失败用例改成**确定性注入**（让 `<home>/skills` 是不可建的形态），不再靠
   `chmod 0o555` 探测权限——Windows 上 chmod 无效且 junction 仍能建成，用例必假绿或假红。
4. `plugins/dsh/test/install.test.mjs` 在本机 Windows 全绿；ubuntu 语义不变（相对链接
   仍是 POSIX 断言）。
5. 不改产品代码的行为；若发现产品缺陷必须单列，不在本任务顺手改。

## Acceptance Criteria

- [x] `node --test plugins/dsh/test/install.test.mjs` 在本机 Windows 输出 `# fail 0`，
      且 `# tests` ≥ 54（不允许靠减少用例达标）。
      实测 `tests 54 / pass 54 / fail 0 / skipped 0`，用例数未减少。
- [x] `task pr` 在本机走通到 `build` 并退出 0（lint / go test / npm:test / plugins:test 全过）。
      实测 `EXIT=0`，走到 `[build] go build ... -o ../bin/specrune.exe`。
- [x] 建链失败用例在 Windows 与 POSIX 上都真的走到告警分支：断言输出含
      「建发现链接失败」与目标路径、安装退出码仍为 0。
      注入用「`<home>/skills` 占成普通文件 → `mkdirSync` 抛 EEXIST」，与权限无关，两平台同一条
      路径；Windows 侧实跑通过，变异为撤掉注入后该用例翻红。POSIX 侧只做了代码路径核对——本机
      无 WSL（Hyper-V/内核不可用）也无 docker，无法实跑。
- [x] 发现链接用例在 POSIX 仍断言 readlink 为 `../specrune/skills/<name>`；在 Windows
      断言链接可解析到中立目录且 `lstat` 认作链接。
      `install.test.mjs:1361-1383`：共同契约走 `linkTarget`，win32 追加「readlink 为绝对路径」，
      其余平台追加相对写法断言。
- [x] `normalizeLinkPath` 用例断言行为（大小写/分隔符不敏感）而不是字面量大小写。
      `install.test.mjs:1499-1530`：两种分隔符写法归一相等；win32 加大小写相等，POSIX 加大小写
      不相等（避免把两个不同目录混成一个）。
- [x] 假 pnpm 的 remove 分支在 Windows 上真的删掉 `node_modules` 里的两条链接
      （用例 533 的断言是这一点的观测点）。
      `%~1`→`%1` 变异后该用例翻红（`node_modules 里的宿主链接应移除`）。
- [x] 新增/修改的注释说清「为什么这样写才能跨平台」，不留「Windows 就这样」的空话。

## Out of Scope

- `plugins/dsh/panel/test/hosts.test.mjs` 的 5 个 Windows 失败（依赖 `/bin/sh`、PATH 用
  `:` 分隔），以及是否把它纳入 `plugins:test` 闸门——单列后续任务。
- 产品侧 `linkSkillOrWarn` / `unlinkPluginSkills` 的任何行为调整。
- 其他插件（opencode / pi / claude / codex）的测试可移植性。

## Open Questions

（无——平台事实已在 Confirmed Facts 里实测，取舍写进 design.md）
