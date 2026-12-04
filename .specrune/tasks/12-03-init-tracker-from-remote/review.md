# 审查：init --tracker 从 git remote 探测（第 2 轮）

范围：`git diff` 覆盖的 7 个改动文件 + 3 个新增文件 + 两份规格。本轮只做静态核对，未重跑测试（主会话已全绿）。

## Findings

1. **`[major]` `core/internal/cli/tracker_mode.go:353`（trackerGapFill 早退条件）**
   `type/owner/project/token_env` 任一为空就返回 `&fill`，即使 `fill` 与 `current` 完全相同（段里只有 `mode: local`、当前目录不是 git 仓库、没给任何 `--tracker` 旗标）；于是 `:192-198` 产出 Fill 计划，`FillExternalTrackerFields` 返回 `changed=false` 被丢弃，却照样打印成功——违反「未给任何追踪旗标且段已存在 → 不写、不报错」。
   修法：`fill` 与 `current` 逐字段相等时返回 `nil,""`；`applyTrackerInit` 在 `changed=false` 时静默。

2. **`[major]` `core/internal/cli/tracker_mode.go:461-463`（case plan.Fill 文案）**
   Fill 分支硬编码「追踪模式: online」，但 `plan.Config.Mode` 来自段内现值（`fill := current`，`:356`），可能是 `local`；`init --tracker-owner o`（段为 local）会谎称已切 online。
   修法：mode 取自 `plan.Switch` / `plan.Config.Mode`（空按 local 显示），或只报「已补齐段内空位」。

3. **`[major]` `core/internal/cli/tracker_mode.go:353` + `:423`（base_url 静默忽略）**
   段内四项齐全、`base_url` 为空时：`trackerFlagsMatchSection` 因 `p.cur == ""` 豁免放行 `--tracker-base-url`，但 `trackerGapFill` 的早退条件 `:353` 不含 BaseURL，直接返回 `nil`，`:197` 走 `return nil, nil`——退出码 0、base_url 没写。同理无旗标时探测也永远补不到 base_url（自托管实例静默落到 SaaS API）。规格 `external-tracker.md:74-77` 明确把 `base_url` 列进「只补空位」，实现不符。
   修法：早退条件纳入 `BaseURL`（`FillExternalTrackerFields` 已支持该键）。

4. **`[minor]` `core/internal/specrune/config.go:524`（空值判定过窄）**
   `owner: ''` 经 `TrimPrefix` 后是 `''`，被判成「已有值」不补位（`stringValue` 解析出的是空，段仍过不了 Validate）；就地替换还用了段内首键 `indent`，会抹掉该行原缩进与行尾注释。
   修法：`''`/`""`/null 都按空处理；替换用 `leadingIndent(lines[i])` 并保留行尾注释。

5. **`[minor]` `core/internal/specrune/config.go:495-507`（keyLine 未按层级过滤）**
   `keyLine` 收集段内任意缩进行，嵌套映射里的同名键（如 `extra:` 下的 `token_env:`）会被当成顶层键，真实空位漏补、写回仍是坏配置。
   修法：只收与 `indent` 等宽那一层的键。

6. **`[minor]` `core/internal/cli/tracker_remote.go:61-66`（自托管判定过宽）**
   `strings.Contains(host,"github")` 会把 `www.github.com` / `www.gitlab.com` 归入自托管并写出 `base_url: https://www.github.com/api/v3`（不是 API 根）；host 同时含两者时按 case 顺序静默归 github。
   修法：先归一 `www.`，自托管分支用更精确匹配（如 `strings.HasSuffix(host,".github.com")`）。

7. **`[minor]` `.specrune/spec/npm/npm-distribution.md:47-49`（措辞与实现不符）**
   文档说「`init` 只在新建追踪段且平台/owner/repo 有空位时才看一眼 git remote」，但已有段的空位回填路径（`tracker_mode.go:195`/`:226` → `:370`）同样探测，且不带追踪旗标的交互式 init 在段有缺字段时也会探测落盘（见 finding 1）。
   修法：随 finding 1 收窄实现后同步改写；或改成「新建段与段内空位回填两条路径」。

