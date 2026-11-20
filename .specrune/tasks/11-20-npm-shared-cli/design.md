# 设计：全局共享单一 CLI

> 对应 req：`req:backend/npm-distribution#package-model`、`req:backend/agent-plugin-contract`（代际）、
> `req:backend/cli-commands#auto-update-contract`。

## 架构与边界 {#boundaries}

三个信任层，改动只发生在第一、二层，第三层（Go 二进制）不动：

| 层 | 组件 | 本次改动 |
|---|---|---|
| 分发层 | `npm/stage.mjs` | 复制 `installer-core.mjs` 进插件包；删掉 `^tag` 重写 |
| 装配层 | `npm/cli/lib/installer-core.mjs` + 5 个 adapter | 新增全局 CLI 探测/补装；落点全部指向全局 CLI |
| 运行时层 | `pi/extension.ts`、`opencode/plugin.ts`、`dsh/locate.js` + `panel/lib/index.js` | 探测顺序把全局 CLI 提到平台包之前 |
| 二进制层 | `core/`（Go） | **不动**。`installChannel` 已能识别 npm 渠道，`upgrade` 已拒绝自更新 |

边界规则：

- **仓库是共享核心的唯一出处**。stage 时复制，仓库里不存在第二份 `installer-core.mjs`；
  复制品随插件包版本走，仓库里 `npm/cli/lib/installer-core.mjs` 随 CLI 版本走——两份文件
  内容相同但生命周期独立。这是"插件能离线启动"与"CLI 可独立升级"同时成立的前提。
- **全局 CLI 是唯一可执行来源**。安装器、hook 命令、宿主运行时都指向同一路径；插件包内
  只有 JS，不再有 `bin/specrune.exe`。
- **`$DSH_HOME/specrune/` 仍是 DSH 中立目录**（插件源码、panel、skills 落点），但它的
  `bin/` 不再是二进制来源，只是旧版探测档。

## 数据流与契约 {#contracts}

### 解析链 `resolveGlobalCli(env, platform)`

```
① SPECRUNE_BIN            开发期覆盖，取不到再往下（值可能是 .cmd）
② findCommandOnPath("specrune")   PATHEXT 展开；命中即返回 {path, viaCmd}
③ npm root -g → <root>/specrune-<os>-<arch>/bin/specrune[.exe]
                                  GUI/Electron 宿主不继承终端 PATH 时的确定性档
④ <DSH_HOME>/specrune/bin/specrune[.exe]   旧中立目录，只为迁移期不打断
→ 全空：返回 null
```

`npm root -g` 而非 `npm prefix -g`：前者直接给全局 `node_modules` 绝对路径（Windows 实测
`C:\Users\jiasui\scoop\persist\nodejs\bin\node_modules`），省一次拼接，也不会在 prefix 语义
（local/global/builtin）上出错。通过 `spawnSync(npmCmd, ["root", "-g"])` 取，超时 5s；
失败静默跳过。返回结构 `{ path, viaCmd, source }`，`source` 用于 doctor 与安装输出
（`env`/`path`/`npm-root`/`legacy`）。

**关键约束：③ 只在安装期执行，运行时绝不做。** 每个 hook 调用都是一个新进程
（`core/.../plugin.js:102` spawn `hook-serve`），进程内缓存无效；在运行时 spawn 一次 npm
（实测 200–500ms）会把每轮注入的延迟翻倍。运行时的路径来自安装期写进状态文件的
绝对路径，只有它缺失时才落到 ② PATH 与平台包兜底。

平台包名不再抄表：`installer-core.mjs` 删掉 `NPM_PLATFORM_PACKAGES` 镜像，改为
`platformPackageName(platform, arch)` 现算（`win32` → `windows`）。**不 import
`launcher.js`**——它是 CommonJS，而这份核心会被复制进五个插件包，插件包不该带启动器。
同源关系交给 `npm/stage.test.mjs` 的「平台映射不漂移」用例逐项对账 `TARGETS`（包名 +
`bin/<bin>` 两段），另加一条负面断言防止有人再抄一张表。

legacy 档的缺省目录口径：`DSH_HOME` → `$HOME`/`$USERPROFILE`/`os.homedir()` 下的 `.dsh`，
与 dsh 适配器的默认中立目录一致；HOME 从注入的 env 取，测试与自定义布局靠它隔离。

