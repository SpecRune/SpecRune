# 平台注册表（Platform Registry）

> 覆盖 `core/internal/specrune/platform_registry.go` 的接口签名、注册机制、加平台怎么写、
> 测试怎么锁，以及 DSH 这个唯一写仓库外的平台。
> 行为契约（清单字典序、唯一来源原则）见 req:scope 的清单节；本文讲**实现契约**。

---

## 范围与触发 {#scope-and-triggers}

| 何时读 | 典型动作 |
|---|---|
| 要加一个新宿主平台（init `--<id>` 落盘新宿主配置目录） | 写 adapter，零改分发点 |
| 改 init 平台交互 / 平台安装 / 卸载擦除 / 受管目录表 | 先核对分发点是否都已 registry 化 |
| 排查「平台清单顺序」「报错文案平台列表」类问题 | 顺序与文案的唯一来源是注册表 |

**不是本文的**：build tag 的 OS 平台分支（`_windows.go` / `_unix.go`）——那是
req:backend/directory-structure 的「平台分支文件」节。两个「平台」不是一个词义。

---

## 签名 {#signatures}

```go
// platform_registry.go
type Platform interface {                       // :13
    ID() string
    Desc() string
    DefaultOn() bool                            // :21  init 勾选框的初始状态
    DisplayName() string
    ConfigDir() string                          // 仓库内 POSIX 相对路径，无尾斜杠
    Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error)
    Templates() map[string]string
    StructuredFileSpec() *StructuredFileSpec    // nil = 无混合所有权文件
}

// 可选能力：只有写仓库外的平台需要（当前仅 dsh）
type HomeManagedFile struct{ Path, AbsPath, Reason string; Scrub func(string) ScrubResult; WholeDir bool } // :39
type HomeManagedFileProvider interface{ HomeManagedFiles() []HomeManagedFile }  // :57
func HomeManagedFiles() []HomeManagedFile       // :62  按 ID 字典序收集

func RegisterPlatform(p Platform)               // :82  init() 里调用；重复 ID panic
func Platforms() []Platform                     // :95  注册表快照（克隆）
func PlatformIDs() []string                     // :98
func platformByID(id string) (Platform, bool)   // :107
```

五个内置 adapter：`{cc,codex,dsh,oc,pi}platform_install.go` 尾部各一个 struct + 接口方法 +
`func init() { RegisterPlatform(xxxPlatform{}) }`。`PlatformInstallResult` 是 `PiInstallResult`
的类型别名（`ocplatform_install.go`），adapter 只做转发。

---

## 契约 {#contracts}

1. **注册即排序**：`RegisterPlatform` 内 `slices.SortFunc` 按 ID 字典序。展示顺序的唯一决定者
   是注册表——**不是** Go 同包 `init()` 的文件名序（拿它决定用户可见顺序等于让构建细节参与产品
   行为）。
2. **分发点只问注册表**：scaffold 的平台安装 switch（default 分支走 `platformByID`）、
   `PlatformTemplates` / `PlatformOfTemplate` / `AllManagedDirs` / `ConfiguredPlatformInfos`
   （`managedpaths.go`）、`BuildStructuredFileSpecs`（`managedremoval.go`）、cli 的
   `platformInitFlagNames` 等派生 helper（`misc.go`）、`reinitAddDeveloper` 的平台清单
   （`init_flow.go`）。
3. **`AllManagedDirs` 顺序**：`.specrune` 首位（卸载顺序依赖）→ 平台 ConfigDir 中段 →
   `.agents` 共享根收尾。它是**函数不是 var**——防包加载期读到半初始化注册表。
4. **共享技能不属任何平台**：`.agents/skills/` 落一份，归属判成 `PlatformShared`
   （`PlatformOfTemplate` 前缀特判），各平台 `Templates` 不重复登记共享条目。技能包按 Agent
   Skills 规范攒（req:backend/skill-docs-package）——改技能正文等于改宿主行为。
5. **init help 与旗标注册同源**：多选旗标、逐平台条目和 `--platform` 的合法值从注册表
   派生（单选另加 `none`），不得维护一份静态平台名单。条目描述取 adapter 的
   `Desc()`；DSH 的机器级安装位置也由其描述说明。测试逐个平台验证帮助条目与单选取值，
   新增注册平台无需再手动补帮助。