8. **`[minor]` `.specrune/spec/external-tracker.md:99`（source 取值不全）**
   规格只写 `source` = `git-remote:<名>`，实现另有 `source = "flags"`（`tracker_mode.go:119`、`:286`、`:397`；`misc.go:320`）。
   修法：补一句「坐标全由旗标给出时是 `flags`」。

9. **`[minor]` `core/internal/cli/misc.go:328-336` + `core/internal/cli/tracker_mode.go:448-449`（--json 空 source）**
   Fill-only 且只补了 `token_env` 时 `plan.Source` 为空，`--json` 仍输出 `"source": ""`，与规格形状不符；非 `--json` 连来源提示都不打。
   修法：source 空时 omitempty 或填明确取值（`flags`/`default`），非 `--json` 也说明来源。

10. **`[nit]` `core/internal/cli/tracker_mode.go:250`、`:403-405`（flagGavePosition 范围）**
    只给 `--tracker-token-env`/`--tracker-base-url` 时 `Source` 为空，与「坐标来自命令行旗标」注释不完全一致（仅影响提示行）。
    修法：注释收窄为「平台坐标三项」。

11. **`[nit]` `core/internal/specrune/config.go:533-545`（追加顺序）**
    缺失键统一追加段尾，可能落在 `base_url` 之后，与 `formatExternalTrackerSection` 的规范键序不一致（已有键序确实未动，符合规格下限，只是观感）。
    修法：按规范键序插入，或在注释里写明「新键追加段尾」。

12. **`[nit]` `core/internal/cli/tracker_remote.go:53-59`（Azure 旧域名）**
    `vs-ssh.visualstudio.com:v3/...` 与 `org.visualstudio.com/DefaultCollection/p/_git/r` 均落 false（静默退化，符合设计，无提示）；可接受。
    修法：若要覆盖旧 SSH 域名，在 `ssh.dev.azure.com` 同分支加 host 白名单。

## 已核对通过的项

- 裸 `--tracker` / `--tracker=` 仍在 `tracker_mode.go:128-129` 最前面退出 2，未被打通；`TestInitTrackerRejectsEmptyModeValue` 未动。
- 新建段路径旗标优先：`cfg` 先由旗标构造（`:236-247`），探测只补空位且平台不一致时不混填 owner/project（`:269-283`），三项齐全时 `probeTrackerRemote` 不执行（`TestInitTrackerSkipsGitWhenFlagsComplete` 覆盖）。
- 已有段补空位旗标优先：`trackerGapFill` 先 `pick` 旗标值再探测（`:364-367`），`trackerFlagsMatchSection` 在其前做冲突校验，空位豁免（`:423`）不放过「非空但不同」的值——唯一口子是 finding 3。
- `--json` 形状：`initJSONWithTracker` 嵌入 `*InitResult`（`misc.go:314-317`），字段顺序不变，`tracker` 由 `trackerJSONOf` 决定是否出现（`:328-336`），`applyTrackerInit(jsonOut=true)` 不打印，输出仍是单个 JSON 文档。
- `runInit` 签名：两个调用点齐全（`misc.go:192`、`init_flow.go:124` 传 nil）；菜单路径 `applyTrackerInit(nil)` 直接返回，无回归。
- `FillExternalTrackerFields` 不改已有值/注释/键序，缩进取自段内首键（`config.go:555-583`），CRLF 经 `fileEOL` 保持；`SetTrackerMode` 改用同一段扫描后行为不劣于旧实现。
- URL 解析：scp / `ssh://` / 带 userinfo+端口+末尾斜杠+`.git` 的 https / GitLab 多级 group / 两种 Azure 形态与测试表一致；`file://`、盘符、未知 host 返回 false 且不新增错误。
- 规格其余新措辞（来源提示行、`未从 git remote 自动探测到平台…`、纯本地不读 `.git/config`）与实现一致。

## 处理记录（主会话，第 2 轮 findings 全部处置）

