# 死代码清理：零调用方符号与无测试文件 — 决策记录

> 本文只记 R2 的定性判断与其余三处需要判断的地方。R1（删 14 个零调用方符号）
> 与 R4（补消融存储测试）是机械操作与纯新增，无决策可记，结论见 prd 与提交记录。

---

## R2 定性：判为 (a)——`ScrubManagedMarkdownBlock` 是不可达能力，删除

prd 给的默认倾向是 (a)，但 Notes 同时要求「**需要判断，不能默认删**」。以下是
本轮**独立核实**的三条事实，它们支撑 (a)：

| 证据 | 核实方式 | 结果 |
|---|---|---|
| **没有生产者** | 全仓 grep `TRELLIS:START\|TRELLIS:END`，范围含 `core/`、`.agents/`、`.trellis/spec/`、`docs/`、含非 Go 文件与隐藏目录 | **命中数 = 0**（删前仅命中两个常量自身）。没有任何模板或安装动作会往 markdown 里写这两个标记 |
| **擦除器不可达** | 读 `BuildStructuredFileSpecs`（`managedremoval.go:237`） | 只注册一个条目：`piplatform.SettingsPath`（JSON，非 markdown）。`BuildManagedRemovalPlan`（`:278`）只遍历这张表，markdown 擦除器没有任何生产调用方 |
| **不是「已规格化的待实现」** | grep `.trellis/spec/`、`docs/需求规格.md`、workspace | 零命中。`需求规格.md` 从未要求这条能力 |

删前 `managedremoval.go` 的注释（prd 引 `:218-221`）认真描述了目标场景
（混合所有权的 markdown 块）。**「写的时候想做」与「有东西在等它」是两回事**——
判据是生产者是否存在。没有生产者，这条能力在任何用户磁盘上都不可能被触发；
保留它只会让下一个读者以为存在一条混合所有权链路，进而照着它写代码。

连带删除：唯一使用者 `collapseBlankRe`、`lifecycle_test.go` 的自指覆盖测试
`TestScrubManagedMarkdownBlock`。`regexp` import 因 `driveLetterRe` 仍在用而保留。

## 备选方案

### 方案 (a)——判定为不打算实现的预留，连同其测试一并删除 ✅ 采用

理由即上三条证据。代价：若日后真要做「混合所有权的 markdown 块」擦除，需重新
实现（但那本来就没有可用实现，只有目标描述）。

### 方案 (b)——判定为漏实现的能力，接入 `BuildStructuredFileSpecs` 并补场景测试 ❌ 未采用

被否的理由：**没有配置项、没有规格、没有生产者**。接入它意味着凭空定义一个用户
无从开启的能力（`BuildStructuredFileSpecs` 目前只有 `.pi/settings.json` 一项，
且那个是 JSON）。为一个从未被要求的功能增加用户可见行为，需要先改规格——
那是新功能，不是清理，超出本任务范围。

### 方案 (c)——保留代码不动，只在 spec 里记为「已知不可达」 ❌ 未采用

保留 200 余行零调用方的导出函数，只为写一条注释。这与本任务「删净零调用方符号」
的 R1 直接冲突，且 `index.md` 的「退役段与生效段必须可区分」要求退役的形态
必须可辨认——留在代码里的死函数比退役段更容易被误读成活契约。

---

## 三处其余判断

### AC「删除后净减行数 ≥ 100 行」的口径 = 只算删除量

R4 在 prd 里明写补测试是「**纯新增**」。若把 527 行测试计入，该 AC 与 R4 互斥。
删除侧净减 **185 行**（trellis 侧 8 + jscompat 侧 6，含两个因此变孤儿的 import），
满足 ≥100。

### R5 的 prd 前提有误

prd 称 `lifecycle_test.go:1163`「重新实现了一遍 `ExpectedFileFingerprint` 的逻辑」。
`git blame` 显示该处**自初始提交起就直接调用** `ExpectedFileFingerprint`，从未重实现
过——所以「那是假覆盖」的前提不成立。**未为「有 diff」而改动它。**

R5 想要的结果（不留两份指纹逻辑）本来就成立；本任务真正补上的是 R4 里
`TestExpectedFileFingerprintMatchesFileOnDisk`——此前**无人看守**「按内容推出的
指纹必须等于落盘后取到的指纹」这条契约。

### R3 归属：`task.json` 描述与 prd 冲突，以 prd 为准

`task.json` 的 description 写「把 mem 里重写一遍的 `ParseDate`/`ISODatePrefix`/
`isoFromTime` 改为调 jscompat」，但 prd 的 R3 与「明确不做」都把这划给
`mem-adapter-dedup`。**prd 权威**：本任务只保证 `jscompat` 的
`ParseDate`/`ISOFromTime`/`ISODatePrefix` 三个函数不被删掉（它们是下一个任务的
改调对象），不动 `mem` 侧的重复实现。

---

## 附带发现（不在本任务修，已按纪律落档）

**`pidAlive` 在 Windows 上恒返回 false，消融项目锁不提供互斥。**

`pidAlive`（`ablationstore.go:1121`）的 `IsWindows()` 分支与默认分支用的是**同一个**
探针 `proc.Signal(syscall.Signal(0))`（Windows 分支 `:1129-1137`、非 Windows 分支
`:1138-1143`）。而 Go 在 Windows 上 `os.Process.Signal` 只实现 `Kill`，其余信号一律
返回 `EWINDOWS`——故该探针**永远失败**，函数恒返回 false。已实测确认：对自身 pid 发
`Signal(0)` 返回 `EWINDOWS`。

源码注释（`:1130`）写着「Windows 的 FindProcess 对任何 pid 都返回一个句柄，
**必须真正探一次**」——但它选的探针在 Windows 上不可能成功，设计意图未兑现。

后果链条：`pidAlive` 恒 false → `acquireAblationLock`（`:1077`）把任何在用锁都当
stale 回收 → `WithAblationProjectLock`（`:1068`）在 Windows 上形同虚设。而消融是
本工具唯一会**批量移动/删除用户文件**的操作。

处置：**不修**（属行为变更，需独立裁决）。已按 `index.md`「本仓记录在案的疑似缺陷」
的体例记入该表，附证据与修法方向。

补测时的处理：两条相关断言（活进程存活判定、活锁互斥）在 Windows 上 `t.Skip`
并把原因写进注释——**宁可让这两条在 Windows 上不执行，也不要让它们在恒 false
的行为上通过**，否则等于把 bug 固化成「刻意如此」。CI 是 Linux，这两条在 CI 上
正常执行。