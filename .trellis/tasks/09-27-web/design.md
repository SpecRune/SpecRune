# design.md · Web 控制台视觉系统（彩虹文档版）

> 方向已由用户选定（`direction-approved.md`），本文把选定方向精确化为可实现的设计系统。
> 行为契约见需求规格 §18/§18.5；本文负责 token、映射表、布局规格与实现边界。

## form 推导

1. **叙事角色**：控制台是「仪器面板续篇」——每个板块是一格读数，不是叙事流。
2. **观众距离**：1m 桌面显示器，5–30 秒扫读；正文 14px、数据等宽 12.5–13px。
3. **视觉温度**：明亮、清晰、工具书感；Tailwind Docs 的「分类色相即目录」是唯一装饰性表达。
4. **容量估算**：12 个板块 → 左导航承载「找」，阅读列承载「读」，快照专区承载「查」；归档/规范默认折叠截断。
5. **视觉母题**：**色相 = 规格流水线阶段**。仓库→任务→规范→注入→会话→子代理六段各占一个专属色相，左导航的色点序列就是流水线目录；快照区的琥珀 unstable 徽章阵列是全页唯一「不对劲」信号源。**form 来自内容的流水线分段。**

## 1. 设计 token（浅色为基，深色整组反转）

```css
/* 中性 */
--bg:#ffffff; --bg-soft:#f8fafc; --bg-sunken:#f1f5f9;
--fg:#0f172a; --fg-soft:#64748b; --fg-faint:#94a3b8;
--border:#e2e8f0; --border-strong:#cbd5e1;
/* 交互（文字级 accent 用 sky-600 保证 4.5:1；装饰标记可用 sky-400） */
--accent:#0284c7; --accent-mark:#38bdf8; --accent-soft:#e0f2fe;
/* 语义状态 */
--ok:#15803d; --ok-soft:#dcfce7;      /* completed / stable */
--warn:#a16207; --warn-soft:#fef9c3;  /* planning / unstable（琥珀阵列）*/
--danger:#b91c1c; --danger-soft:#fee2e2; /* 上下文 0 条 / 错误 */
/* 字体 */
--sans: Inter, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
--mono: "JetBrains Mono", ui-monospace, Consolas, "Liberation Mono", monospace;
```

深色（prefers-color-scheme: dark）：`--bg:#0f172a; --bg-soft:#1e293b; --bg-sunken:#273449; --fg:#e2e8f0; --fg-soft:#94a3b8; --fg-faint:#64748b; --border:#293548; --border-strong:#3b4a63;` 交互与语义色整体上移一档（accent #38bdf8 / ok #4ade80 / warn #facc15 / danger #f87171，soft 改 15% 透明度同色相底）。

## 2. 板块分类色（色相即目录）

| 板块 | 色相 | mark（浅/深） | 文字级用色（浅/深） |
|---|---|---|---|
| 仓库 | 紫 | `#a855f7` / `#c084fc` | `#7e22ce` / `#d8b4fe` |
| 任务 | 蓝 | `#38bdf8` / `#7dd3fc` | `#0369a1` / `#7dd3fc` |
| 规范文件 | 青 | `#14b8a6` / `#2dd4bf` | `#0f766e` / `#5eead4` |
| 注入快照 | 橙 | `#f97316` / `#fb923c` | `#c2410c` / `#fdba74` |
| 会话指针 | 绿 | `#10b981` / `#34d399` | `#047857` / `#6ee7b7` |
| 子代理 | 粉 | `#ec4899` / `#f472b6` | `#be185d` / `#f9a8d4` |

**色相纪律**：分类色只允许出现在——① 板块标题前的 10px 方块 mark；② 表头下缘 2px 细条；③ 左导航色点与当前区高亮描边；④ 徽章底/字（用上表文字级色）。禁止大面积铺底、禁止渐变（保留页头下缘一条 2px sky→cyan 渐变细条作为唯一品牌常量）。

## 3. 状态徽章

| 状态 | 底（浅） | 字（浅） | 形状 |
|---|---|---|---|
| planning | `--warn-soft` | `--warn` | 圆角胶囊 11.5px/600 |
| in_progress | `--accent-soft` | `--accent` | 同上 |
| completed / done | `--ok-soft` | `--ok` | 同上 |
| stable | `--ok-soft` | `--ok` | 小号胶囊 |
| unstable | `--warn-soft` | `--warn` | 小号胶囊（琥珀阵列成员）|
| 上下文 0 条 | `--danger-soft` | `--danger` | tag |
| 上下文 N 条 | `--ok-soft` | `--ok` | tag |

## 4. 布局规格

```
header（sticky，56px）：品牌名+版本 | 守护进程状态点+文案 | 实时开关 | 刷新
  └ 页头下缘 2px sky→cyan 渐变细条
body：grid [248px | minmax(0,1fr)]，max-width 1440 居中
sidebar（sticky，自身滚动）：
  「板块导航」小节题 + 10 个锚点项（色点 + 名称 + 可选计数）
  当前区：左侧 2px 分类色描边 + bg-sunken 底
  底部：连接信息卡（127.0.0.1:7717 · 协议 v1 · 服务器时间）
main（padding 24px）：
  警告条（琥珀）
  概览（4 统计卡，auto-fit minmax(170px,1fr)，卡左上角板块 mark）
  仓库（标题行：mark+标题+计数）[仓库列表 300px | 仓库详情 1fr]
  任务 / 规范文件 / 会话指针 / 子代理：标题行 + panel 表格
  注入快照（宽幅专区）：标题行 + 工具条（diff 选择 + 稳定/漂移计数徽章）+ 全宽表格
窄屏 <900px：sidebar 转顶部横排滚动锚点；仓库区并单列。
```

- 可点击行（任务/规范/会话/子代理）hover `--bg-sunken`，展开区 `--bg` 底 + 虚线上缘（沿用现范式）。
- 表头 sticky，`--bg-sunken` 底 + 板块色 2px 下缘条。
- markdown 正文样式沿用现有 `.md` 全套（字号随新 token 微调），转义模型不动。

## 5. 120% 细节（本版签名）

**「色相即目录」**：左导航七项的色点序列 = 规格流水线的可视化目录；快照区标题行右侧常驻「N stable · M unstable」计数徽章，与表内琥珀 unstable 徽章阵列互相印证——警告条的数字因此有了实体阵列可指。

## 6. 实现边界

- 只动 `web/src/`（styles.css 全量重写；app.ts 模板字符串与挂载结构；index.html 如需 meta）与构建产物 webroot；Go 侧零改动。
- 不新增端点、不改 API 键名、不动 §18.2 转义模型、不引 URL 路由、不引弹层。
- mockup 里的 `<details>` 展开是演示态；实现保留既有 JS 状态机（openTask/openSpec/… 三态渲染），只换皮。
- mockup 的「服务器时间」「快/照保留」等演示文案仅在数据已有来源时落实现（服务器时间可取 status 响应时间戳；无来源的字段不造）。
