# Design: 让 plugins/dsh 测试在 Windows 上跑通

## 决定 1：断言按平台分叉，不按平台跳过

**问题**：`install.test.mjs:1354` 断言 `readlinkSync(link) === "../specrune/skills/specrune-goal"`。
Windows 上安装器建的是 junction（`install.mjs:883` 的 `linkSkillOrWarn` 回退分支），
`readlink` 返回绝对路径——两条断言互斥，只能二选一。

**选择**：断言拆成「共同契约 + 平台细节」。

- 共同契约：链接 `resolve` 后落在 `<home>/specrune/skills/<name>`，且 `lstat().isSymbolicLink()`
  为真。这是跨平台都该成立的东西。
- 平台细节：POSIX 额外断言 readlink 是**相对**写法（真源在中立目录，可整体搬迁）；
  Windows 断言目标是绝对路径——它必须是绝对的，junction 不接受相对目标。

**否决**：整段 `platform === "win32" && return`。跳过等于把 Windows 上的发现链接完全
交给运气，而这正是本任务要消灭的盲区。

## 决定 2：测试建的是「等价链接」而不是符号链接

**问题**：7 处用例自己 `symlinkSync(...)` 造夹具，在无开发者模式的 Windows 上抛 `EPERM`。

**选择**：加一个本地辅助 `makeDirLink(target, dest)`：

- POSIX：`symlinkSync(target, dest)`，`target` 原样传入（用例想用相对写法就保留相对，
  这是 POSIX 断言的素材）。
- Windows：`symlinkSync(resolve(target), dest, "junction")`。junction 不需要特权，但
  Node 对 junction 会把 target 归一成绝对路径（`path.resolve` 相对 **cwd**，不是相对
  dest），所以这里必须**显式** `resolve("")`，否则相对目标会指到进程 cwd 去。

辅助只做「造一条指向 target 的目录链接」，不隐藏平台差异；用例里凡是断言 readlink
字面量的地方，都改成断言 `resolve` 后的目标（与决定 1 同一条原则）。

## 决定 3：建链失败用例改成确定性注入

**问题**：`install.test.mjs:1480` 用 `chmodSync(skillsDir, 0o555)` 让建链失败。Windows 上
chmod 不改 ACL，junction 照样能建，用例即使不红也是**假绿**（它靠 `canRefuse` 探测碰巧
返回 true/false 决定跑不跑）。

**选择**：把 `<home>/skills` 预置成**普通文件**。安装器的 `linkSkillOrWarn`
（`install.mjs:883`）`mkdirSync(dirname(link))` 会抛 `EEXIST`，两级都失败，必然走进告警
分支——两个平台同一条路径，与权限无关。`install.mjs:931-933` 的注释本来就点了这个场景
（「`<home>/skills` 被占成普通文件时 mkdir 会抛 EEXIST」），此前没有用例覆盖它。

**否决**：注入一个假的 `symlinkSync`（要改导入、破坏模块边界），或保留 chmod + 平台
分支（Windows 上永远走不到）。

## 决定 4：假 pnpm 的参数位置用 `%~1` 而不是 `%1`

**问题**：安装器用 `cmd /d /s /c "\"pnpm.cmd\" \"remove\" ..."` 调 `.cmd`
（`install.mjs` 的 `runPnpm`，`windowsVerbatimArguments: true`）。`/s` 剥掉外层引号后
`%1` 展开为空串，`remove` 分支永不执行——用例 533 因此断到「链接还在」。

**选择**：批处理里判 `%~1`（去掉一层引号后的第一个参数）。这是 cmd 对带引号参数取值的
正确写法，与安装器的拼装方式无关：无论参数带不带引号，`%~1` 都给出去引号后的值。

**实测**：同一段 `.cmd`，`if /I "%1"=="remove"` 输出空、`if /I "%~1"=="remove"` 输出
`MATCH-remove`。

## 决定 5：`normalizeLinkPath` 用行为断言

**问题**：`install.test.mjs:1476` 断言 `normalizeLinkPath("C:\\u\\.dsh\\...")` 等于
`"C:/u/.dsh/..."`。函数在 win32 上整串小写（`install.mjs:864`），POSIX 上不动大小写——
字面量断言必然只有一个平台过。

**选择**：断言函数的**不变量**而不是输出字面量：

- 分隔符：反斜杠与正斜杠写法归一后相等（两平台）。
- 大小写：win32 上大写字面量与低写字面量归一后**相等**；POSIX 上**不相等**（保留大小写
  是预期行为，文档化了才不会被当成漏改）。

## 决定 6：dry-run 计划行按平台分隔符断言

`install.mjs:801` 打印的 `link.relative` 由 `relative()` 产出，Windows 给反斜杠。测试按
`join("..", "specrune", "skills", name)` 拼期望值，两平台都对；产品输出不动（这是给人看
的路径，用本机分隔符更自然）。

## 影响面

- 只改 `plugins/dsh/test/install.test.mjs`。
- 产品代码、`Taskfile.yml`、`plugins/dsh/panel/test/hosts.test.mjs` 都不动。
