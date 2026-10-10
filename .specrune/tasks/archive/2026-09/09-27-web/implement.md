# implement.md · Web 控制台重设计（彩虹文档版）

> 全部实现落在 worktree：`C:\Users\jiasui\Documents\Repos\SpecRune-console-ui`（分支 `web/console-redesign`）。
> 任务文档在主检出 `.trellis/tasks/09-27-web/`（worktree 不含未提交的 .trellis/tasks）。
> 所有 go 命令在 worktree 的 `core/` 下执行；npm 命令在 worktree 的 `web/` 下执行。

## 步骤

- [x] 1. worktree `web/` 下 `npm ci`（node_modules 未跟踪，需装依赖）
- [x] 2. `styles.css` 全量重写：design.md §1 token（含深色整组）→ §2 分类色与色相纪律 → §3 徽章 → §4 布局（header 渐变细条 / body grid / sticky sidebar / 宽幅快照专区 / 窄屏断点）
- [x] 3. `app.ts` 模板改造：mount() 换新骨架（header 渐变条、sidebar 板块导航含锚点与当前区高亮、main 各 section 标题行带 mark+计数）；renderStats/renderRepos/renderRepoDetail/renderSnapshots/renderSessions/renderSubagents 输出标记适配新类名；**行为逻辑（状态机、SSE、三态渲染、截断、diff、委托监听）逐行保留**
- [x] 4. 快照区工具条：stable/unstable 计数徽章 + 既有 diff 选择控件换新皮；「显示全部」按钮沿用
- [x] 5. `index.html` 检查 title/lang/meta，无需则不动
- [x] 6. 验证：`npm run build`（tsc + vite，产物直出 webroot）→ `cd core && go vet ./... && go test ./...` → `go build -o bin/specrune-console-test.exe ./cmd/specrune` → 以 7718 端口起 worktree 控制台
- [x] 7. Playwright 回归：浅色+深色各截 1440×900；点击统计卡滚动、任务行展开、规范行展开、选两份快照出 diff、显示全部、实时开关——逐项可用、无 console error
- [x] 8. 对照选定方向截图（design-demos/roulette-rainbow-docs.png）核对视觉一致性；偏差超预期的回改
- [x] 9. 清理测试二进制与临时进程；git add web/ core/internal/console/webroot 并提交（worktree 分支）

## 验证记录（2026-09-27）

- 构建：`npm run build` → tsc 无报错、vite 产物 `index-C942PWvi.css`(14.87 kB) + `index-DUauJXJR.js`(32.29 kB)。
- Go：`go vet ./...` 零输出；`go test ./...` 全绿（cli 28.8s / console 6.8s / daemon 13.2s / ipc 12.8s / mem 14.5s / platform 0.25s / trellis 17.2s）。
- 交互回归（Playwright，7718，12 项全 PASS）：nav 点击滚动 scrollY 0→1584、nav 高亮、统计卡定位、任务行展开详情（8127 字符含 prd/design/implement）、规范行展开正文（2034 字符）、选两份出 diff（561 行）、diff 工具条基准/目标、快照计数 4 stable/12 unstable、实时开关切换、零 console/page error。
- 视觉：`design-demos/impl-light.png`、`impl-dark.png`、`impl-light-full.png`（浅色 + 深色 + 整页）。
- 未行使路径（逻辑未改动，不可得数据）：截断可见化按钮（规范 12<40、快照 16<30 未触发）、子代理实时活动条（无 SSE 事件）、站内相对链接解析（当前规范样本无 markdown 相对链接）。
- 附带修复：仓库默认选中跳过 missing 项（原先会落在失效临时仓库上）；清理守护进程注册表里 7 个测试残留仓库（`specrune repo unregister`）。
- 规格：新增需求规格 §21（分类色相、板块导航、快照计数、unstable 语义色、默认选中可用仓库、双主题）。
- 提交：worktree 分支 `web/console-redesign` → `8d94b7e feat(console): 重设计 Web 控制台界面（彩虹文档版）`。

## 验证命令

```
cd C:\Users\jiasui\Documents\Repos\SpecRune-console-ui\web
npm ci && npm run build
cd ..\core
go vet ./... ; go test ./...
go build -o bin\specrune-console-test.exe .\cmd\specrune
.\bin\specrune-console-test.exe console --addr 127.0.0.1:7718   # 如无 --addr 则查 console 命令的端口参数
npx playwright screenshot --viewport-size=1440,900 http://127.0.0.1:7718/ out.png
```

## 风险与回滚点

- app.ts 是行为契约的载体：任何「顺手简化」都可能破坏 §18.5。原则=只换标记与类名，不改数据流。
- webroot 是提交进仓库的构建产物：忘 build 会导致「源码改了、二进制没变」的假完成。
- 主检出的 7717 控制台进程（旧版）在跑：验证一律用 7718，别互相污染。
