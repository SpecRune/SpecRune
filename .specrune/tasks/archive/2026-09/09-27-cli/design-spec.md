# specrune CLI 交互样式 · 设计 spec（三方向共同输入）

> 本文件是三个设计方向 subagent 的唯一共同输入。三版互不参考、独立工作、只看本 spec。

## 1. 产品是什么

specrune 是一个 spec-driven 开发工作流 CLI（Go 编写，单二进制），管理「任务全生命周期」：`task create → start → finish → archive`，配套守护进程、Web 控制台、历史会话检索（mem）。它是给 **AI 编码代理和人** 共用的工具：AI 读它的结构化输出（`--json`、上下文编译），人每天在终端里盯着它的每一条输出工作。

## 2. 受众与场景

- **人**：开发者，在 IDE 旁的终端里使用；一天交互几十次（建任务、切任务、看状态、检索历史）。扫读速度和「一眼可辨的状态」是核心诉求。
- **AI 代理**：读 JSON 和纯文本输出。**机器输出契约不可破坏**——样式只作用于人类可读输出。
- 环境：Windows Terminal / macOS Terminal / Linux 终端，深浅色主题都有；还有老式 conhost（ANSI 支持不全）和管道重定向（必须无 ANSI）。

## 3. 核心信息板块（三版必须覆盖同样内容）

每个方向产出一页 HTML，内含**三个模拟终端窗口**（纵向排列，窗口间留间距），内容如下（文案照抄，不得改写）：

### 窗口 A：`specrune --help`（节选改版）

```
$ specrune --help
specrune — spec-driven workflow for AI coding agents

常用意图速查（我想做 X → 用哪条命令）:
  看当前绑定的任务         task current
  开始/切换任务            task start <任务>
  建一个新任务             task create "<标题>" --description "<描述>"
  查历史会话               mem search <关键词>
  看守护进程状态           daemon status

命令:
  task      任务全生命周期管理（create/start/current/finish/list/archive…）
  session   会话记录与 journal
  mem       历史会话检索
  context   会话上下文输出与编译
  daemon    守护进程（start/stop/status/logs）
  console   启动只读 Web 控制台
  init      在当前目录建立 .trellis/ 结构
  update    把模板更新到当前版本（三向合并）

通用:
  --json     以 JSON 输出（在支持的子命令上）
  --repo <路径>  指定仓库根
  version    打印版本
  help       显示本帮助
```

（这是节选——真实帮助有 90 行，方向稿只需体现层次处理手法。）

### 窗口 B：`specrune task list` + `task show` 输出

```
$ specrune task list
活跃任务 (1):
  09-27-cli        in_progress   40%  重设计 CLI 交互样式

已归档 (2):
  09-27-bootstrap-prd   completed   引导任务 PRD
  09-26-specs-check     completed   规格引用校验

$ specrune task show 09-27-cli
重设计 CLI 交互样式
  目录:     .trellis/tasks/09-27-cli
  状态:     in_progress
  优先级:   P1
  负责人:   Jia Sui
  创建:     2026-09-27
  子任务:   3 (1/3 完成)
```

### 窗口 C：init 平台勾选交互 + 状态反馈

```
$ specrune init
选择要初始化的平台（空格或数字切换，↑↓ 移动，回车确认，Esc 取消）：
> [x] pi        Pi 扩展 + 代理/技能资产（.pi/）
  [ ] opencode  OpenCode 插件（.opencode/plugins/specrune.ts）

✓ 已创建 .trellis/ 结构
✓ 当前任务已设为: 09-27-cli
✗ 错误: 套接字路径超长（108 字节上限），请配置短路径
```

## 4. 情感基调与气质关键词

可信、克制、工程感、低噪音、扫读友好。**不要**营销页的花哨；这是每天看几百次的工具，任何过度的装饰在第 100 次观看时都会变成噪音。参考气质域：优秀的开发者工具（版本管理、构建工具）输出。

## 5. 输出格式与尺寸（三版必须统一）

- 单文件 HTML（内联 CSS，无外部依赖、无图片、无 JS 框架），文件存到指定路径。
- 视口 1440×900，截图即交付。页面底色与终端窗口 chrome 自定，但**三个终端窗口的内容排版是主角**。
- 终端内容用等宽字体栈：`ui-monospace, "Cascadia Code", "JetBrains Mono", Menlo, Consolas, monospace`。中文回退 `"Microsoft YaHei", "PingFang SC", sans-serif`。
- 字号 ≥14px（可读性硬底线），对比度 ≥4.5:1。
- 需要表达「颜色」时用真实色值（这是给 ANSI 色板定方向的稿子）；同时每个方向必须给出**无色降级版**的一小段示例（同一窗口内容去掉颜色后的样子，证明无色仍可读）。

## 6. 已知约束

- ANSI 只有前景色/背景色/bold/dim/italic/下划线/反色——**没有**自由定位、圆角框、阴影、渐变。设计语言必须在「ANSI 能力域」内成立，HTML 稿里不得使用 ANSI 做不到的效果（圆角卡片、阴影、渐变、比例字体混排）来做视觉欺骗。窗口 chrome（标题栏）是示意，不算在内。
- 状态语义色需要覆盖：成功（ok）/进行中（accent）/警告（warn）/错误（danger）/弱化文本（muted）/高亮（emphasis）。
- 中文与英文、全角与半角混排是常态（命令是英文、描述是中文）。
- 符号系统建议从 unicode 终端安全集里选：`✓ ✗ → · ● ○ ■ □ ▸ ─ │ ┌ └` 等（注意老 conhost 兼容性，关键符号要有 ASCII 心智替代）。

## 7. 图片需求

无。纯排版与色彩，不取任何图片素材。

## 8. 视觉母题假设（供起点，方向可自己推翻并给出更好的）

specrune 的核心是「任务生命周期路径」：create → start → finish → archive。候选母题：三态状态符号系统（planning/in_progress/completed 的统一符号语言）、树状层级（任务/子任务、按月归档）、路径感（spec-driven 的引导线）。**每个方向必须在交付时写一句「form 来自内容的哪里」**——答不出说明在套模板。
