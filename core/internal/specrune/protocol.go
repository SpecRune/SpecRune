package specrune

// ProtocolVersion 是 agent 插件与后端之间的契约版本。
//
// 插件只检查这个数字，不检查 `specrune` 产品版本：产品命令可以独立演进
// （新增子命令、改人读文案、加字段），而插件依赖的只是命令面与帧里的稳定
// 子集。产品版本每发一版都变，拿它做门槛等于每次发版都要求插件同步升级；
// 协议版本只在「删字段或改语义」时升 major（见
// .specrune/spec/backend/agent-plugin-contract.md）。
const ProtocolVersion = 1
