# 设计

## 边界与数据流
Doctor 调用局部 doctorCodexInstallation，再走原有任务与技能检查。Codex 检查在 tasks 读取之前，因此缺 tasks 不会吞掉诊断，也不改现有技能路径的缺 tasks 行为。新增文件 doctor_codex.go 存放所有 Codex 预检，CLI 仅更新 help；不变更命令参数或结果结构。

ConfiguredPlatforms(root)[codex] 或 hasSpecRuneCodexHook(raw) 触发。使用编码 JSON 的 map/数组结构，复用 isSpecRuneCodexCommand。预期事件与 matcher 从内嵌 HooksJSON 取，排序事件保证稳定输出。必要结构/缺命令/type 错误为 errors；matcher 与模板不一致为 warnings（不做正则等价判断），重复/额外自有注册告警。用户命令原样忽略。

exec.LookPath(specrune) 只查当前 PATH，不执行子进程；所有分支保留静态范围/宿主信任提示。--fix 不传入 Codex 检查。缺命令提示修复 PATH；注册错误提示对照项目 Hook 与 specrune init --codex/update 的安装流程，绝不自动运行修复。

## 备选方案
- 新增 doctor --platform 或独立命令：现有安装物检查已自动运行，额外开关会让默认 doctor 漏掉问题。
- 仅凭 .codex 存在：误认用户自有目录。
- 执行 Hook/读全局信任：有副作用且静态结果不能代表宿主环境。
- Go 正则模拟 Codex matcher：存在引擎/语义差异；本项按模板漂移告警，保留用户定制。

## 兼容与回滚
未安装 Codex 不新增输出；已安装的健康项目增加一个 warnings 提示，沿用 warnings 退出 0。没有 schema、依赖、持久化或全局配置变化。回滚本项提交恢复原 doctor 行为。
