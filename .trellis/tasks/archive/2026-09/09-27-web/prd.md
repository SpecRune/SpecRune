# 重设计 Web 控制台界面

## Goal

在保持 §18 / §18.5 只读契约与全部既有行为的前提下，把 console Web 页面从「通用亮色 dashboard」重设计为有明确视觉语言的控制台：六板块分类色相即目录（色相 = 规格流水线阶段）、左板块导航 + 阅读列 + 快照宽幅专区的文档式骨架、深浅双主题。价值：控制台是「代理在干什么」的黑匣子，每天瞟十几次；分类色导航降低「找板块」成本，徽章/刻度体系统一「一眼回答哪里不对劲」。

## 已定决策

1. **视觉方向（2026-09-27）**：三方向真实稿评审后选定「一 · 彩虹文档版」（Tailwind Docs 语系），见 `direction-approved.md`。
2. **改造范围（2026-09-27）**：纯前端（`web/src/`），Go 侧零改动；实现落在 worktree `web/console-redesign` 分支（`C:\Users\jiasui\Documents\Repos\SpecRune-console-ui`）。
3. **零 npm 运行时依赖维持（2026-09-27）**：vanilla TS，不引框架、不引 CSS 库；字体系统栈兜底（Inter/JetBrains Mono CDN 允许但不可依赖）。

## Requirements

### R1 视觉系统（design.md 为唯一权威）

- 设计 token：Slate 灰阶 + Sky 蓝交互色；六板块分类色（仓库紫/任务蓝/规范青/快照橙/会话绿/子代理粉），色只落板块标记、表头细条、focus 态、徽章底，不大面积铺。
- 状态徽章一色一义：planning 琥珀 / in_progress 蓝 / completed 绿 / stable 绿 / unstable 琥珀 / 上下文 0 条 红。
- 深浅双主题跟随 `prefers-color-scheme`，token 化切换；对比度两套均 ≥4.5:1。

### R2 信息架构

- 左侧固定板块导航（锚点滚动定位，当前区高亮），移动端/窄屏折叠为顶部横排。
- 注入快照区升格为宽幅专区：工具条（diff 选择 + 稳定/漂移计数）+ 全宽表格。
- 统计卡、仓库区、任务表、归档折叠、规范表、会话指针、子代理（实时活动条 + 空态表）全部保留。

### R3 行为契约（逐条回归）

- §18：行内展开三态（加载中/失败/详情）、markdown 转义模型、站内相对链接解析、1MB 截断标注。
- §18.5：统计卡滚动定位、活跃任务面板行内展开、截断可见化（显示全部按钮 + 计数）、子代理活动条点击定位。
- 只读边界、SSE 实时刷新 + 磁盘直读回退、实时开关。

### R4 工程约束

- `npm run build`（tsc --noEmit + vite build）通过，产物直出 `core/internal/console/webroot`。
- `cd core && go vet ./... && go test ./...` 全绿（端点测试锁 API 契约不受影响）。

## 验收标准

1. worktree 内 `npm run build`、`go vet`、`go test` 全绿。
2. Playwright 截图（浅色 + 深色 ×1440×900）人工核对与选定方向一致；无布局破碎。
3. 点击回归：统计卡滚动、任务行展开详情、规范行展开正文、快照选两份出 diff、「显示全部」按钮、子代理活动条定位——逐项可用。
4. 站内链接（规范正文相对链接）仍为站内跳转，无 404 导航。

## 验收记录（2026-09-27，归档时补记）

- **AC1 ✅ 独立复跑**：`web/` 下 `npm run build` 通过，产物哈希与已提交件完全一致（`index-C942PWvi.css` / `index-DUauJXJR.js`）——构建可复现，工作区未被弄脏；`cd core && go vet ./... && go test ./...` 全绿。
- **AC2 ✅ 独立核对**：本会话直接查看 `design-demos/impl-light-full.png` 与 `impl-dark.png`——浅/深两套骨架完整、左导航分类色点与状态徽章一色一义、快照专区宽幅布局成立、无破碎。
- **AC3 / AC4 ⚠️ 由实现会话覆盖，本会话未独立复跑**：见 `implement.md`「验证记录」——Playwright 回归 12 项全 PASS（nav 滚动与高亮、统计卡定位、任务行展开 8127 字符、规范行展开 2034 字符、两份快照 diff 561 行、实时开关、零 console/page error）。
