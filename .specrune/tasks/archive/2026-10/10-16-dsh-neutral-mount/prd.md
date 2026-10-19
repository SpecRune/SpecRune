# DSH 挂载中立化：插件住机器级，与项目生死解耦

## Goal

消除「profile 单块指针跟最新 init 的项目走」的设计别扭：删除挂载项目会导致下次重启后插件全局缺席（可恢复但违反直觉）。改为插件住在机器级中立位置，项目只贡献数据。

## Confirmed Facts

- 现状：init 把 plugin.js+agents 写进项目 .dsh/，profile 受管块以**项目绝对路径**挂载；每次 init 重指到最新项目
- 插件运行时按会话 cwd 解析项目（与自身加载位置无关）——中立化零功能损失
- 本机实证：123456789 项目 init 后指针已从 SpecRune 重指
- dshHomeDir = os.UserHomeDir()/.dsh（DSH_PROFILE 已支持）
- PR #46 已开（上游），窗口期内可改

## Requirements

1. 安装器写 plugin.js + agents/ 到 `<dshHome>/specrune/`（机器级，中立），profile 块指向该绝对路径
2. 新装不再写项目内 `.dsh/`（项目足迹仅剩共享技能与 spec）；存量项目检出已有 `.dsh/` 时：迁移（内容一致则清理并记 manifest，被改过则保留文件只重指 profile，报告差异）
3. init 增加 DSH 配置路径检查：`~/.dsh` 缺失时输出提示（DSH 可能未装，块照写、装好即用）；存在时静默
4. 多平台：home 解析走 os.UserHomeDir（Windows 得 C:\Users\<u>\.dsh，与 DSH Electron 惯例一致——按此假设实现并文档注明）
5. 卸载：中立目录纳入清理（HomeManagedFileProvider 家目录清单扩一项）；ScrubHomeManagedFiles 后 `~/.dsh/specrune/` 整目录可删
6. spec 同步：platform-registry.md §3.6、subagents.md dsh-host-integration 的资产/挂载描述更新

## Acceptance Criteria

- [ ] 干净目录 init --dsh：中立目录三件套（plugin+agents×3）落位，profile 指向中立路径，项目内**无** .dsh/
- [ ] 存量迁移测试：带旧 .dsh/ 的项目（内容一致）→ 清理+重指；（内容被改）→ 保留+告警+重指
- [ ] `~/.dsh` 缺失场景的提示输出测试
- [ ] 卸载端到端：中立目录删除 + profile 块擦除 + 块外保留
- [ ] go test ./... 全绿（清洗宿主环境）；本机真机迁移一次成功
- [ ] PR #46 分支同步更新（重建提交）

## Out of Scope

- 伪内置（profile node_modules 包名挂载）——独立可选路线
- DSH 其他 profile（仅当前 DSH_PROFILE）

## Open Questions

（无）
