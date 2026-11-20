# 规格与文档同步共享 CLI 新模型

## Goal

把"插件自带 CLI"整套描述从规格与文档里清掉，换成"机器上唯一一份全局 CLI + 安装器缺失即补装"。

## Confirmed Facts

- `.specrune/spec/backend/npm-distribution.md#package-model` 现写"五个插件包可声明
  `dependencies.specrune`…stage 会把它重写为 `^<tag>`"，以及"运行时或 hook 命令优先命中
  自带二进制，用户无需另装 CLI"——这两处是本次的直接对立面。
- 同一段落逐句记录了各宿主落点：claude 复制到 `<claude-root>/specrune/bin`、DSH 复制进中立目录
  `bin/`、Codex 不复制。前两条本次失效。
- `.specrune/spec/backend/agent-plugin-contract.md` 说明插件只校验 `protocol`；
  取消自带 CLI 后，插件代际与 CLI 代际解绑需要在这里显式写明后果。
- `README.md:33-41`（npm 安装）、`:83`（统一安装命令）、`:105-118`（global 模式）需改；
  `README.md:40` 关于 npx 不受支持的说明要补上"B 档后 npx 试装彻底不可用"。
- `plugins/codex/README.md:20` 附近仍写"复制到 `.codex/specrune/bin/`"，与
  `plugins/codex/src/install.mjs` 的 `templateFiles()` 不一致，属既有文档漂移，本次一并修。

## Requirements

1. `npm-distribution.md#package-model`：改写为——插件包自带 `lib/installer-core.mjs` 副本（由 stage
   从仓库复制，仓库是唯一出处）、不再声明 `dependencies.specrune`、不再携带平台二进制；
   全局 CLI 是唯一可执行来源；缺失时安装器自动补装同版本；落点矩阵按新事实重写。
2. `npm-distribution.md#anti-patterns`：新增两条反模式——"插件包依赖 specrune 拿二进制"、
   "安装器在非 TTY 环境静默联网安装"。
3. `npm-distribution.md#install-awareness`：补一句"npm 渠道下 `upgrade` 拒绝自更新"与全局 CLI
   共享的关系（一份 CLI 服务多个宿主，不再是每宿主一份）。
4. `agent-plugin-contract.md`：新增一段说明代际解绑——插件与 CLI 可跨版本共存，唯一保证是
   `protocol`；安装器的补装只保证"不低于插件版本"，不保证完全同代。
5. `README.md`：安装章节改为"先有 CLI 或由安装器补装"；global 模式示例保留
   `npm i -g specrune` 但说明它如今是可省略的前置（安装器会补）；npx 段落补后果。
6. 五个 `plugins/*/README.md` 里涉及"自带二进制 / 复制到某目录"的描述逐条核对修正，
   codex README 的漂移必须修掉。

## Acceptance Criteria

- [x] `npm-distribution.md` 与 `agent-plugin-contract.md` 中不再出现"插件自带 CLI""优先命中
      自带二进制""复制到 `<claude-root>/specrune/bin`"等与代码不符的描述。
- [x] `specs --check` 全绿（引用与索引不因改写而断裂）。
- [x] `README.md` 与五个插件 README 中关于安装前置的说明，与 `ensureGlobalCli()` 的实际行为一致
      （逐条对照代码，不是凭印象）。
- [x] codex README 中"复制到 `.codex/specrune/bin/`"的描述已删除或改为实际行为。
- [x] 新增 `npm/migration.test.mjs`：老用户（宿主根内有旧副本 + hook 指向它）跑新安装器后
      hook 换成整机那份、status 标出旧副本、卸载清场、无 CLI 且非交互时一个文件都不写。
      文档说的行为由测试钉住，不靠人工复述。

## Out of Scope

- 不改产品代码；本切片只改文档与规格。唯一例外是新增 `npm/migration.test.mjs`（回归测试，
  不改任何运行时行为），因为"迁移后 hook 变成整机那份 / 卸载清场"这类断言无法靠文档自证。
- 不新增规格文件，不拆 req 编号。

## Open Questions

（无）
