# design.md · CLI 交互样式体系（ISOTYPE 方向）

> 视觉方向已由用户选定（`direction-approved.md`），本文把它精确化为可实现的设计系统。
> 行为契约见需求规格 §20；本文件负责色值、映射表、组件规格与实现边界。

## form 推导五问

1. **叙事角色**：CLI 每条输出都是「状态报告」——不是叙事，是仪表。所以 form 服务于「一瞥读状态」，不做阅读流。
2. **观众距离**：IDE 旁的终端，50–70cm；字号 12–14px 等宽，扫读单位是「列」不是「行」。
3. **视觉温度**：冷静、可信、版画式的秩序感；兴奋与花哨是敌人。
4. **容量估算**：task list 单屏 ≤30 行、帮助 90 行分节——现有信息量不变，只加层次不加内容。
5. **视觉母题**：任务生命周期是离散状态机 × 可数单元（create→start→finish→archive；40% = 2/5）——所以「形状表类别、重复表数量」：状态译成专属符号+专属色，进度译成固定刻度阵列。**form 来自内容本身的离散性。**

## 1. 色板（AdaptiveColor，深浅双套）

ISOTYPE 套色原则：色只绑语义，绝不复用；灰不算色相（是墨的减淡）。

| 语义域 | ANSI SGR | 浅色背景 hex | 深色背景 hex | 出现处 |
|---|---|---|---|---|
| 正文 | 默认 | `#1d1e22` | `#e6e8ec` | 全部正文 |
| 强调 | bold（不加色） | — | — | 命令、任务 ID、实体名、节标题 |
| 活动 accent | 34 / 94 | `#2b5f9e` | `#6ba1ff` | in_progress、命令 token、`>` 光标、选中项 |
| 成功 ok | 32 / 92 | `#27693a` | `#56c596` | ✓、completed、■ 完成单元 |
| 注意 warn | 33 / 93 | `#8a5e0c` | `#e0b341` | 警告、P1、planning |
| 错误 danger | 31 / 91 | `#b5352e` | `#ef7a6d` | ✗、错误标签、「错误：」 |
| 弱化 muted | 90 + dim | `#5f5e57` | `#8b939e` | 元数据、占位符、注记、□ 待办 |

- 绿为 ISOTYPE 四套色外的第五色：`in_progress` 与 `completed` 高频同屏，蓝兼 ok 会毁掉最高频扫读的一色一义；绿永只绑成功。
- 深浅判定与降级由 lipgloss profile 处理；256 色终端由 lipgloss 自动降采样，16 色终端取 SGR 码本身。
- 背景明暗探测（`lipgloss.HasDarkBackground`）是样式层唯一读用户输入的动作，做**进程级一次性缓存**（`sync.Once`）；探测失败默认深色。若终端无响应会走超时——这是自动色板换来的代价，人工验证时一并看卡顿。
- 对比度：两套色值对各自背景均 ≥4.5:1（浅色 5.0–6.0:1，方向稿已验算）。

## 2. 符号系统（含 ASCII 回退）

| 语义 | unicode | ASCII 回退 | 用途 |
|---|---|---|---|
| 成功/完成 | `✓` | `+` | 反馈行、completed |
| 错误 | `✗` | `x` | 错误行 |
| 选中/当前 | `>` | `>` | 光标、单选指示 |
| 进行中 | `●` | `*` | in_progress 状态点 |
| 规划中 | `○` | `o` | planning 状态点 |
| 完成（阵列） | `■` | `#` | 进度阵列完成单元 |
| 未完成（阵列） | `□` | `-` | 进度阵列待办单元 |

- 回退开关：终端能力探测（lipgloss/termenv）+ 环境变量兜底（`SPECRunE_ASCII=1` 强制 ASCII 符号，供老 conhost 与极端环境手工兜底）。

## 3. 降级矩阵

| 场景 | 判定 | 行为 |
|---|---|---|
| stdout 非 TTY（管道/重定向/钩子） | isatty 探测 | 零 ANSI、零符号重绘；纯文本 + ASCII 符号 |
| `NO_COLOR` 置位 | 环境变量 | 零 ANSI；保留 unicode 符号（形状承载层级） |
| 16 色/老 conhost | profile 探测 | SGR 语义码；unicode → ASCII 回退表 |
| `--json` | 参数 | 逐字节不变，样式层禁止接触 |

层级承载优先级：缩进/空行 > 符号形状 > 字重 > 颜色。前三层在任何降级下都完整。

## 4. 输出语法（全部输出点的规则）

