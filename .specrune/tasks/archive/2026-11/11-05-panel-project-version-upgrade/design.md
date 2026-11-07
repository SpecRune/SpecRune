# 设计：面板项目版本显示与一键升级

## 架构与边界

三层改动，全部在 `plugins/dsh/panel/` 内，CLI 与宿主桥（plugin.js）零改动：

| 层 | 文件 | 改动 |
|---|---|---|
| 路由 | `lib/index.js` | projects 响应加 `version` 字段；新增 update-check / update 两条路由 |
| 客户端 | `lib/client.js` | api 两个方法；卡头徽标 + 升级按钮；升级 Modal；判定缓存 |
| 测试 | `test/` | 源码级回归断言（对齐 source.test.mjs 模式） |

## 数据契约

### 1. `GET /specrune/projects`（改）

响应项增加 `version`：静态读 `join(dir, ".specrune", ".version")`，读不到留
`null`（与 hasSpecrune 同口径：非项目不显示）。列表路由读文件零 spawn 成本。

### 2. `GET /specrune/project/update-check?repo=`（新）

跑 `specrune update --dry-run -y`，解析 stdout 判定：

```
{ status: "latest" | "upgradable" | "unknown", summary?: string }
```

- 含「已经是最新的」→ `latest`
- 含「这将升级：」→ `upgradable`，summary 取该行（`v0.7.3 → v0.9.1`）
- 两者都不匹配 / 退出码非 0 / spawn 异常 → `unknown`（error 字段带原因）

文案耦合是已知脆弱点：解析失败降级 unknown，**不回退字符串比对**（会复活
幽灵提示）。CLI 文案变更的表现是提示静默消失，不会显示错误状态。

### 3. `POST /specrune/project/update?repo=`（新）

跑 `specrune update -y -n`（非交互确认 + 冲突另存 `.new`，不覆盖用户改动），
一次性收集返回：

```
{ exitCode, out, err }   // 失败时前端展示 err + exitCode
```

超时预算：现有 `SPAWN_TIMEOUT_MS = 15_000` 硬编码在 runExe 内，update 含
备份与多文件写入，冷缓存可能超。给 `run`/`runExe` 加可选 timeout 参数
（默认不变），update 路由传 120s，update-check 传 60s。

安全：两条新路由的 `repo` 先 `.trim()` 判空再 `resolve`，且必须命中
projects 注册表路径集合（对齐 source.test.mjs 钉住的「先校验原始参数」
纪律，防 `resolve("")` 落宿主 cwd 对错误目录执行写操作）。

## 客户端状态与缓存

- `versionCache`（已有）不动；新增 `upgradableBy: Map<dir, {status, summary}>`
  模块级缓存。
- 触发：项目列表 effect 里对 `specProjects` 逐项 fire-and-forget 调
  update-check（对齐 10-22 预热模式：串行小并发、单项失败静默）。
- 失效：升级成功后 `upgradableBy.delete(dir)` + 重拉 projects（版本徽标
  与提示同帧刷新）。
- 防重入：升级执行中按钮置 disabled，Map 记录 in-flight。

## UI 形态

- 卡头（现有项目名 + 计数 + 动作区）加版本 Pill：Muted 色显示 `.version`
  短版（如 `v0.9.1`）；`upgradable` 时 Pill 变强调色并旁挂升级 Button(sm)。
- 升级 Modal：复用官方 Modal + `sp-wtcModal` 同款宽度约束（新增 class
  `sp-updModal`）；内容为状态行（执行中 spinner / 成功 / 失败）+ CLI 输出
  `<pre>` 等宽滚动区 + 成功态显示新版本与备份目录。失败态展示 stderr 尾部
  与退出码。
- 非交互模式全部走 `-y`，CLI 不会停下来问，无需 stdin 交互。

## 兼容与迁移

- projects 响应加字段是纯加法，旧面板读到多余字段无感。
- `/specrune/version` 路由不动（其 `project` 读宿主 cwd 的局限维持现状，
  项目级版本由 projects 字段承担）。
- 手写 bundle 纪律：新用到的 primitives（若 Modal 之外还有）必须逐个
  import——漏一个整面板白屏（client.js 顶部 E1 实证注释）。
- 样式：仅动 STYLE 模板字符串时才 bump `STYLE_REV`（10-22 空 bump 教训），
  提交前 `git diff` 核对 STYLE 段。

## 备选方案

1. **「可升级」判定用 `.version` vs `cli` 字符串比对**——零 spawn 成本，但
   本仓 2026-11-05 实录证明标记与内容会错位（幽灵提示/漏报）。已否决。
2. **真流式输出（SSE / 分块 fetch）**——需改造面板→宿主传输协议；update
   输出仅几十行、预热后秒级完成，一次性收集 + 完成后全文展示已满足需求。
   过度工程，搁置；若未来接入长时命令（如 spec bootstrap）再启。
3. **update-check 结果由宿主半侧缓存**——省去面板重挂载时的重复 spawn，
   但引入缓存失效协调（面板重开 vs CLI 手动升级），复杂度不值；一期面板
   侧缓存即可，重挂载重查一次成本可接受。
4. **冲突策略 `-s` 全跳过**——同样不覆盖用户改动，但用户改过的文件永远
   停在旧版且无迹可循；`-n` 另存 `.new` 把新版留在旁边，用户可自行 diff，
   信息无损。选 `-n`。

## 回滚

改动集中在 panel 两文件 + 测试，`git revert` 单提交即整体回滚；无数据
迁移、无 CLI/宿主桥契约变更。
