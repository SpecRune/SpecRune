# Review ledger

## Findings

### F1 · blocker · plugins/codex/src/install.mjs:634–645，plugins/codex/src/native-command.mjs:46–51,145–147

Evidence: req:codex-host#codex-native-plugin 与验收项 4 要求拦截可见项目中的第二个来源。隔离 Git 仓库根已有 .codex/hooks.json 三条模板，子目录有 .specrune/workflow.md。子目录执行裸 install 返回 0，真实 Codex hooks/list 从三条 project 变为每事件一条 project 加一条 plugin。仓库外执行 install --scope project --dir 指向该子目录也返回 0，出现六条 project。反向从已有 Hook 的仓库根给另一无关项目指定 --dir 时被误拦截。
- R1 open: 预检将最近的 SpecRune 项目根当作 Codex 配置边界，且按调用目录选择祖先。按目标项目的可见配置链检查至 Git 根，覆盖显式目录、从子目录调用、全局和独立插件入口，避免读取无关项目。

- Fix1 fixed: 以目标项目或实际调用位置为起点，识别普通仓库和工作树的 .git 标记。沿用全局清单时仍传递显式项目路径。
  Proof: plugins/codex/test/install.test.mjs:1610 修复前预览返回成功，新增插件未被拒绝。修复后同一用例通过。真实 Codex hooks/list 在默认、独立插件、指定项目三种安装尝试前后均为三个事件。plugins/codex/test/install.test.mjs:1657 另复现全局清单修复忽略项目路径的情况。

### F2 · major · plugins/codex/src/install.mjs:750–757,1125–1131

Evidence: 验收项 4 要求卸载按安装方式操作。全局原生安装后直接调用导出的 uninstall({scope:"global",scopeExplicit:true}) 抛出 plugin[verb] is not a function。将 install 的参数对象复用于卸载，即 uninstall(parse(["install","-g"]))，返回 0 并删除子代理和宿主清单，随后 plugin status --json 仍报告 installed=true、incomplete=false。
- R1 open: 编程调用的操作由调用方参数 command 决定。安装路径已显式补齐该值，卸载未补。应按真实的调用入口选择操作，并补充分离的卸载回归。

- Fix1 fixed: 安装、查询、卸载的导出入口各自指定操作，旧参数不再覆盖本次意图。
  Proof: plugins/codex/test/install.test.mjs:1633 修复前直接调用卸载时，子进程返回 1 并提示 plugin[verb] is not a function。修复后同一用例通过，并补上复用安装参数时也要实际卸载插件的断言。

### F3 · minor · plugins/codex/README.md:153，plugins/codex/src/native-plugin.mjs:84–89,214–225

Evidence: 文档称 Codex 根目录可以是目录链接。临时 CODEX_HOME 指向本机普通目录的链接时，原生默认安装预览报「Codex 插件路径不安全」。原生插件对目录链接的额外限制未交代。
- R1 open: 说明允许目录链接的具体模式，保留插件的路径检查。

- Fix1 fixed: 使用说明区分文件模式和原生插件模式的根目录链接限制。

## Rounds

### Round 1 — 2026-12-21
Diff: git diff --cached origin/feature/codex-global-host
Reviewer: independent specrune-review
Candidate: red
New: F1, F2, F3
Verified: none
Notes: 临时 HOME、CODEX_HOME 及真实 Codex CLI 验证。原生插件测试 31 项通过，另行实测出现上述边界问题。已核对清单、模板、插件事务、共享安装器与安装文档。单一 Hooks 来源和自动识别范围已落入 Codex 规格，无其它需提升的决策。完整仓库预检由协调会话核对。
Verdict: red

### Round 2 — 2026-12-21
Diff: git diff --cached origin/feature/codex-global-host
Reviewer: independent specrune-review
Candidate: red
New: F4
Verified: F1, F2, F3

- F1 R2 verified: 核对修复前的失败断言及目录选择逻辑。独立重跑真实 Codex hooks/list，嵌套项目的默认安装、独立插件、从仓库外指向项目三种操作都拒绝第二份来源，前后始终只有三条项目事件。无关项目的显式路径未被挡住，沿用全局清单修复的回归通过。
- F2 R2 verified: 核对修复前的失败断言，实际全局安装后分别调用无 command 的 uninstall 和复用 parse(["install","-g"]) 的 uninstall，两次均返回 0 并移除三个代理，真实 plugin status --json 均返回 installed=false。
- F3 R2 verified: README 已区分根目录链接。独立临时目录中，链接形式的 CODEX_HOME 在插件预览被拒绝，文件模式预览成功。

#### F4 · major · plugins/codex/src/install.mjs:636–645，plugins/codex/src/native-command.mjs:59–84

Evidence: 验收项 3 保留项目安装，req:codex-host#codex-scope-assets 要求重装幂等。对已有 .specrune/workflow.md 的项目，从目录链接连续两次执行 install --scope project --dir <链接>，第一次成功，第二次退出 1，提示目标自己的 hooks.json 重复注入。同一项目用实际路径重装成功。macOS 直接使用 /var/tmp 下的普通项目目录也能复现，实际路径会展开为 /private/var/tmp。
- R2 open: 预检把目标路径与展开后的同一个目录当作两个来源。以物理路径识别同一个受管根，保留对其他项目配置和危险文件链接的检查。补充经别名重复执行的回归。

Notes: task lint 和启用真实 Codex CLI 的 105 项安装、插件和打包入口测试通过，无跳过。F4 由额外的临时目录实测发现。当前规格覆盖单来源及幂等要求，暂无新决策需要提升。完整仓库检查由主会话核对。

Verdict: red
- Fix1 fixed: 预检按实际目录识别安装目标的别名，先校验目标，再跳过指回同一目录的重复入口。文件和跨范围的链接保护保留。
  Proof: plugins/codex/test/install.test.mjs:1669 先复现从目录链接二次安装返回 1 并错误报告已有 codex-hook。修复后从链接重装两次再从实际路径重装，三次都成功，每次均为三条事件。嵌套 Git 根、两种跨范围保护和继承全局清单的专项测试也通过。

### Round 3 — 2026-12-21
Diff: git diff --cached origin/feature/codex-global-host
Reviewer: independent specrune-review
Candidate: green
New: none
Verified: F4

- F4 R3 verified: 已对照修复前的失败断言和 install.test.mjs:1669。以隔离的用户目录、实际 Go CLI 和使用 .git 文件的工作树，先后经目录链接、实际路径及 /tmp 别名重装项目。每次查询均为项目文件模式，始终只有三条命令，从链接卸载后移除受管 Hooks。再在 Git 根放入旧 Hooks，嵌套项目的链接路径下，显式项目强制安装、裸安装及独立插件安装均正确拒绝第二个来源。

Notes: task lint、git diff --cached --check 通过。启用真实 Codex CLI 的安装器、原生插件及打包测试共 123 项通过，无跳过。另行复跑六项别名、跨范围和编程卸载等回归，F1 至 F3 的修复仍有效。安装源和互斥边界已记入 Codex 规格，未发现需要另行提升的决定。全仓门禁及最终提交由协调会话核对。
Verdict: green
