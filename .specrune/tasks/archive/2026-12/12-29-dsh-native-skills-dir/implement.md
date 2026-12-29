# 实施清单

- [ ] 新增 adapter/scope 目标矩阵与目标级 manifest 路径，改 Install/Remove/Status 使用目标根。
- [ ] 放开 DSH project scope；project 统一 `.agents/skills`；global 按宿主原生目录。
- [ ] 实现旧全局 `.agents/skills` 安装的按 adapter 迁移与 DSH 旧 extra 安全清理；dry-run 不写盘。
- [ ] project 安装检测同 adapter global 重叠并拒绝；migrate 内部允许先写后删。
- [ ] 更新 DSH/Pi/OpenCode 插件命令与角色提示的路径及旧全局兜底。
- [ ] 更新 Go/Node 测试、README、`.specrune/spec/skills-commands.md`，运行 `go test` 与 `node --test`。

## 验证命令

- `go test ./internal/specrune ./internal/cli`
- `node --test plugins/dsh/test/*.test.mjs`
- `node --test plugins/pi/test/*.test.mjs`
- `node --test plugins/opencode/test/*.test.mjs`
