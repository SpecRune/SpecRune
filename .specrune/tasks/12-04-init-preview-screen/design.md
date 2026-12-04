# init 一屏预览：实现设计

## 落点

| 文件 | 改动 | 为什么在这里 |
|---|---|---|
| `core/internal/cli/init_preview.go`（新增） | `initFacts` 结构、`deriveInitFacts`（纯推导）、`renderInitFacts`（纯渲染）、`resolveInitFacts`（读入循环） | 推导与渲染必须能在单测里跑，不能挂在 `cmdInit` 的闭包里 |
| `core/internal/cli/misc.go` | `cmdInit` 在旧五次打断之前插入一屏分支；`printInitResult` 收成一行 + 一条下一步（`--verbose` 保留全量） | `cmdInit` 是唯一入口；输出形状的权威在 `printInitResult` |
| `core/internal/cli/init_flow.go` | 删掉 `reinitAddDeveloper`（旧重初始化菜单的动作；菜单与屏的放行条件完全相同、恒不可达）；`askDeveloperName` 与 monorepo 确认保留给屏外的老路径（`--force` / 显式旗标 / 非交互）；`gitUserName` 成为屏上身份的缺省来源；保留 `askValue` / `sortedDetectedPackages` 作为改值原语 | 原语仍要复用，只是调用点从「流程中段」变成「一屏的单项编辑」 |
| `core/internal/cli/tracker_mode.go` | `resolveTrackerInit` 增加「已有一屏结果」入参，有值时不再自己问 | 追踪问答的两个入口（一屏 / 老路径）只有一个能说话 |
| `core/internal/specrune/skills_probe.go`（新增） | `InstalledSkillsAdapters(projectRoot string) []string`：读 project 与 global 两个清单的 `Adapters`，union | 判定「这个宿主装了技能没」是纯读盘，属于 specrune 层，cli 不该自己拼清单路径 |
| `.specrune/spec/scope.md` | `cli init` 那段交互语义改写：五次打断 → 一屏 | 规格权威 |
| `.specrune/spec/cli-commands.md` | `init` 增加 `--verbose`，`--force` / 旗标「跳过预览屏」语义 | 命令面 |

## 数据形状

```go
// initFacts 是一屏上全部行的推导结果。字段为零值表示「没推导出来」，
// 渲染层据此显示「需填写」而不是编一个值。
type initFacts struct {
	Developer   string // git config user.name → .developer → env，全空则空
	ProjectType string // ParseSpecProjectType 探测结果，探测不出是 fullstack
	TypeSource  string // "磁盘线索" / "缺省"
	Packages    map[string]string
	Tracker     tracker.Config // Mode 已归一（online / local）
	TrackerSrc  string         // "git-remote:origin" / "flags" / ""（未识别）
	Host        string         // DetectPlatform()，认不出是 ""
	SkillsReady bool           // 当前 Host 是否出现在任一清单的 Adapters 里
	Reinit      bool           // 已初始化且任务目录非空 → 屏上标「将重初始化」
}
```

`deriveInitFacts(root string, flags *argSet) initFacts` 只做「读盘 + 算」，不碰 stdin、不写盘；
`renderInitFacts(facts initFacts) []previewLine` 返回行切片，每行 `{Label, Value, Source string,
editable bool}`——渲染与读入都吃这个切片，改项时按 `editable` 编号。

## 一屏的读入循环

```
derive → render → 读一行
  空行  → 返回 facts（全部接受）
  q     → 返回 ErrCanceled（cmdInit 打印「未写入任何文件」并退出 0）
  数字 n → 按 previewLine.editable 的第 n 项调原语改写 facts → 回到 render
  其他   → 「输序号改单项，回车接受，q 取消」重绘
```

取消用既有 `ui.ErrCanceled`（`core/internal/ui/prompt.go` 的 `mapFormErr` 已归一到它），
不在 cli 里另造错误。渲染走 `a.ui()` 的 `Muted` / `Bold`，不手写 ANSI
（`req:core/ui-guidelines#examples` 的反例）。

## 追踪模式的单一入口

一屏已经算出 `Tracker` 与 `TrackerSrc`。把它们塞进 `argSet` 不现实（`argSet` 是旗标解析产物），
所以在 `resolveTrackerInit` 前面加一层：

```go
// resolveTrackerInitFrom 是 resolveTrackerInit 的可注入入口：previewed 非 nil 时
// 直接按它构造 plan，不再问人也不再探测。
func (a *App) resolveTrackerInitFrom(root string, flags *argSet, previewed *tracker.Config,
    source string) (*trackerInitPlan, error)
```

预览屏给出的值仍然走 `tracker.Config` 的 `Normalize()` + `Validate()` 与既有
`SetExternalTracker` / `FillExternalTrackerFields` 落盘——不新增写入路径，也不绕过校验。

`config.yaml` 已有段时，**段内非空值是配置权威**：屏上那几行只读并注明「init 不改已有值」
（`frozenTrackerFields` / `trackerFieldSource`）。init 的既有落盘函数只会补空位、不会改已有值，
做成可编辑就是让用户改了看着生效、回车却一个字不落盘。空位仍由屏补（`Fill` 路径）；
新模式与段内 mode 不同时只改 mode 行（`plan.Switch`），重初始化屏上会把这次改写点名列出。

