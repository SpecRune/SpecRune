# 实施清单：面板项目版本显示与一键升级

## Pre-start 检查

- [x] `specrune task current` 确认绑定本任务
- [x] 工作区干净基线：`git status` 已知 3 个 manifest 对齐改动（用户决议暂不提交，实现提交需绕开或征询）
- [x] 读一遍 client.js 顶部注释（手写 bundle 约束）与 2710 行列表 effect、
      2516-2522 版本徽标段

## 有序步骤

1. **宿主半侧路由**（index.js）
   - `runExe`/`run` 加可选 timeout 参数（默认 SPAWN_TIMEOUT_MS 不变）
   - projects 路由：每项加 `version`（静态读 `.specrune/.version`，异常留 null）
   - `GET /specrune/project/update-check`：repo 判空 → 命中注册表路径集合 →
     `specrune update --dry-run -y`（timeout 60s）→ 解析 latest/upgradable/unknown
   - `POST /specrune/project/update`：同守卫 → `specrune update -y -n`
     （timeout 120s）→ `{exitCode, out, err}`
2. **客户端 API 层**（client.js `api` 对象）
   - `updateCheck(repo)` / `runUpdate(repo)` 两个方法
3. **判定缓存与触发**
   - `upgradableBy: Map<dir, {status, summary}>` + in-flight 集合
   - 列表 effect：对 specProjects fire-and-forget 逐项 update-check（单项失败静默）
4. **卡头 UI**
   - 版本 Pill（Muted，短版本号）；upgradable 态强调 + 升级 Button(sm)
   - unknown 态：不显示提示，Tooltip 说明判定不可用
5. **升级 Modal**
   - 执行态（spinner）/ 成功（新版本 + 备份路径 + 输出全文）/ 失败（stderr 尾
     部 + 退出码）；`sp-updModal` 宽度 class；输出区等宽滚动
   - 升级按钮防重入（disabled + in-flight）
   - 成功后：`upgradableBy.delete(dir)` + refreshProjects
6. **测试**（test/，源码级回归模式）
   - 新路由守卫：repo 判空先于 resolve、注册表命中校验存在
   - 解析分支：latest / upgradable / unknown 三态的匹配串
   - update 旗标：`-y -n` 成对出现且不含 `-f`
   - runExe timeout 参数化后默认值不变
7. **样式与缓存纪律收尾**
   - 若 STYLE 段有变：bump STYLE_REV + `git diff` 核对只有 STYLE 段变了
   - 新 import 的 primitives 逐个核对（漏一个白屏）

## 验证命令

```bash
cd plugins/dsh/panel && node --test test/           # 面板测试
cd ../../core && go build ./... && go vet ./...     # 不动 Go 侧，防误伤
cd .. && git diff --stat                            # 改动面确认：仅 panel 三文件
```

真机验证（实现后手动）：
- Agents-Anywhere（.version=0.1.0）应显示可升级 → 一键升级 → Modal 显示
  16+14 文件变动 → 徽标刷新为 v0.9.1-rc.1、提示消失
- 本仓库（.version=v0.9.1-rc.1）应显示 latest、无提示

## 风险文件与回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `lib/client.js` | 漏 import primitive → 整面板白屏；STYLE_REV 空 bump | git revert 单提交 |
| `lib/index.js` | runExe 签名变化波及现有调用点（全部走默认参数，编译期不可查——node --test 源码断言 + 真机面板加载验证） | 同上 |
| update 执行 | `-n` 另存 `.new` 会往用户项目写文件 | CLI 自带备份目录；最坏 git revert + 手动清 `.new` |

## 完成定义

验收 5 条全过（见 prd.md），面板测试绿，`git diff --stat` 仅 panel 三文件。