6. **DSH 是唯一写仓库外的平台，且仓库内足迹为零**：

   - 插件与 agents 住机器级中立目录（`dshNeutralDir`，与 profile 同域）；
   - profile 受管块落在 `~/.dsh/profiles/<DSH_PROFILE 或 desktop>/cordis.patch.yml`（标记注释
     包围、幂等整体替换、块外内容一字不动），并指向中立目录绝对路径——指针不随项目变，删项目
     不影响挂载；
   - 新装不写项目内的旧 `.dsh` 目录；存量检出时按内容迁移（一致→清理，被改→保留 + 告警），且一律
     把项目内 dsh 清单键摘除（留着 update 会把已迁走的文件铺回来）；
   - 家目录资产走不了仓库相对路径的 `StructuredFileSpec` 通道——`dshPlatform.StructuredFileSpec()`
     返回 nil；profile 块与中立目录经**可选能力接口** `HomeManagedFileProvider` 接入 uninstall：
     仓库清理后由 `ScrubHomeManagedFiles` 擦块 / 整目录（中立目录条目 `WholeDir: true`），失败
     条目点名告警（区分 `os.IsNotExist` 的无事可做），dry-run 列计划；
   - `dshPlatform.Templates()` 仍登记项目内四件——那是**历史落位**，只服务存量清单的认领与卸载，
     新装不再产生这些键；
   - `~/.dsh` 缺失时 init 只出一行提示不闸门（先 init 后装 DSH 是合法顺序）。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 谁负责发现 |
|---|---|---|
| `InitProject` 收到未注册平台 ID | `未知平台 %q（当前支持 <注册表清单> / none）` | `TestInitProjectUnknownPlatformStillRejected` |
| `RegisterPlatform` 重复 ID | **panic**（启动期炸，不静默覆盖） | 启动即失败 |
| `none` 与其他平台同给 | `none 只能单独出现` | scaffold 参数校验 |
| 平台列表为空切片 | `平台列表为空：至少选一个平台` | scaffold 参数校验 |
| 删掉某平台的 `init()` 注册 | 无报错，清单静默缺一块 | `TestPlatformRegistryCoversBuiltins`（变异验证过） |

---

## 正例 / 基例 / 反例 {#examples}

- **正例**（加 codex 平台）：新建 adapter 尾部 struct + 接口方法 + `init()` 注册，`init --codex`
  旗标、勾选框、报错清单、模板表、擦除表、受管目录全部自动获得。分发点零改动。
- **基例**（OpenCode 无 settings 擦除）：`StructuredFileSpec()` 返回 **nil**，不是空结构体——
  nil 走「纯自有文件整删」，空结构体会被当成「有擦除规则但 Scrub 为空」的残废条目。
- **反例**（在分发点加 case）：在 `misc.go` 手写第四个旗标而不写 adapter → 旗标存在但
  `platformByID` 不认识，init 报「未知平台」，旗标与行为静默分叉。

---

## 必测项与断言点 {#test-assertions}

`platform_registry_test.go` 与 CLI 帮助回归检查，一测一契约：

| 测试 | 断言点 |
|---|---|
| `TestPlatformRegistryCoversBuiltins` | `[claude codex dsh opencode pi]` 精确等值（字典序）+ 各平台 ConfigDir / Templates 非空 |
| `TestPlatformOfTemplateDerivesFromRegistry` | 各平台模板归自己 / 共享根归 shared / 陌生路径归空串 |
| `TestAllManagedDirsOrder` | `.specrune` 首位、`.agents` 收尾、平台目录全在表 |
| `TestStructuredFileSpecsFromRegistry` | 恰好 pi+claude+codex 三条（OpenCode nil 不出现），Scrub / Reason 完整 |
| `cli.TestInitHelpCoversPlatformRegistry` | 注册表每个平台都有独立帮助条目、描述和 `--platform` 单选取值（另含 `none`） |

**纪律**：改 registry 后做一次变异验证（注释掉任一 `init` 注册，确认测试红）。

---

## Wrong vs Correct {#wrong-correct}

```go
// 错：分发点认识具体平台——加平台时每个 switch 都要改，漏一处静默分叉
case "codex":
    installCodex(...) // scaffold.go 里又长出一个 case

// 对：分发点只问注册表，平台自己报名
plat, ok := platformByID(platform)
if !ok { return nil, fmt.Errorf("未知平台 %q（当前支持 %s / none）", platform, supportedPlatformList()) }
```

**判据**：**分发点代码里出现具体平台名（pi/opencode/claude/codex…）就是错的**——平台名只允许出现
在 adapter 自己的文件里。