切 online 补坐标时，子提示回车（空值）或读不到输入 = 放弃这次切换：`Validate()` 失败即把
`Tracker` / `TrackerSrc` 回滚到改前，屏上重绘回原值。否则屏上会停在一个过不了校验的半载配置上，
回车才报错。

## 技能行只读

`InstalledSkillsAdapters` 的判定：project 清单 `ProjectSkillsManifestPath(root)` 与 global 清单
`~/.agents/skills/.specrune-managed.json`（`skillsGlobalRoot()` 定位；清单名以 `core/internal/specrune/skillsinstall.go` 的常量为准）各读一次
`LoadSkillsManifest`，取 `Adapters` 并集。任一 `LoadSkillsManifest` 报错时忽略该 scope
（技能状态不是 init 的失败条件，不能因为一个坏清单让 init 退出非零）。

**init 仍然绝不写技能、不写宿主文件**：这一行只读，下一步里的命令交给用户自己跑。

## 下一步只留一条

`printInitResult(res, opts)` 里 `opts.NextHint string` 由调用方算好：

| 条件 | 那一条 |
|---|---|
| `Host != "" && !SkillsReady` | `specrune skills install --adapter <host>` |
| `Host != "" && SkillsReady && res.InitTask != ""` | `specrune task start <InitTask>` |
| `Host == "" && res.InitTask != ""` | `specrune task start <InitTask>` |
| `res.InitTask == ""` | `specrune workflow --list` 或编辑 `.specrune/workflow.md` |

`--verbose` 时退回今日的四条；脚本读的行式输出（`+ / ~ / =`）不受影响——它们在 `--verbose`
里出现，默认只剩 `✓ 已初始化 <path>` 一行加可选提示。

## 非交互边界（一条都不能松）

一屏只在 `initPreviewGate(a.stdinInteractive(), jsonOut, forceFlag, flags, developerFlag,
flags.flag("type"), packages)` 为真时进（`misc.go`）。判据只此一处：写在调用点的话，测试只能把
条件抄一遍，删掉哪一项都没人拦（`prompt_test.go` 的 `TestInitPreviewGate` 直接调生产函数）。
条件比旧重初始化菜单更宽：`--developer` / `--type` / `--package` / `--tracker*` 任一给出，
就是「用户已经说了」，屏不该再问。
`--force` 单独一个——它今天的意思就是「别问，照做」。

## 备选方案 (Alternatives considered)

| 方案 | 不选的理由 |
|---|---|
| A. 保持五次打断，只给每题加默认值 | 用户已选一屏；且打断次数本身是认知负担，默认值降低了每次的思考成本却没减少次数 |
| B. 全静默零问 | 身份与追踪配错时当场无法发现；`.developer` 写错要动多处才改得回来 |
| C. 新增 `specrune setup` 向导，init 不动 | 多一条命令要记，且向导内部仍要面对同一批推导——问题只是被搬了个位置 |
| D. 一屏但用 `huh` 多字段表单 | `huh` 的 `Select` 已在用，但多字段表单在窄终端上滚动、且回车即提交的语义与「输序号改单项」冲突；逐行读入能复用 `App.lineReader` 的唯一 reader 约束 |
| E. 把追踪推导塞进 `argSet` 伪造旗标 | `argSet` 是解析产物，伪造成本高且会让 `hasTrackerInitFlags` 等判定失真 |
| F. 屏上直接调 `skills install` | 越过「init 不装技能」的边界（`scope.md:74` 第 1 条），且会把网络/文件写入卷进 init 的失败面 |
| G. 技能状态用 `doctor` 复用 | `Doctor()` 会扫全仓清单与 frontmatter，代价远超「读两个 JSON」；init 的每毫秒都在首屏 |

## 实现要点（给实施者）

1. 先写 `init_preview.go` 的纯函数（`deriveInitFacts` / `renderInitFacts`），配表驱动单测，
   再接到 `cmdInit`。读入循环不进单测（仓库既有惯例，见 `init_test.go` 顶部注释）。
2. `deriveInitFacts` 的每一项都要能回答「来源是什么」；无来源的项不要出现在屏上。
3. 追踪模式在 remote 认不出时推导为 `local`，并在来源列写「未识别 git remote」——不要空着。
4. `--json` 路径一次都不许调 `a.ui()`；新字段用 `omitempty`，不改既有键顺序
   （`initJSONWithTracker` 的注释已说明为什么用嵌入而不是 map）。
5. 技能判定函数放 `internal/specrune`，cli 只取结果；不要在 cli 里拼 `~/.agents/skills` 路径。
6. `printInitResult` 增加 `initOutputOptions` 参数后，`misc.go` 里两处 `runInit` 调用点（预览路径与
老路径）都要传 `Verbose` / `Host` / `SkillsReady`；`init_test.go` 的直调点同步。
7. 不得做的事：让 init 安装技能或插件；改 `--json` 既有键顺；在一屏里做联网校验；
   把 `huh` 多字段表单塞进来；删除 `chooseOption` / `askValue` 这两个原语。

## 兼容与回滚

单 commit 可 revert。旧脚本读的是 stdout 的 `✓ 已初始化` 行与 `--json` 文档，两者都保留；
`+ / ~ / =` 清单移进 `--verbose` 是对脚本的**可见变化**，需要在 `cli-commands.md` 记明。