1. 结构靠**字重 + 缩进 + 空行**，不画框线（框线是第 100 次观看时的噪音）
2. 颜色只落数据语义（状态/结果/优先级），不落结构（节标题用 bold 不用色）
3. 进度一律符号阵列：**子任务 1 ■ = 1 项** + 计数（`■■□ 2/3`）；任务级完成度由子任务派生（TaskSummary 无百分比字段），越界钳到 [0,total]、无子任务不显示。**不采用百分比刻度**——1■=1项 比 5 格 20% 更忠实地保留数量（percent 会把 7/12 与 8/12 压成同形）
4. 反馈行：`✓ 已创建 .trellis/ 结构`（绿✓+默认文本）；`✓ 当前任务已设为: 09-27-cli`（实体 ID bold）；`✗ 错误: 套接字路径超长`（整行红+前缀锚点）
5. 双列对齐（帮助、列表）：意图列/说明列、ID 列/状态列共享列宽（`%-*s` 或 lipgloss Place）
6. 帮助页 §14 文本内容逐字不变——样式只叠加

## 5. 组件规格（internal/ui）

> **2026-09-27 修订**：自研输入循环（raw 重绘勾选框 + 逐行读单选）手感不佳（用户实测反馈），
> 改为 Bubble Tea 生态的 `charm.land/huh/v2` 表单。旧规格保留在本文末尾「已废弃」作历史对照。

### 交互组件（huh 表单，现行）

统一用 huh v2 的表单原语，不自研输入循环：

| 调用点 | huh 原语 | 说明 |
|---|---|---|
| `ui.Checkbox`（init 平台勾选） | `huh.NewMultiSelect[string]()` | 选项初值 `.Selected(true)`；返回值即勾选的 Label |
| `ui.Select`（init 重跑菜单 / update 冲突 / 迁移 / workflow 模板） | `huh.NewSelect[string]()` | 默认项通过**先给 Value 赋默认值**实现：huh 把光标停在匹配项上，回车即取默认 |

契约（必须保持）：
- **非交互短路在构造表单之前**：`Select` 见非终端 stdin 直接返回 -1，`Checkbox` 由调用方（cli）先判定。绝不把 Bubble Tea 程序交给管道——它会接管终端。
- 取消映射：`huh.ErrUserAborted`（Esc/Ctrl-C）→ `ui.ErrCanceled`；`Checkbox` 由调用方译成 init 的「未写入任何文件」文案，`Select` 由 `chooseOption` 译成空串。
- **inline 渲染**，不进入备用屏（不传 `tea.WithAltScreen`）。
- 表单输出与输入绑定到 `App` 的流（`WithOutput` / `WithInput`），便于测试与重定向。

### 主题（huh 接本仓色板）

- 用 `huh.ThemeFunc` 从 `ui` 色板构造主题：以 `huh.ThemeBase(isDark)` 为基底，仅覆写语义字段
  （Title / SelectSelector / MultiSelectSelector / SelectedPrefix / Option / ErrorMessage /
  Next·PrevIndicator / Focused·BlurredButton），色值取 design §1 的 `LightDark` 对。
- **不用 `huh.ThemeCharm` 默认**：它的紫/品红会与 §20 一色一义打架。
- 映射：Title 与选择指示器 → accent；已选项前缀 `✓` → ok；错误 → danger；未选项前缀与描述 → muted；选中项文字 → 正文。
- 背景明暗沿用 `Env` 已探测的值（`sync.Once` 缓存），不重复探测。

### 状态反馈 helpers
- `ui.OK(w, entity, format, args...)` / `ui.ERR(w, format, args...)` / `ui.Warn(...)`：统一反馈行语法出口
- `ui.Items(done, total)`：子任务阵列渲染
- `ui.StatusPill(status)`：planning ○ / in_progress ● / completed ✓ + 语义色

### 已废弃（历史对照）

- `ui.Checkbox` 旧实现：自研 raw 模式勾选框，键位为空格/数字 1..9 切换、↑↓ 移动、
  回车确认、Esc/q/Q/Ctrl-C 取消，原地重绘（光标上移清屏重画）。
- `ui.Select` 旧实现：逐行读（不进 raw），回车 = 默认项、序号 `1..n` 或选项值直输，
  配套纯函数 `ui.ParseChoice`。
- 两者已随本轮修订删除（含 `ParseChoice` 及其单测）——解析与导航交由 huh 承担。

## 6. 文件边界与兼容

- 新增：`core/internal/ui/`（color.go / symbol.go / style.go / picker.go / select.go / feedback.go + 单测）
- 修改：`cli.go`（帮助）、`task.go`、`daemon.go`、`misc.go`（pickPlatforms 迁移）、`prompt.go`（chooseOption 迁移）、`lifecycle.go`/`init_flow.go`（反馈行）
- **不改**：`console/`（Web 控制台）、`--json` 路径、命令分发结构
- help_test.go 增加剥离 ANSI 的比对口径；新增 ui 包单测与非 TTY 回归测试
- 回滚：样式层全部收敛在 internal/ui + 少量调用点替换，revert 单个提交链即可回到素颜版

## 7. 依赖

- `charm.land/lipgloss/v2`（MIT）：仅用于人类可读输出路径；随 §10.3/§20 转正
- 预期 indirect：termenv/colorful 等 3–6 个；二进制体积增量可接受（自用工具）
