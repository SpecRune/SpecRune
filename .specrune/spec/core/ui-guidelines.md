# 样式与交互契约（`internal/ui`）

> 覆盖 req:cli-contract#cli-interaction-style 在 `core/internal/ui/` 的落地：样式出口、符号表、
> 降级矩阵、反馈行语法、编号逐行问答，以及全 CLI 共用的终端判定。
> 不覆盖：依赖选型（req:guides/quality-guidelines#build-toolchain）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

样式层有三类属性**肉眼可见但测试默认不覆盖**：降级档位、符号选择、交互读行的边界。它们坏了不会被
编译器和单元测试发现，只会等用户在真机上看见——16 色码接错一个，全套测试绿而真机上是两种语义同色；
读行循环漏判 EOF，全套测试绿而管道里挂住十分钟。所以本文件强制带签名、契约、验证矩阵与测试断言点。

---

## 职责与边界 {#scope-and-boundaries}

- `Env` 是 specrune CLI 的**唯一样式出口**。业务代码不得手写 ANSI 转义；所有含样式 token 的输出
  必须经 `Env` 的打印方法落地——降级剥离发生在出口处，直接 `fmt.Print` 到原始流会把 ANSI 漏进管道。
- **零 ANSI 的实现取「不渲染」而非「渲染后剥离」**：降级档的 token 方法直接返回原文，不依赖任何
  转义序列剥离器的完备性。
- `ui` **不反向依赖 `cli`**。终端判定只有一份：`core/internal/ui/env.go` 的 `isTerminalFile`，经
  `IsTerminal` 导出，`cli` 侧的交互判定（`stdinInteractive`）调它。判据是「句柄上能做终端操作」
  （平台文件里的 `isTerminalFD`：Windows 查控制台模式，Unix 读一次 termios），**不是字符设备位**——
  空设备（`os.DevNull`：Windows 的 `NUL`、Unix 的 dev/null）是字符设备，而 `exec.Cmd` 不设 `Stdin`
  时子进程拿到的正是它（2026-12-10 实测：detached 的 `update --yes` 因此进了交互表单并挂死）。
- **交互与否只看 stdin，不看 stdout**：全部交互入口（11 处判定点）都建立在 `stdinInteractive` 上；
  纳入 stdout 会让 `specrune update | tee` 失去交互。样式降级另看各自的输出流（`isTTY`）。
- **终端判定不改文件的 poller 状态**：描述符经 `SyscallConn` 取，不用 `f.Fd()`——后者会让同一个
  `*os.File` 之后的 deadline 失效，而 `hook-serve` 的超时正压在 stdio 的 deadline 上
  （req:core/error-handling#degradation-contract）。
- **无终端接管**：交互只做「打印一屏 + 读一行」，不进 raw mode、不进备用屏、不查询终端状态。
  这是 2026-12-14 撤回 09-27 裁决的直接结果（见 req:cli-contract#cli-style-contract）。

| 文件 | 内容 |
|------|------|
| `env.go` | `Env` 结构、探测、`resolve` 降级矩阵、三个打印出口、`isTerminalFile` |
| `style.go` | 五个语义域的固定 16 色 SGR 码 + `sgrBold`，以及 `paint` 落地 |
| `terminal_linux.go` / `terminal_bsd.go` / `terminal_windows.go` | `isTerminalFD` 的平台实现（`TCGETS` / `TIOCGETA` / `GetConsoleMode`） |
| `symbol.go` | 符号表（unicode + ASCII 两列） |
| `feedback.go` | 反馈行与进度阵列、状态药丸、`PadRight` |
| `prompt.go` | `Option`、`Prompt`、`Select`、纯函数 `parseChoice`、`ErrCanceled` |
| `help.go` | 帮助页视觉叠加 |
| `windows.go` / `other.go` | 老 conhost 开 VT（`SetConsoleMode`），非 Windows 空实现 |

---

## 签名 {#signatures}

