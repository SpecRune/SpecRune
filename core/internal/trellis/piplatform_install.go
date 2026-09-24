package trellis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/trellis/piplatform"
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
// 落三样东西：
//   - `.pi/agents/*.md`    子代理定义（implement / check / research）
//   - `.pi/skills/specrune-channel/**`  channel 协作技能
//   - `.pi/extensions/specrune/index.ts`  扩展本体
//   - `.pi/settings.json`  挂载扩展
//
// 前两样是本工具生成的，可以按 force 覆盖；第三样是**用户的文件**，
// 只做合并。一个 init 把用户自己写的 extensions 列表冲掉，是那种
// 「跑完看起来成功了、损失要等两天后才被发现」的破坏。
func InstallPiPlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PiInstallResult, error) {
	res := &PiInstallResult{}

	writeGenerated := func(rel, content string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// 跳过的也要认领：那份文件是我们上一次写出去的模板。
			recorder.Record(rel)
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
	// 技能是给 Pi 读的操作说明，也是给「下一个接手这个项目的人」的说明。
	// 少了它，channel 那套命令就只存在于 `specrune channel help` 里——能用，
	// 但没人知道什么时候该用哪一条。
	for _, s := range piplatform.Skills() {
		rel := piplatform.SkillDir + "/" + s.Name + "/" + s.Rel
		if err := writeGenerated(rel, s.Content); err != nil {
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
	recorder.Record(rel)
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

	var list []any
	if v, ok := doc["extensions"]; ok && v != nil {
		arr, isArr := v.([]any)
		if !isArr {
			return rel, "skipped", fmt.Sprintf(
				"%s 里的 extensions 不是数组，已保留原文件未改动；请手工加入 %q",
				rel, piplatform.ExtensionMount,
			), nil
		}
		list = arr
	}

	for _, item := range list {
		if s, ok := item.(string); ok && sameExtensionMount(s, piplatform.ExtensionMount) {
			return rel, "skipped", "", nil
		}
	}

	// 放在数组最前面：Pi 按声明顺序加载扩展，让我们的钩子先注册，
	// 后面的扩展若也介入 tool_call，改到的才是同一份 input。
	doc["extensions"] = append([]any{piplatform.ExtensionMount}, list...)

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