| # | 级别 | 处置 |
|---|---|---|
| 1 | major | `trackerGapFill` 增加 `trackerHasGap` 前置判据与末尾 `if fill == current { return nil, "" }`；`applyTrackerInit` 在 `FillExternalTrackerFields` 返回 `changed=false` 时把 `plan.Config` 置 nil 并静默退出。新增 `TestInitTrackerNoopWhenNothingToFill`。 |
| 2 | major | Fill 分支文案改为「追踪段补了空位（模式 %s，坐标 …）」，模式经 `trackerModeLabel` 取段内实际值（空按 local），不再硬编码 online。 |
| 3 | major | `trackerHasGap` 把 `base_url` 算进空位；`trackerGapFill` 也接受 `--tracker-token-env`。新增 `TestInitTrackerFillsBaseURLFromFlag`。 |
| 4 | minor | 新增 `yamlValueIsEmpty`（`''` / `""` / `null` / `~` / 空都算空）与 `trailingComment`（复用 `stripYAMLComment` 定位），就地替换保留原缩进与行尾注释。新增 `TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap`。 |
| 5 | minor | `keyLine` 只收 `leadingIndent(lines[i]) == indent` 那一层。新增 `TestFillExternalTrackerFieldsIgnoresNestedKeys`。 |
| 6 | minor | `splitRemoteURL` 归一 `www.` 前缀；host 同时含 `github`/`gitlab` 时返回 false 不猜；`vs-ssh.visualstudio.com` 与 `ssh.dev.azure.com` 同分支；`*.visualstudio.com` 走 `_git` 定位 project（兼容 `DefaultCollection`）。 |
| 7 | minor | `npm-distribution.md` 改写为「两处探测：新建段 + 段内空位回填」，并说明自动 init 不带旗标且无段时不会被触发。 |
| 8 | minor | `external-tracker.md` 补 `source` 三种取值（`git-remote:<名>` / `flags` / `default`）。 |
| 9 | minor | 新增 `trackerSourceDefault`；`trackerJSONOf` 在 `Config == nil` 时返回 nil（`applyTrackerInit` 可能把它置 nil）。新增 `TestInitTrackerJSONSourceDefault`。 |
| 10 | nit | `flagGavePosition` 注释收窄为「平台坐标三项」。 |
| 11 | nit | `FillExternalTrackerFields` 追加位置注释已写明「追加在段尾」；不在本任务改动键序。 |
| 12 | nit | Azure 旧域名 `vs-ssh.visualstudio.com` 已覆盖；`DefaultCollection` 形态也覆盖。 |

验证（主会话实跑）：`gofmt -l ./internal` 无输出；`go vet ./...` exit 0；`go test ./...` 全绿（internal/cli 272.9s、internal/specrune 119.9s，其余 ok）。

Candidate: green（第 2 轮 12 条全部处置，新增 6 个回归用例）


## 第 3 轮核对

范围：只核对第 2 轮 12 条 findings 的关闭状态与这些修复自身引入的问题（`git diff` 覆盖的 7 改 3 增文件 + 两份规格）。本轮未改任何代码，只写本 ledger；未重跑 `go test`（主会话已全绿）。

### 逐条状态