```go
// env.go
func NewEnv(out io.Writer, environ []string) *Env              // 探测入口（只探测输出流）
func NewEnvWith(out io.Writer, styled, unicodeSymbols bool) *Env // 单测用
func (e *Env) Printf(format string, args ...any)
func (e *Env) Println(args ...any)
func (e *Env) Print(args ...any)
func (e *Env) WithWriter(w io.Writer) *Env                      // 换流不换能力判定
func IsTerminal(r any) bool

// style.go —— 全部在零 ANSI 档返回原文
func (e *Env) Bold(s string) string      // 以及 Accent / OkText / WarnText / Danger / Muted

// symbol.go
type Symbol int
const (SymOK, SymErr, SymCurrent, SymRunning, SymPlanning, SymCellDone, SymCellTodo)
func (e *Env) Sym(s Symbol) string

// feedback.go
func (e *Env) OKMark() string
func (e *Env) OK(entity, format string, args ...any)
func (e *Env) OKf(format string, args ...any)
func (e *Env) ERR(format string, args ...any)
func (e *Env) Warn(format string, args ...any)
func (e *Env) Items(done, total int) string
func (e *Env) StatusPill(status string, width int) string
func PadRight(s string, n int) string

// prompt.go
var ErrCanceled = errors.New("交互已取消")                        // 由 cli 的 init 一屏预览产生
type Option struct{ Label, Value string }
type Prompt struct{ File *os.File; Lines *bufio.Reader }          // 判可交互 + 读行，必须同源
func (e *Env) Select(p Prompt, message string, items []Option, defaultIdx int) int
func parseChoice(line string, n, defaultIdx int) (int, bool)      // 纯函数，单测锚点

// help.go
func (e *Env) StyleHelp(text string) string
```

---

## 降级矩阵 {#degradation-matrix}

`core/internal/ui/env.go` 的 `resolve`：

| 条件 | `styled` | `unicode` | 说明 |
|------|:--:|:--:|------|
| stdout 非 TTY | false | false | 零 ANSI + ASCII 符号 |
| `NO_COLOR` 置位 | false | **true** | 层级由**形状**承载，不因去色而塌成一行 |
| `TERM=dumb` | false | false | |
| `CLICOLOR_FORCE=1`/`true` | true | 不变 | 显式要求穿透管道 |
| `SPECRUNE_ASCII=1` | 不变 | false | 手工强制 ASCII，供老 conhost 兜底 |

```go
styled         = (tty || force) && !noColor && !dumb
unicodeSymbols = tty && !dumb && env["SPECRUNE_ASCII"] == ""
```

- **`NO_COLOR` 优先级高于 `CLICOLOR_FORCE`**（no-color.org 惯例）。
- `NO_COLOR` **不改变符号集**——这是设计选择不是疏漏：色是装饰，形状是信息。
- `--json` 路径**根本不经过本包**（调用侧保证，见 `core/internal/cli/cli.go`）。

### 16 色：不探测 profile、不探测背景

五个语义域落到固定 SGR 码（`style.go` 的 `sgrAccent`/`sgrOK`/`sgrWarn`/`sgrDanger`/`sgrMuted`），
`styled` 档就是「码 + 原文 + `ESC[m`」。因此：

- **没有降采样这一步**：不再按 color profile 把真彩降到 256/16 色，出口写什么终端就收什么。
- **没有背景明暗探测**：16 色的最终颜色由终端主题决定，深浅背景各自可读；旧实现的 OSC 查询
  （唯一一处「读用户输入」）随之删除。
- **断言可写死字节**：同一句测试在 Windows / Linux / CI 结论一致，不再需要 `t.Setenv("COLORTERM", …)`
  钉 profile（req:guides/testing-guidelines#terminal-and-render）。

---

## 验证与错误矩阵（交互路径） {#validation-error-matrix}

| 条件 | 行为 |
|------|------|
| `Select` 的 `items` 为空 | 返回 `-1`，不打印空列表 |
| `Select` 的 `File` 非真实终端（管道、文件、空设备）或 `Prompt` 为零值 | 返回 `-1`，**不打印任何东西**，绝不挂住等输入 |
| `Select` 的 `defaultIdx` 越界 | 归一到 `0` |
| 回答为空行 | 取默认项 |
| 回答为 `1..n` | 取对应下标（编号从 1 起，前后空白忽略） |
| 回答越界或非数字 | 重问并提示区间；连续 3 次无效 → 放弃（返回 `-1`） |
| 读行遇到 EOF / Ctrl-D | 补一个换行后返回 `-1`（`init` 预览另有 `q` 显式取消） |
| `Sym` 收到表外取值 | 返回空串，不 panic |
| `Items` 的 `total <= 0` | 返回空串 |
| `Items` 的 `done` 越界 | 截断到 `[0, total]` |
| `StatusPill` 收到未知状态 | 无图标、整行 muted |

**`ErrCanceled` 不由本包产生**：`init` 的一屏预览（`core/internal/cli/init_preview.go`）在 EOF、`q`、
子提示断流三处返回它，cli 侧据此打印「已取消，未写入任何文件」。文案由调用方决定，`ui` 只提供值。

---

## 正例 / 基例 / 反例 {#examples}

**正例**——反馈行带实体名：

```go
ui.OK("backend-spec", "已创建任务")   // → ✓ 已创建任务: backend-spec（实体 bold）
```

**基例**——实体不在行尾，自由形态：

```go
ui.OKf("%s（原为: %s）", new, old)
```

