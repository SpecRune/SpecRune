# Pi 插件安装与工作流回执接入 · 设计草案

## 边界与数据流

先核对 [Pi 包声明](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/packages.md) 与 [扩展事件](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/extensions.md)。让原生包入口和 `.pi/extensions/specrune/index.ts` 共享逻辑。会话开始和切换时重新读取身份，工具开始和结束用关联 ID 配对。关闭、失败和回执缺失必须能区分。

## 备选方案

- 只声明原生包而删除旧入口会破坏已由 App 或脚本安装的项目。
- 根据提示文本识别完成，无法区分失败、撤销与真实成功。

## 决策摘要

- **选择**　原生包和安装器共用同一个 Pi 扩展入口和协议。
- **原因**　重复实现容易导致两种安装方式的上下文与事件行为不一致。
- **代价/权衡**　需显式处理用户已有安装的来源和重复加载。
- **影响范围**　Pi 包清单、打包、现有扩展生命周期及说明。
- **重新评估条件**　Pi 的扩展清单或生命周期 API 改变时更新能力测试。

## 兼容与回退

原生入口不可用时保留现有受管入口。回退新增报告能力时，已有会话注入和命令仍可正常使用。删除文件前按安装记录核对归属。