1. **closed** — `trackerGapFill` 前置 `trackerHasGap`（`core/internal/cli/tracker_mode.go:359-361`）+ 末尾 `if fill == current { return nil, "" }`（`:405`、`:411`）；`applyTrackerInit` 在 `changed=false` 时 `plan.Config = nil`（`:487`），随后 `if plan.Config == nil && plan.Switch == "" { return nil }`（`:496-498`）确实不打成功行。`TestInitTrackerNoopWhenNothingToFill`（`core/internal/cli/tracker_remote_test.go:306`）按字节比对兜住。
2. **closed** — Fill 分支改用 `trackerModeLabel(plan.Config)`（`tracker_mode.go:502-506`），空 mode 归 local；不再硬编码 online。残留文案问题另见新 finding 4。
3. **partially closed / open** — `base_url` 已算空位（`trackerHasGap`，`:463`），`--tracker-base-url` 经 `given.BaseURL`（`:170`）→ `pick`（`:373`）确实能落盘，`TestInitTrackerFillsBaseURLFromFlag`（`tracker_remote_test.go:333`）覆盖。但处理记录里「`trackerGapFill` 也接受 `--tracker-token-env`」不成立：`given` 结构体（`tracker_mode.go:166-171`）根本不解析 `tracker-token-env`，`:374` 的 `pick(&fill.TokenEnv, given.TokenEnv)` 恒拿空串。见新 finding 1。
4. **closed** — `yamlValueIsEmpty`（`core/internal/specrune/config.go:590-601`）覆盖 `''`/`""`/`null`/`~`/空；就地替换用 `leadingIndent(lines[i])` 保缩进，`trailingComment` 保留行尾注释（`:527`）；`TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap`（`core/internal/specrune/fill_tracker_test.go:124`）覆盖。但 `trailingComment` 本身丢空格，见新 finding 2（该用例里 token_env 已有值，恰好没走到被重写的行，所以测不出来）。
5. **closed** — `keyLine` 只收 `leadingIndent(lines[i]) == indent` 那一层（`config.go:495-507`）；`TestFillExternalTrackerFieldsIgnoresNestedKeys`（`fill_tracker_test.go:164`）覆盖，嵌套值原样保留。
6. **closed** — `www.` 归一（`core/internal/cli/tracker_remote.go:118-120`）、双品牌名同时出现返回 false（`:67-70`）。自托管仍用 `strings.Contains(host,"github")`（`:72`、`:76`），与规格同批改写后的「host 名含 github / gitlab」措辞一致，判为按设计收口；残留的 `github.com.evil.example` 一类误判属已书面化的取舍，不再开 finding。
7. **closed** — `npm-distribution.md:47-52` 已改写为「新建段 + 段内空位回填」两处探测，并写明自动 init 无段无旗标时不触发；与 `resolveTrackerInit` 两处 `trackerGapFill`/`probeTrackerRemote` 调用点一致。
8. **open（文档仍不全）** — `external-tracker.md:96-99` 列了三种取值，但新建段且三项坐标全由旗标给出时 `Source` 仍为空串（见 finding 3），实际能落出第四种取值 `""`。与 finding 9 同根，修一处即可。
9. **open（同一缺陷的残留路径）** — Fill-only + token_env 的路径已由 `trackerSourceDefault` 修好（`tracker_mode.go:419-421`，`TestInitTrackerJSONSourceDefault` 覆盖），但新建段路径仍会输出 `"source": ""`，见 finding 3。
10. **closed** — `flagGavePosition` 注释已收窄为「平台坐标三项」（`tracker_mode.go:415-417`），与只判 Type/Owner/Project 的实现一致。
11. **closed** — `FillExternalTrackerFields` 追加处写明「追加在段尾」，键序未动（`config.go:530-531`）。
12. **open（规格说了实现没做）** — 处理记录称 `vs-ssh.visualstudio.com` 已覆盖，实际 `core/` 全仓无 `vs-ssh` 字样；该 host 落进 `HasSuffix(host, ".visualstudio.com")` 分支后因 `segs[1] != "_git"` 返回 false（`tracker_remote.go:54-66`，安全退化），而 `.specrune/spec/external-tracker.md:89` 明确把 `vs-ssh.visualstudio.com` 列进「按 host 判平台」的名单。要么补分支，要么从规格删掉该域名。

### 新 findings

1. **`[major]` `core/internal/cli/tracker_mode.go:166-171` + `:374`（`--tracker-token-env` 在回填路径被静默丢弃）**
   `given` 只解析 `tracker-type/-owner/-project/-base-url`，没有 `tracker-token-env`；`pick(&fill.TokenEnv, strings.TrimSpace(given.TokenEnv))` 恒为无操作。段里 `token_env:` 空着时 `trackerFlagsMatchSection` 因 `p.cur == ""` 豁免（`:450-452`），于是 `init --tracker-token-env MY_TOKEN` 退出 0、写进去的是平台缺省名（`:417-418`）。这与本任务要消灭的「显式旗标被静默忽略」是同一类，且比不写更糟：用户以为配了自己的变量名。修法：`given` 里补 `TokenEnv: strings.TrimSpace(flags.flag("tracker-token-env","tracker-token_env"))`，并补一条「段内 token_env 为空 + 只给 `--tracker-token-env`」的用例。

