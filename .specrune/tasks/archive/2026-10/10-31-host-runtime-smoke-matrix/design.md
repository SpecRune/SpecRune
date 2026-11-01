# 真实宿主验证矩阵：技术设计

## 架构与边界

矩阵不把“测试文件存在”当成宿主可用。每个单元都记录四个维度：宿主、场景、驱动方式、证据等级。

| 证据等级 | 含义 |
|---|---|
| `host-e2e` | 真实宿主运行时加载 SpecRune 资产并触发真实事件，再观察注入/降级结果 |
| `adapter-e2e` | 真实宿主适配层由 Node 子进程加载，宿主 API 用最小假宿主替代，桥/CLI 行为真实运行 |
| `harness` | 现有模拟宿主或假桥验证编排；不能宣称真实宿主通过 |
| `static` | 文本、资产或安装契约检查；不能宣称运行行为通过 |
| `skip` | 前提不可表达或环境缺失；必须输出原因和补充验证方式 |

## 场景矩阵

| 场景 | 观察点 |
|---|---|
| no-task | 无任务时能得到 workflow 引导，不凭空创建任务，失败时不阻塞宿主 |
| active-task | 任务状态、项目 workflow 和逐轮上下文一致，能区分当前任务与全局任务 |
| identity/ticket | 宿主会话身份能传到 CLI；`task start/current` 或等价读取不落入无身份降级 |
| degradation | CLI/bridge 不可用或超时，宿主走微缓存/跳过/告警，不伪造成功上下文、不阻塞推理 |

Pi/OpenCode 复用已有真实 harness 和 parity harness；只补矩阵胶水、场景命名、输出格式及缺失断言。DSH 优先使用其真实 Node 插件入口；若无法在无桌面环境表达，则保留 adapter-e2e 或 static + 明确 skip，禁止把安装测试升级标为 host-e2e。

## 输出契约

每个场景输出一行机器可读结果，至少含：`host`、`scenario`、`level`、`state`、`reason`、`evidence`。`state` 只有 `passed`、`failed`、`skipped`。缺少前提必须是 `skipped`，不能是 `passed`。

失败输出保留宿主、场景、Node/宿主版本、关键环境变量是否设置、假桥/真 CLI 路径和 harness 原始 stdout/stderr 摘要。

## 兼容性与迁移

- 保留现有 Pi/OpenCode e2e 的 Node >=22.6 闸门和 Windows skip 语义。
- 继续隔离 `SPECRUNE_REPO`、`SPECRUNE_BIN`、HOME/USERPROFILE/DSH_HOME，禁止测试触碰真实用户数据。
- DSH smoke 不依赖真实用户 profile；若需要宿主进程，使用临时 HOME/DSH_HOME 和可检测的环境前提。
- CI 不强制安装未声明宿主；矩阵报告必须显示缺失宿主，而不是省略行。

## 备选方案

### 方案 A：统一矩阵 + 复用现有 harness，DSH 分级补齐（选定）

改动最小，直接利用已有 Pi/OpenCode 资产，同时把 DSH 的能力边界显式化。

### 方案 B：为三个宿主重写一套完全真实的桌面测试

否决。成本高、环境脆弱，且会把宿主安装问题与 SpecRune 核心回归混在一起。

### 方案 C：只增加静态断言和测试文件清单

否决。静态断言无法证明事件顺序、降级路径和实际注入产物。

## 回滚

矩阵胶水、报告格式和新增 DSH smoke 独立提交；若某宿主 harness 不稳定，可降级其证据等级为 `adapter-e2e` 或显式 `skip`，不得删除既有真实 harness 或把失败改成静默通过。
