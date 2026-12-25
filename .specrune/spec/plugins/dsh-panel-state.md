# DSH 面板迁移与历史状态

## 职责与边界 {#scope}

自 `specrune-dsh-host` 0.4.0 起，项目、任务与工作树的用户界面由独立的 SpecRune App 负责；DSH 宿主桥无需启动独立应用就能注入上下文和委派子代理。升级时保留 `<DSH_HOME>/specrune/state/` 的历史数据，宿主不再逐轮写入活跃仓库，也不迁移或清空旧面板 UI 状态。

验证：node --test plugins/dsh/test/package.test.mjs（组合包资产断言）。

## 本地安装 {#panel-deploy-to-runtime}

本地验证用 `npm pack` 产出的压缩包交给 DSH 插件管理器安装后重新加载对应 profile；不要直接链接源码目录——旧版 pnpm 在 Windows 上卸载时可能沿 junction 删除源码。

验证：人工审阅（安装流程约定，不可机械判定）。