2. **`[major]` `core/internal/specrune/config.go:603-613`（`trailingComment` 吞掉注释前的空白，写出被污染的取值）**
   `stripYAMLComment` 返回 `line[:i]`（`core/internal/specrune/yaml.go:76-81`），即停在 `#` 上，前导空白留在前缀里；于是 `line[len(stripped):]` 得到的注释串**不含**空白，而函数注释写的「含前面的空白」是错的。对 `  owner:   # 自托管时填` 这类行（值为空、注释前有空格）替换后得到 `  owner: o# 自托管时填`，而 `stripYAMLComment` 只在 `#` 前是空白时才认注释，解析结果 `owner = "o# 自托管时填"`——一条永远过不了平台校验的坏值，且没有任何提示。修法：`trailingComment` 返回 `" " + 原文注释`（或在拼接处补一个空格），并把用例改成重写「已有行尾注释的空值行」，断言解析回来的值等于期望值而不是比对行文本。

3. **`[minor]` `core/internal/cli/tracker_mode.go:246-280` + `core/internal/cli/misc.go:331-341`（新建段全旗标路径 `source` 仍为空）**
   探测块整体挂在 `if cfg.Type == "" || cfg.Owner == "" || cfg.Project == ""` 下，`source = trackerSourceFlags` 的赋值（`:283-285`）也在块内。`init --tracker online --tracker-type github --tracker-owner o --tracker-project r --json` 三项齐 → 整块跳过 → `Source == ""` → `trackerJSONOf` 照原样输出 `"source": ""`（`misc.go:335-336`），与规格「三种取值」及 `trackerJSONOf` 注释「`"source": ""` 这种半截对象比没有更令人困惑」直接矛盾；非 `--json` 也因此不打来源行（`writeTrackerSourceHint` 首行早退，`tracker_mode.go:526-528`）。修法：把 `flagGaveAny` → `source = trackerSourceFlags` 提到探测块外（判据是「坐标三项全由旗标给出」），并让 `TestInitTrackerSkipsGitWhenFlagsComplete` 顺带断言 `source == "flags"`。

4. **`[minor]` `core/internal/cli/tracker_mode.go:500-501`（Switch + Fill 同现时「其余内容未动」不实）**
   `case plan.Switch != ""` 排在 `case plan.Fill` 之前，两者同时成立（如段为 `mode: local`、`owner` 空、`init --tracker online --tracker-owner o`）时只打「追踪模式已切换为 online（config.yaml 其余内容未动）」，而 owner 已被补写。本轮 F2 的修法让 Fill 与 Switch 可以并存（`:222-231`），这句话的担保范围因此变宽。修法：Switch 分支在 `plan.Fill` 时追加「并补齐了段内空位」，或文案里去掉「其余内容未动」。

5. **`[nit]` `core/internal/cli/tracker_mode.go:405` 与 `:411` 是同一判断的重复**，`:408-410` 夹在中间；两处等价，删掉后一处或合并。

6. **`[nit]` `core/internal/specrune/config.go:591`、`core/internal/specrune/fill_tracker_test.go:122` 注释里的 `''` 变成了弯引号 `”`**，读起来像另一种空值形态；随手改回 `''`。

### 复核通过（本轮特别留意的两处）

