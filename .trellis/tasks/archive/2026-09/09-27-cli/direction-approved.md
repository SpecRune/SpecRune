# 方向选定记录（Gate 文件 · huashu-design 协议）

- 日期：2026-09-27
- 任务：09-27-cli 重设计 CLI 交互样式

## 展示的三版（真实视觉稿，同内容三语法）

| 版 | 设计逻辑 | 具体风格/参照/思维 | HTML | 截图 |
|---|---|---|---|---|
| 一 | 🎲 风格轮盘（44s % 20 + 1 = 5，信息图分区） | ISOTYPE 图形统计 / Neurath–Arntz（1920s 维也纳），还原度 88%，剪影阵列→unicode 符号阵列为明示降级 | `design-demos/roulette-isotype.html` | `roulette-isotype-full.png` |
| 二 | 🏆 现实参照 | GitHub CLI 输出语法（本机 gh 2.101.0 逐字节 ANSI 实测 + cli.github.com 交叉核实） | `design-demos/benchmark-reference.html` | `benchmark-reference.png` |
| 三 | 🧠 最佳设计师 | Vercel Geist 设计语言（每屏一个 accent 落在「当下」，规则可推导） | `design-demos/designer-custom.html` | `designer-custom.full.png` |

三版共同纪律：ANSI 能力域内（无圆角/阴影/渐变）、正文 ≥14px、对比度 ≥4.5:1、含无色降级验证、「form 来自内容的哪里」均已交付。

## 用户选择原话

ask_user 应答：`{"tab":"方向选择","answer":"方向一 · ISOTYPE 版画"}`（2026-09-27）

## 选定后含义

设计系统以 ISOTYPE 方向深化：有限套色一色一义、进度=符号阵列（子任务 1■=1 项，任务级完成度由子任务派生）、平涂无框线、秩序感优先；细节数值（自适应色板、ASCII 回退表、组件规格）固化为 design.md。

> 实现期偏离：原稿「1■=20% 任务百分比阵列」在真实数据上无源（TaskSummary 无百分比字段），且 5 格刻度会压扁数量、劣于 1■=1 项；已删去百分比阵列（ui.Progress），契约与 design.md 同步。

> 注：上表的 *.png 截图不入库（见根 .gitignore 的 design-demos 规则）——它们是可再生的过程证据。同目录的 .html 已入库，用 playwright 以 1440×900 视口截图即可复原：`npx playwright screenshot file:///<abs>/<name>.html <name>.png --viewport-size=1440,900`。
