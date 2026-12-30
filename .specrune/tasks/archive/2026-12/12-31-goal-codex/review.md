# Review ledger

## Findings

### F1 · blocker · plugins/codex/src/install.mjs:694–704

Evidence: 全局文件安装保留三个子代理的旧清单。项目 A 有工作流和项目专用技能，无项目清单及 Hooks。从目录 B 运行 `status --json --dir A`，另一范围根指向 B，未报告 A 已有的技能。`install --dir A --dry-run` 和实际安装均成功，最终用户目录和 A 各有一份技能。另在 Git 子目录或嵌套工作流运行全局预览也会漏掉 Git 根的技能。违反验收 1 和 req:codex-host#codex-scope-assets。
- R1 open: 另一范围检查应使用实际的项目起点，核对客户端可见的配置。沿用现有的安装来源规则。

## Rounds

### Round 1 — 2026-12-31
Diff: 891e62eb → 86faa14b
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: 无

独立检查使用临时真实安装器复现。其余 15 项定向检查和安装器语法检查通过。协调会话核对冻结树和任务无变化。三种单独的安装和各自升级都通过隔离客户端验证。

### Fix 1 — 2026-12-31

- F1 fixed: `plugins/codex/src/install.mjs:645、694–706` 复用安装前已经解析的项目起点和 `native-command.mjs` 的可见目录列表。忽略用户目录自身的别名，保留原 Hook 规则。
  Proof: `plugins/codex/test/install.test.mjs:1315、1345` 新增指定项目和嵌套工作流场景。修正前，前者的另一范围指向 B 且 found 为空，后者从子目录预览错误成功。修正后两项及相关回归共 17 项通过。协调会话用真实 CLI 和正式 Codex 客户端核对三种情况，原候选版分别出现两个入口，修正后均在写入前停止，只保留原来的项目入口。

### F2 · major · plugins/codex/src/install.mjs:726–733

Evidence: 验收 1 包括跨范围和卸载保护。临时 A 含自定义项目技能。B 有独立项目安装，用户另有旧版文件安装。从 B 执行 `install --dir A --dry-run` 正确找到 A 的冲突，却提示运行未指定项目的 `uninstall --scope project`。只预览该建议，发现会删除 B 的三个子代理和专用技能，共享技能移除目标也为 B。没有实际执行卸载。
- R2 open: 冲突提示应引导核实实际目录和来源，避免给出可能在错误目录执行的清理命令。

### Round 2 — 2026-12-31
Diff: 891e62eb → af1d636a
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F2
Verified: F1

- F1 verified: 新增指定目录及嵌套工作流两项通过。核对三组修前与修后客户端日志，确认不再重复安装。

21 项定向检查、三个模块语法检查和差异检查通过。冻结树和任务材料未变。

### Fix 2 — 2026-12-31

- F2 fixed: `plugins/codex/src/install.mjs:732–733` 提醒核对冲突位置、来源和安装范围，保留现有 Hook 冲突说明，不再生成无项目参数的卸载命令。
  Proof: `plugins/codex/test/install.test.mjs:1319、1349` 在指定项目、嵌套目录两组冲突提示断言均先失败。修改后 9 项定向回归通过。协调会话以打包安装器从 B 指定 A 复测，第二轮诊断和预览都包含误导性命令，改后两者均只提示实际位置和核对方式。

### Round 3 — 2026-12-31
Diff: 891e62eb → dc0c1092
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F2、F1

- F2 verified: `plugins/codex/src/install.mjs:726–734` 指明实际冲突目录，要求核对来源和范围。指定目录、嵌套目录断言与三组打包日志均未再出现无项目参数的卸载命令。
- F1 verified: `plugins/codex/src/install.mjs:643–651、693–723` 从真实项目起点检查可见路径并排除用户根别名。指定项目、Git 子目录和嵌套工作流均在写入前拒绝，客户端仅列出项目入口。

独立检查通过 27 项定向测试、6 个模块语法检查和差异检查，核对三种安装、升级、线程和暂停恢复的客户端日志。协调会话复核冻结树和 8 份任务材料均未变。客户端使用脚本响应。未推断真实模型的遵循率。