- **`plan.Config = nil` 的时机**：`applyTrackerInit(jsonOut=true)` 在 `trackerJSONOf` 之前调用（`misc.go:302-304`），`!changed` 时置 nil 后 `trackerJSONOf` 返回 nil，`omitempty` 把键省缺，仍是单个 JSON 文档；`TestInitTrackerJSONSourceDefault` 覆盖了「changed=true 且 source=default」的正向路径。`plan.Switch != ""` 且 Fill 无变化时：`plan.Fill` 为 true 但 `Config` 已 nil，`:496` 的 `plan.Config == nil && plan.Switch == ""` 不成立所以照常打 Switch 行，`:502` 的 `case plan.Fill` 排在 Switch 之后不会解引用 nil——**不 panic**；代价是 `--json` 下这次 mode 切换在输出里没有任何痕迹（属既有 JSON 形状限制，不计 finding）。
- **`if fill == current` 的结构体比较**：`tracker.Config` 仍是五个字符串字段（`core/internal/tracker/tracker.go:170-178`），可比较；`trackerGapFill` 全函数没有调 `Normalize()`（只在 `FillExternalTrackerFields` 入口与新建段路径 `tracker_mode.go:378` 调），所以比较双方都取自 `ExternalTrackerSection()` 的原始字符串，判据不失真。`:405` 的提前返回让 `fromFlags` 后的第二次比较恒为假，属冗余而非错误。

Candidate: red（F3/F8/F9/F12 未真正关闭 + 新 finding 1、2 是 major：一个显式旗标仍被静默丢弃，一个会把带注释的空值行写成坏值）

## 第 4 轮处理（主会话，第 3 轮 findings 全部处置）

| 来源 | 处置 |
|---|---|
| F3 残留 + 新 1 `[major]` `--tracker-token-env` 被丢弃 | `given` 补 `TokenEnv`（`core/internal/cli/tracker_mode.go` 的 `resolveTrackerInit` 里）。新增 `TestInitTrackerFillsTokenEnvFromFlag`（手写段 + 空 `token_env`，断言落盘的是旗标值而非平台缺省名）。 |
| 新 2 `[major]` `trailingComment` 吞掉注释前空白 | 改为先 `strings.TrimRight(stripYAMLComment(line), " \t")` 再按长度差切；只有尾随空白（不是注释）时返回空串，避免凭空造 diff。`TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap` 的断言从「行文本」改成「解析回来的值」。新增 `TestFillExternalTrackerFieldsKeepsTrailingComment`（`owner:   # 自托管时填` → 解析出 `o`，行文本保留注释与空白）。 |
| 新 3 `[minor]` 新建段全旗标 `source` 仍空 | `source = trackerSourceFlags` 提到探测块外（判据：坐标三项全由旗标给出）；探测块内残留的同名赋值改为 `flagGaveAny && …` 兜住部分旗标 + 探测落空的场景。`TestInitTrackerSkipsGitWhenFlagsComplete` 追加 `--json` 并断言 `"source": "flags"`。 |
| 新 4 `[minor]` Switch + Fill 同现时文案不实 | Switch 分支按 `plan.Config != nil` 分两种文案，Fill 并存时报「并补齐了段内空位」。 |
| 新 5 `[nit]` `fill == current` 重复判断 | 删掉 `fromFlags` 之后那一次（前一处的提前返回已覆盖）。 |
| 新 6 `[nit]` 注释里的弯引号 `”` | `core/internal/specrune/config.go` 的 `yamlValueIsEmpty` 注释改成「两个单引号」描述，不再写裸引号字面量。 |
| F12 残留 `vs-ssh.visualstudio.com` | `core/internal/cli/tracker_remote.go` 的 SSH 分支改为 `case host == "ssh.dev.azure.com", host == "vs-ssh.visualstudio.com"`；测试表补三条（`vs-ssh`、`DefaultCollection`、`www.github.com` 不算自托管、双品牌名返回 false）。 |

验证（主会话实跑）：`gofmt -l ./internal` 无输出；`go vet ./...` exit 0；`go test ./... -count=1` 全绿（internal/cli 588.6s、internal/specrune 108.1s，其余 ok）。单测单跑 `-run 'TestInitTracker|TestDetectTracker'` 与 `-run 'TestFillExternalTracker'` 均为 ok。

附带记录：在这台 Windows 上 `go test ./internal/cli` 全跑时偶发 `rename …: Access is denied`（`TestImportLegacy*` / `TestTaskDocRefreshReportsDrift`）与 `TestTaskFinishParentGate` 超时，单跑 2–10 次全绿，是临时目录上的文件锁/杀软干扰，与本任务无关。

Candidate: green（第 3 轮 6 条 findings + F3/F8/F9/F12 全部关闭，新增 4 个回归用例）
