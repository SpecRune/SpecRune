# Design：DSH 挂载中立化

## D1：中立位置 `<dshHome>/specrune/`，与 profile 同域

插件+agents 住 `~/.dsh/specrune/`：与 profile 同在 DSH 领地内，卸载/排查时一个域看完。plugin.js 读 agents 用 MODULE_DIR 相对路径——中立目录内自包含，零改动。

## D2：项目足迹收敛——新装不写 .dsh/，存量分两路

DSH 是唯一「宿主从机器级 profile 读配置」的平台，项目内副本没有功能（其他平台是宿主从仓库读，故写仓库）。留着只会制造「改了没生效」的混淆陷阱。存量迁移：哈希一致→清理；被改→保留文件+告警（不覆盖用户改动），profile 一律重指。

## D3：检查是提示不是闸门

`~/.dsh` 缺失仍照写（装好 DSH 即生效，块不会错），只输出一行提示。做成闸门会让「先 init 后装 DSH」的合法顺序被拒。

## D4：多平台 home 单一来源

继续走既有 dshHomeDir（os.UserHomeDir），Windows 假设 DSH 用 %USERPROFILE%\.dsh（Electron 惯例）——design 注明假设，不加未经证实的 DSH_HOME 猜测。

## 备选方案

| 决策 | 否决的做法 | 为什么否决 |
|---|---|---|
| D1 位置 | 项目内保留权威 + 中立作缓存 | 缓存一致性又是新状态；权威必须唯一 |
| D1 位置 | ~/specrune 或 XDG 目录 | 脱离 DSH 领地，排查要跨域 |
| D2 足迹 | 继续写项目 .dsh/ 作参考副本 | 「改了不生效」混淆陷阱；无功能价值 |
| D2 迁移 | 强制清理被改过的存量 | 覆盖用户改动违反既有「不覆盖」纪律 |
| D3 检查 | 缺失即报错终止 | 拒绝合法的「先 init 后装 DSH」顺序 |
| D4 home | 猜 DSH_HOME 环境覆盖 | 无证据的发明；宿主行为不能猜 |