**反例**——业务包绕过样式层手写 ANSI：

```go
// 错：非 TTY 下这段会把转义序列写进管道
fmt.Fprintf(a.Stdout, "\x1b[32m✓\x1b[0m 完成\n")

// 对
a.ui().OK("", "完成")   // App.ui() 返回绑定 Stdout 的 *ui.Env（cli/cli.go）
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|------|--------|------|
| 符号表完整性 | `Symbol` 常量数 == `symbolTable` 行数，两列非空 | `symbol_test.go` / `TestSymbolTableCompleteness` |
| 降级矩阵 | 每行条件 → `styled` / `unicode` 布尔 | `env_test.go` / `TestResolveMatrix` |
| 16 色码 | 五语义域各自的 SGR 逐字节写死、互不相同、不含 `38;2;`/`38;5;` | `color_test.go` / `TestSemanticColorMapping`、`TestSemanticColorsDistinct` |
| 零 ANSI 档 | 六个 token 返回原文；空串不产生孤立转义 | `color_test.go` / `TestZeroANSITokensArePlain`、`TestPaintLeavesEmptyAlone` |
| 终端判定 | 空设备（`os.DevNull`）、普通文件判非终端；真终端判为终端那一侧走真机手测（req:guides/testing-guidelines#assertion-choice） | `env_test.go` / `TestIsTerminalRejectsCharacterDevices` |
| 终端判定不动 poller | 判定之后 `os.Pipe` 的读 deadline 仍生效；只在 unix 编译，Windows 的匿名管道不支持 deadline | `terminal_unix_test.go` / `TestIsTerminalKeepsDeadlineWorking` |
| 编号语义 | 空行取默认、`1..n` 映射、越界与非数字无效 | `prompt_test.go` / `TestParseChoice` |
| 非交互短路 | 非终端 `*os.File` 与零值 `Prompt` 都返回 `-1` **且零输出** | `prompt_test.go` |
| 反馈行 | **剥离 ANSI 后**与期望文本逐字节一致 | `color_test.go` 的 `TestFeedbackLines` |
| 帮助页叠加 | 剥离 ANSI 后与原文逐字节一致 | `help_test.go` |

真终端里的按键与读行路径无法在单测里表达（需要真控制台），走手测：`specrune init`（连续回车、
非法输入、Ctrl-D）、`specrune workflow`（无 `--template`）、`specrune update`（造冲突文件）。

---

## 反例对照：一次问答只能用一只读取器 {#single-reader}

```go
// 错：同一个 *os.File 上再开一只 bufio.Reader
idx := ui.Select(ui.Prompt{File: stdin, Lines: bufio.NewReader(stdin)}, …)

// 对：借用 cli 进程内唯一那份读取器（cli/prompt.go 的 prompt()）
func (a *App) prompt() ui.Prompt {
    f, ok := a.Stdin.(*os.File)
    if !ok { return ui.Prompt{} }          // 不是 *os.File：Select 直接 -1
    return ui.Prompt{File: f, Lines: a.lineReader()}
}
```

三条随之而来的纪律：

1. **先开的 reader 会把粘贴进来的多行一起吞进自己的缓冲**，后开的那个从此永远等不到数据——
   表现为「粘贴三行答案，界面只处理第一行，然后挂住」。所以 `Prompt` 把 `File` 与 `Lines` 绑成
   一个参数，调用方无法只传其中一半。
2. **`File` 决定能不能交互，`Lines` 决定怎么读**：非 `*os.File`（管道、测试注入）时零值 `Prompt`
   让 `Select` 直接返回 `-1`，连提示符都不打——这是「调用方兜底」语义的前提。
3. **别把「我以为测不了」写进注释当理由**。读行需要真终端、编号解析不需要——纯函数 `parseChoice`
   已被表驱动测试钉死，剩下的边界在 `## 验证与错误矩阵` 里逐条登记。

---

## 其他约定 {#other-conventions}

- **语义色只能落五种**：正文默认色，强调/bold，成功、注意、错误、弱化各一。新增语义先问「属于哪个
  既有域」，不要加第六个色相——「一色一义，绝不复用」是本体系的立身点。
- **样式方法返回的串不能直接拿去补齐**：着色后的串混着 ANSI，按 rune 数补空格会数错。`StatusPill`
  的做法是**先补齐再着色**。宽度补齐统一走 `ui.PadRight`（按 rune 计）。
- **`--json` 路径禁止经过本包**。
- 新增符号只在 `symbol.go` 加一行，**两列都必须非空**，完整性由测试锁死。
- **`Prompt` 的 `Lines` 不得由 ui 自己创建**：见 `## 反例对照：一次问答只能用一只读取器`。