**平台表的落点（切片 4 定稿）**：现算函数搬进 `npm/cli/lib/platforms.cjs`，`installer-core.mjs`
直接 import 它，`npm/stage.mjs` 的 `copySharedLib` 把 `installer-core.mjs` 与 `platforms.cjs`
一起复制进每个插件的 `lib/`（只复制核心不复制平台表，装上去的安装器加载期就会
`ERR_MODULE_NOT_FOUND`）。选 `.cjs` 而不是 `.mjs`：四份宿主运行时里有 CJS 半边
（DSH 的 `locate.js` 与面板），ESM 能 import CJS、反过来不行，取交集。
四份运行时**仍保留 6 行字面镜像而不 import**：`lib/` 只在 stage 产出的包里才存在，
仓库里的 link/开发形态直接从 `plugins/<x>/src` 加载，硬 import 会让开发态加载失败。
代价是四处镜像会漂移，所以 `npm/stage.test.mjs` 对着 `TARGETS` 逐项对账四处镜像 +
两段现算（包名、二进制名），并禁止 `installer-core.mjs` 再抄表。

### 补装契约 `ensureGlobalCli(adapterVersion, ctx)`

| 状态 | TTY + 非 dry-run | 非 TTY 或 dry-run |
|---|---|---|
| 找到、版本 ≥ 插件版本 | 直接用 | 直接用 |
| 找到、版本 < 插件版本 | `npm i -g specrune@<adapterVersion>`，重探一次 | **警告并继续**（用旧 CLI） |
| 找不到 | `npm i -g specrune@<adapterVersion>`，重探；仍找不到 → 非 0 退出 | **非 0 退出**，输出手打命令 |

为什么"过旧 + 非 TTY"不失败：`core/internal/cli/autoupdate.go:669-695` 的自动升级是 detached
spawn，`cmd.Stdout/Stderr` 全写日志文件（**必然非 TTY**），命令是
`<安装器> install --scope project --dir <repo>`。若此处失败，hook 链会把项目安装搞挂，
而这个场景下 CLI 恰恰是存在的。找不到才是真失败——那种情况下自动升级链路根本不会触发。

为什么"找不到 + 非 TTY"要失败：留软退路等于把 `plugins/dsh/locate.js:18` 记的事故（PATH 漂到
旧版二进制，`init` 成功报失败）换个入口请回来。

版本比较复用 Go 侧的语义（`IsPlaceholderVersion` / `CompareVersions`）：JS 侧新增等价实现，
`-dev`、`unknown`、空串视为占位符 → 不比较、不补装，只提示。

### 落点矩阵（改动后）

| 宿主 | 写入物 | 内容 |
|---|---|---|
| opencode | global 注入的插件源码 | `resolveGlobalCli()` 的绝对路径 |
| opencode | project `.specrune/.state/plugins/opencode.json` | `cliPath` = 同一路径 |
| pi | 同上 | 同上 |
| claude | `<claude-root>/settings.json` hook 命令 | `"<全局路径>" hook-claude`；裸 `specrune hook-claude` 仅作兜底 |
| claude | `<claude-root>/specrune/` | **不再创建**；旧副本在卸载时清场（既有逻辑保留） |
| codex | `<项目>/.codex/config.toml` hook | 不变（已是全局路径形态） |
| dsh | `<DSH_HOME>/specrune/specrune-install.json` | `cliPath` = 全局路径；`<neutral>/bin/` 不再写 |

### 运行时探测链（四份实现保持同一契约）

```
SPECRUNE_BIN_APP（仅 DSH 壳） → SPECRUNE_BIN → 插件内注入的全局路径 / 状态 cliPath
→ 旧 <neutral>/bin 与 npm 平台包（迁移期兜底） → $DSH_HOME/specrune/bin（更早的 init 产物）
→ PATH（pi/opencode 用 findOnPath 得绝对路径，DSH 交回裸名由 spawn 报 ENOENT）
```

状态档的落点：pi/opencode 读项目内的 `.specrune/.state/plugins/<adapter>.json`，dsh 读
`<neutral>/specrune-install.json`（两份都是安装期写的机器本地文件，只接受「字符串且
指向存在的文件」这一种形状）。顺序用完即停，任何一档都不 spawn npm。

平台包档保留到**下一个大版本**再删：回滚到旧插件包时不能立刻断掉，且删掉后
`plugins/*/test/*` 里那些"沿 node_modules 向上找平台包"的用例失去对照。

## 兼容与迁移 {#migration}

