package specrune

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/piplatform"
)

// PiInstallResult 记录 Pi 平台资产的落盘情况。
type PiInstallResult struct {
	Created []string `json:"created,omitempty"`
	Updated []string `json:"updated,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// InstallPiPlatform 把 Pi Agent 平台的适配资产落到仓库里。
//
// 落四样东西：
//   - `.pi/agents/*.md`    子代理定义（implement / check / research）
//   - `.pi/prompts/specrune-*.md`     命令模板（正文在 assets 包）
//   - `.pi/extensions/specrune/index.ts`  扩展本体
//   - `.pi/settings.json`  挂载扩展与 prompts
//
// 技能不在这个函数里：它平台无关，只落共享根一份，由 InstallSharedSkills
// 统一负责（见该函数注释）。
//
// 前几样是本工具生成的，可以按 force 覆盖；settings.json 是**用户的文件**，
// 只做合并。一个 init 把用户自己写的 extensions 列表冲掉，是那种
// 「跑完看起来成功了、损失要等两天后才被发现」的破坏。
func InstallPiPlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PiInstallResult, error) {
	res := &PiInstallResult{}

	writeGenerated := func(rel, content string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// 跳过分支只在磁盘内容与本次模板逐字节一致时认领：内容不同说明
			// 用户改过它，重记哈希会把那份改动刷成基线，后续 update 判成
			// auto-update 静默覆盖。已有的旧基线条目由 InitializeHashes 的
			// Merge 保留，不因这里不认领而丢失。
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := WriteFileAtomic(abs, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
		return nil
	}

	for _, a := range piplatform.Agents() {
		if err := writeGenerated(piplatform.AgentDir+"/"+a.Name, a.Content); err != nil {
			return nil, err
		}
	}
	// 命令模板落 `.pi/prompts/`，由 settings.json 的 `prompts` 数组挂载。
	// 文件名加 `specrune-` 前缀，避免与用户自己写的 prompt 撞名。
	for _, c := range assets.Commands() {
		rel := piplatform.CommandDir + "/specrune-" + c.Name + ".md"
		if err := writeGenerated(rel, c.Content); err != nil {
			return nil, err
		}
	}
	if err := writeGenerated(piplatform.ExtensionPath, piplatform.ExtensionSource()); err != nil {
		return nil, err
	}

	// `.pi/settings.json` 是混合所有权文件：我们在里面加一条挂载，用户的其它
	// 键必须留着。它因此**必须**进清单——uninstall 走的是「擦除」而不是
	// 「删除」，而没有清单条目时规划器根本看不到这个文件，挂载点就永远留着了。
	rel, action, note, err := mergePiSettings(repoRoot)
	if err != nil {
		return nil, err
	}
	// 认领门禁：只有「我们写了它」（created / updated）或「磁盘已等于合并
	// 目标、无需改动」（skipped 且无备注）才记入清单。结构不可控的跳过
	// （skipped 且有备注，如非法 JSON）不得认领——那会把一份我们没写过的
	// 内容记成基线；已有的旧条目由 InitializeHashes 的 Merge 保留。
	if action != "skipped" || note == "" {
		recorder.Record(rel)
	}
	if note != "" {
		res.Notes = append(res.Notes, note)
	}
	switch action {
	case "created":
		res.Created = append(res.Created, rel)
	case "updated":
		res.Updated = append(res.Updated, rel)
	default:
		res.Skipped = append(res.Skipped, rel)
	}

	return res, nil
}

// mergePiSettings 把扩展挂载点并进 `.pi/settings.json`。
//
// 返回 (相对路径, 动作, 备注, 错误)，动作取 created / updated / skipped。
func mergePiSettings(repoRoot string) (string, string, string, error) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(piplatform.SettingsPath))
	rel := piplatform.SettingsPath

	raw, err := os.ReadFile(abs)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		if err := WriteFileAtomic(abs, []byte(piplatform.SettingsJSON()), 0o644); err != nil {
			return rel, "", "", fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		return rel, "created", "", nil
	}

	var doc map[string]any
	if jerr := json.Unmarshal(raw, &doc); jerr != nil {
		// 解析不了就不能动它。此时我们不知道要保留哪些键，任何写入
		// 都可能是丢掉用户配置——宁可留原文件并给出可执行的指引。
		return rel, "skipped", fmt.Sprintf(
			"%s 不是合法 JSON，已保留原文件未改动；请手工把它挂到 extensions 数组里：%q（解析错误：%v）",
			rel, piplatform.ExtensionMount, jerr,
		), nil
	}
	if doc == nil {
		doc = map[string]any{}
	}

	note, changed, ok := mergePiSettingsDoc(doc)
	if !ok {
		return rel, "skipped", note, nil
	}
	if !changed {
		return rel, "skipped", "", nil
	}
	out, merr := json.MarshalIndent(doc, "", "  ")
	if merr != nil {
		return rel, "skipped", "", fmt.Errorf("序列化 %s 失败: %w", rel, merr)
	}
	out = append(out, '\n')
	if werr := WriteFileAtomic(abs, out, 0o644); werr != nil {
		return rel, "", "", fmt.Errorf("写入 %s 失败: %w", rel, werr)
	}
	return rel, "updated", "", nil
}

// mergePiSettingsDoc 是 `.pi/settings.json` 的键级合并内核（纯函数，doc 进）。
//
// 与 mergeClaudeSettingsDoc 同一理由：init 的写盘合并与 update 的目标计算共用，
// 防止「init 保住用户键、update 冲掉」的两处漂移。
//
// 返回 (备注, 是否改动, 是否可合并)。备注非空且 ok=false 时说明结构不可控的
// 原因，写盘包装据此拼出可执行指引。
func mergePiSettingsDoc(doc map[string]any) (string, bool, bool) {
	var list []any
	if v, ok := doc["extensions"]; ok && v != nil {
		arr, isArr := v.([]any)
		if !isArr {
			return fmt.Sprintf(
				"%s 里的 extensions 不是数组，已保留原文件未改动；请手工加入 %q",
				piplatform.SettingsPath, piplatform.ExtensionMount,
			), false, false
		}
		list = arr
	}

	changed := false
	extensionPresent := false
	for _, item := range list {
		if s, ok := item.(string); ok && sameExtensionMount(s, piplatform.ExtensionMount) {
			extensionPresent = true
			break
		}
	}
	if !extensionPresent {
		// 放在数组最前面：Pi 按声明顺序加载扩展，让我们的钩子先注册，
		// 后面的扩展若也介入 tool_call，改到的才是同一份 input。
		doc["extensions"] = append([]any{piplatform.ExtensionMount}, list...)
		changed = true
	}

	// prompts 挂载与扩展挂载是不同时期引入的，老项目可能只有前一个：
	// 两条都要检查，缺哪个补哪个。
	promptsNote, promptsChanged, promptsOK := ensurePromptsMount(doc)
	if !promptsOK {
		return promptsNote, false, false
	}
	if promptsChanged {
		changed = true
	}
	return "", changed, true
}

// PiSettingsUpdateTemplate 计算 update 场景下 `.pi/settings.json` 的目标内容。
//
// 与 ClaudeSettingsUpdateTemplate 同一契约：从**当前磁盘内容**出发做键级合并
// （保留用户键、补齐挂载点），而不是拿出厂模板——出厂模板会把用户配置冲掉，
// 而 update 一旦把差异判成「模板升级」就静默覆盖。
//
// 返回 (目标内容, 是否可合并)。不可合并（非法 JSON / extensions、prompts 结构
// 不可控）时返回 (current, false)，调用方不得把该路径放进模板集。
func PiSettingsUpdateTemplate(current string) (string, bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(current), &doc) != nil {
		return current, false
	}
	if doc == nil {
		doc = map[string]any{}
	}
	if _, changed, ok := mergePiSettingsDoc(doc); !ok {
		return current, false
	} else if !changed {
		// 无需改动时目标就是磁盘原文：字节形态原样返回，AnalyzeChanges 判
		// Unchanged、零写入（用户自己的格式也一并保留）。
		return current, true
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return current, false
	}
	return string(append(out, '\n')), true
}

// PromptsMount 是 settings.json 里要挂载的 prompts 目录。
//
// Pi 按相对配置文件所在目录解析，与 ExtensionMount 同理。
const PromptsMount = "./prompts"

// ensurePromptsMount 幂等挂载 `prompts: ["./prompts"]`，只改内存里的 doc。
//
// 返回 (备注, 是否改动, 是否可写)。可写为 false 表示 prompts 键存在但不是
// 数组——那是用户的结构，动它等于丢配置，调用方应跳过整个文件。
// 「改动」与「备注」分开：补挂成功是改动但无需打扰用户，
// 用备注非空当改动信号会在静默分支漏写文件。
func ensurePromptsMount(doc map[string]any) (string, bool, bool) {
	if arr, ok := doc["prompts"].([]any); ok {
		for _, item := range arr {
			if s, isStr := item.(string); isStr && sameExtensionMount(s, PromptsMount) {
				return "", false, true
			}
		}
		doc["prompts"] = append([]any{PromptsMount}, arr...)
		return "", true, true
	}
	if doc["prompts"] != nil {
		return fmt.Sprintf(
			"%s 里的 prompts 不是数组，已保留原文件未改动；请手工加入 %q",
			piplatform.SettingsPath, PromptsMount,
		), false, false
	}
	doc["prompts"] = []any{PromptsMount}
	return "", true, true
}

// sameExtensionMount 判断两个挂载路径是否指向同一个扩展。
//
// `./extensions/specrune/index.ts` 与 `extensions/specrune/index.ts` 在 Pi
// 眼里是同一个文件；按字面比较会把它们当成两个，于是每次 init 都往数组里
// 再插一条——一个既不报错、也让配置越跑越乱的 bug。
func sameExtensionMount(a, b string) bool {
	norm := func(s string) string {
		s = strings.ReplaceAll(strings.TrimSpace(s), "\\", "/")
		s = strings.TrimPrefix(s, "./")
		return strings.TrimPrefix(s, "/")
	}
	return norm(a) == norm(b)
}

// ---- 平台注册（platform.go registry） ----

// piPlatform 把 Pi Agent 的接线收进平台 registry。
type piPlatform struct{}

func (piPlatform) ID() string          { return "pi" }
func (piPlatform) Desc() string        { return "Pi 扩展 + 代理/技能资产（.pi/）" }
func (piPlatform) DefaultOn() bool     { return true }
func (piPlatform) DisplayName() string { return "Pi Agent" }
func (piPlatform) ConfigDir() string   { return PiConfigDir }

// InstalledByMarker 认两种只有本工具会留下的痕迹，任一即算装过
// （req:backend/storage-guidelines#platform-detection）：扩展本体，或带 `specrune-`
// 前缀的命令模板。
//
// `.pi/` 目录与 `.pi/agents/` 都不算证据——用户自己的代理就住在那儿。
//
// **`prompts: ["./prompts"]` 挂载不算证据**：那是 Pi 的约定俗成名，用户手工挂自己的
// prompts 目录完全可能写成这个值，拿它当证据会重新引入「判成装过 → 往别人目录铺资产」
// 的误装。挂载只有在我们自己那份 `specrune-*.md` 真的落在该目录下时才可能成立，
// 而那时前缀判据已经命中，不必单列。同理 extensions 挂载也由扩展本体覆盖。
func (piPlatform) InstalledByMarker(cwd string) bool {
	if fileExists(filepath.Join(cwd, filepath.FromSlash(piplatform.ExtensionPath))) {
		return true
	}
	for _, c := range assets.Commands() {
		if fileExists(filepath.Join(cwd, filepath.FromSlash(piplatform.CommandDir), "specrune-"+c.Name+".md")) {
			return true
		}
	}
	return false
}

func (piPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return InstallPiPlatform(repoRoot, force, recorder)
}

// Templates 登记 Pi 落位的模板；共享正文（技能）不在这里，见
// managedpaths.go 的 PlatformTemplates 聚合处。
func (piPlatform) Templates() map[string]string {
	out := map[string]string{}
	for _, a := range piplatform.Agents() {
		out[piplatform.AgentDir+"/"+a.Name] = a.Content
	}
	// 命令模板共享一源、按平台各落一份（这里是 Pi 的落位）。
	for _, c := range assets.Commands() {
		out[piplatform.CommandDir+"/specrune-"+c.Name+".md"] = c.Content
	}
	out[piplatform.ExtensionPath] = piplatform.ExtensionSource()
	// settings.json 的模板取默认值，而默认值本身已经带着这条挂载——也就是
	// 「全新安装后磁盘上的样子」。update 拿它做比对基准，缺了挂载会让每次
	// update 都把刚装好的文件判成「用户改过」。
	//
	// 注意它不是 uninstall 的删除目标：这个文件走的是**擦除**路径
	// （piPlatform.StructuredFileSpec），因为用户往往在里面还有自己的键。
	out[piplatform.SettingsPath] = piplatform.SettingsJSON()
	return out
}

func (piPlatform) StructuredFileSpec() *StructuredFileSpec {
	return &StructuredFileSpec{
		PosixPath: piplatform.SettingsPath,
		Reason:    "移除 specrune 的扩展挂载，保留用户的其它配置",
		Scrub:     ScrubPiSettings,
	}
}

func init() { RegisterPlatform(piPlatform{}) }
