# 实施清单

1. 落盘 PRD / 设计 / 实施清单到本地任务目录；确认公开 tracker 不可用时保留本地正文。
2. 更新活规格边界规则：嵌入技能源、三份安装副本、相关模板/规格/说明。
3. 实现 `specs --impact` 只读影响分析及测试，保持默认退出码不变。
4. 实现验证关联/缺失报告与严格模式配置，补测试。
5. 更新语义体检技能：限定变更范围、findings 台账、停止条件；补必要的守护测试。
6. 迁移本仓活规格：按层分批瘦身、补验证指针/断言、移除实现清单转录。
7. 运行 `go test` 相关包、`specs --check`、影响分析回归；修复失败后记录会话并收尾。

## 验证命令

- `go test ./core/internal/specrune ./core/internal/cli`
- `specrune specs --check`
- `specrune specs --impact --since HEAD`
