# 方向选定记录（Gate 文件 · huashu-design 协议）

- 日期：2026-09-27
- 任务：09-27-web 重设计 Web 控制台界面

## 展示的三版（真实视觉稿，同内容三语法，数据全部来自控制台真实 API）

| 版 | 设计逻辑 | 具体风格/参照/思维 | HTML | 截图 |
|---|---|---|---|---|
| 一 | 🎲 风格轮盘（54s % 20 + 1 = 15，网页分区） | #15 实用主义彩虹分类文档 / Tailwind CSS Docs 语系（还原度 98%） | `design-demos/roulette-rainbow-docs.html` | `roulette-rainbow-docs.png` / `-full.png` |
| 二 | 🏆 现实参照 | Linear web app（linear.app 生产 CSS 一手抓取核实） | `design-demos/benchmark-linear.html` | `benchmark-linear.png` / `-full.png` |
| 三 | 🧠 最佳设计师 | Giorgia Lupi（Pentagram）· 把 CLI ISOTYPE 版画语言翻译到 Web | `design-demos/designer-lupi-isotype.html` | `designer-lupi-isotype.png` / `-full.png` |

对照基线：`design-demos/baseline-current.png`（改造前现状）。

三版共同纪律：正文 ≥14px、对比度 ≥4.5:1、无 emoji 图标、文案全部取自 `.trellis/tasks/09-27-web/research/api-*.json` 真实数据、布局骨架互异（左栏文档架 / 顶部导航 app 流 / 刊头对开版式）、「form 来自内容的哪里」均已交付（各 HTML 底部注释）。

## 用户选择原话

ask_user 应答：`{"tab":"方向选择","answer":"一 · 彩虹文档版"}`（2026-09-27）

## 选定后含义

以方向一深化：Tailwind Docs 语系的三栏骨架（左板块导航 + 阅读列 + 快照宽幅专区）、六板块六分类色相（色只落标记/表头条/徽章，不大面积铺）、Slate 灰阶 + Sky 蓝；深色策略按该版注释（Slate 深阶换底、分类色上移一档保对比度）。方向二的「刻度阵列」与方向三的「与 CLI 同盘墨色」不在本任务范围内，留作后续演进的语料。