- **老用户升级路径**：`npm i -g specrune-pi@latest` 后跑 `install -g`。新插件包不再带
  `specrune` 依赖，npm 会把旧的那份嵌套 `node_modules/specrune` 留在原地（npm 不清理已删依赖）——
  这不影响功能（运行时不再优先读它），但会占 33 MB。**卸载器不清它**（不是我们写的），
  `doctor` 给一条"检测到遗留节点模块"的提示，并给出 `npm prune -g` 或重装命令。
- **老用户的全局 CLI**：若此前从未装过 `specrune`（只用插件包自带的副本），升级插件后
  首次 `install` 会走"找不到 → 补装"，一次补齐。
- **降级 / 混装**：CLI 高、插件低 → 直接用；CLI 低、插件高 → TTY 下补装，非 TTY 警告继续。
  插件只承诺 `protocol`（当前 1），所以跨代可运行是设计前提，不是侥幸。
- **hook 命令里写字面量绝对路径**的旧行为不变；路径换机器即失效，这一点与今天一致
  （project 安装本来就不写绝对路径）。
- **回滚**：`git revert` 单个切片的提交即可。stage 改动与 installer-core 改动耦合（复制与
  加载），必须同一次回滚；落点改动可单独回滚。回滚后首次 install 会把二进制副本重新写回
  claude/dsh 目录，行为回到今天。

## 权衡 {#tradeoffs}

| 取舍 | 得到 | 付出 |
|---|---|---|
| 插件包自带 `installer-core` 副本 | 安装器无需 CLI 即可启动、离线可用；不会因 CLI 缺失而报模块错 | 约 70 KB × 5 份重复；两份文件可能短时不同步（stage 保证同 tag 一致） |
| 全局 CLI 为硬前置 | 单一版本、单一 upgrade 点、少 60 MB | 用户多一步；`npx specrune-pi install` 试装不可用 |
| 缺失即自动安装 | 用户零感知，命令不失败 | 安装器会写全局 prefix，需要联网；权限受限时必须失败并给命令 |
| 运行时保留平台包兜底 | 回滚安全 | 多一份死代码要维护到下一个大版本 |

## 备选方案 {#alternatives}

1. **A 档：只统一"用哪一份"**（保留 `dependencies.specrune`，发一份进共享根 `~/.specrune/bin/`）。
   否决原因：用户已明确选 B；A 只省 30 MB，且保留"插件各带一份"的结构，升级点仍是 5 处。
2. **把 `installer-core.mjs` 拆成独立 npm 包 `specrune-installer-core`**。否决原因：多一个包、
   多一条发布顺序依赖，且插件仍要装它——换来的是"安装器可以脱离 CLI 版本独立演进"，
   而本次目标恰恰是版本收敛。代价与收益反向。
3. **插件包继续带 CLI，只是把二进制换成软链/junction 指向全局**。否决原因：Windows 上
   全局安装需要管理员权限或不稳定（junction 跨卷失败），且 npm 打包不保留符号链接。
4. **缺失时软退路（警告，hook 写裸 `specrune` 靠 PATH）**。否决原因：正是 B 要消灭的不确定性；
   用户已选"直接装"。
5. **自动安装时问一句（默认 Y）**。否决原因：用户已定"直接装"；且脚本化调用下交互会
   直接挂住。

## 风险与缓解 {#risks}

| 风险 | 触发条件 | 缓解 |
|---|---|---|
| 安装器自己起不来 | stage 忘了复制 `installer-core.mjs` | `npm/stage.test.mjs` 断言五个插件包里存在 `lib/installer-core.mjs` 且内容与仓库一致 |
| 自动安装在 CI 里联网 | 非 TTY 判断错 | 判据用 `process.stdout.isTTY` **且** 排除 `--dry-run` **且** 排除 `env.CI`；用例覆盖 TTY / 非 TTY / `CI=1`+TTY / dry-run 四种组合 |
| `EACCES` 被当成通用失败重试 | 权限不足 | 错误码显式分支：`EACCES`/`EPERM` 不重试，提示用有权限的终端重跑 |
| 全局 CLI 被卸载后 hook 静默失效 | 用户手动 `npm rm -g specrune` | `doctor` 新增检查；host 桥在 ENOENT 时输出可操作提示（`plugin.js:193-198` 已有类似逻辑，统一文案） |
| 老用户遗留 `node_modules/specrune` 占空间 | 升级而非重装 | doctor 提示，不自动删 |
| `npm root -g` 不存在或超时 | 非 npm 环境 | 5s 超时 + 静默跳过，落 legacy/PATH 档 |
