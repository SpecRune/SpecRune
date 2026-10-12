package trellis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis/assets"
	"specrune/internal/trellis/ccplatform"
)

// TestInstallClaudeLandsAssets 校验全新落盘：agents / commands（带
// frontmatter）/ skills 副本 / settings.json，以及清单登记。
func TestInstallClaudeLandsAssets(t *testing.T) {
	root := t.TempDir()
	res, err := InstallClaudePlatform(root, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallClaudePlatform 失败: %v", err)
	}
	created := map[string]bool{}
	for _, c := range res.Created {
		created[c] = true
	}

	for _, a := range ccplatform.Agents() {
		rel := ccplatform.AgentDir + "/" + a.Name
		if !created[rel] {
			t.Errorf("代理未落盘 %s", rel)
		}
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil || string(raw) != a.Content {
			t.Errorf("%s 内容与内嵌资产不一致", rel)
		}
	}
	// 命令必须带 description frontmatter（落盘与模板同走 CommandFile）。
	for _, name := range []string{"start", "continue", "finish-work"} {
		rel := ccplatform.CommandDir + "/specrune-" + name + ".md"
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("命令未落盘 %s: %v", rel, rerr)
		}
		if !strings.HasPrefix(string(raw), "---\ndescription: ") {
			t.Errorf("%s 缺 description frontmatter", rel)
		}
	}
	// 技能副本：每个技能的每个文件都在 .claude/skills/ 下，内容与共享根同源。
	skillFiles := 0
	for _, s := range skillsAll(t) {
		rel := ccplatform.SkillsDir + "/" + s.Name + "/" + s.Rel
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("技能副本未落盘 %s: %v", rel, rerr)
		}
		if string(raw) != s.Content {
			t.Errorf("%s 内容与 assets 单源不一致", rel)
		}
		skillFiles++
	}
	if skillFiles < 8 {
		t.Errorf("技能文件数 %d 异常偏少（8 个技能至少各一份 SKILL.md）", skillFiles)
	}

	// settings.json：全新安装等于默认模板。
	raw, err := os.ReadFile(filepath.Join(root, ccplatform.SettingsPath))
	if err != nil {
		t.Fatalf("settings.json 未落盘: %v", err)
	}
	if string(raw) != ccplatform.SettingsJSON() {
		t.Error("全新安装的 settings.json 应等于默认模板")
	}
}

// TestInstallClaudeSettingsMergePreservesUser 校验合并三态：已有用户
// hooks / env 的 settings 上安装，用户条目保留、我们的条目补齐。
func TestInstallClaudeSettingsMergePreservesUser(t *testing.T) {
	root := t.TempDir()
	setting := filepath.Join(root, ccplatform.SettingsPath)
	user := `{
  "model": "opus",
  "env": {"MY_KEY": "x"},
  "hooks": {
    "SessionStart": [
      {"matcher": "startup", "hooks": [{"type": "command", "command": "echo hi"}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "echo stop"}]}
    ]
  }
}`
	if err := os.MkdirAll(filepath.Dir(setting), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(setting, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallClaudePlatform 失败: %v", err)
	}
	raw, err := os.ReadFile(setting)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("合并后 settings 不是合法 JSON: %v", err)
	}
	if doc["model"] != "opus" {
		t.Error("用户顶层键 model 被丢")
	}
	env := doc["env"].(map[string]any)
	if env["MY_KEY"] != "x" {
		t.Error("用户 env 键被丢")
	}
	if env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"] != "1" {
		t.Error("env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR 未补")
	}
	hooks := doc["hooks"].(map[string]any)
	// Stop 事件是用户的，必须原样保留。
	stop := hooks["Stop"].([]any)
	if len(stop) != 1 || !strings.Contains(marshal(t, stop[0]), "echo stop") {
		t.Errorf("用户 Stop hooks 被动了: %v", stop)
	}
	// SessionStart 的 startup 分组：用户条目 + 我们的条目并存。
	session := hooks["SessionStart"].([]any)
	startup := findMatcherGroup(t, session, "startup")
	inner := startup["hooks"].([]any)
	if len(inner) != 2 {
		t.Errorf("startup 分组应有用户+specrune 两条，got %d", len(inner))
	}
	// clear / compact 分组补齐。
	findMatcherGroup(t, session, "clear")
	findMatcherGroup(t, session, "compact")
	if _, ok := hooks["UserPromptSubmit"].([]any); !ok {
		t.Error("UserPromptSubmit 未补")
	}
}

// TestInstallClaudeSettingsIdempotent 校验幂等：二次安装不叠加条目。
func TestInstallClaudeSettingsIdempotent(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ccplatform.SettingsPath))
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	hooks := doc["hooks"].(map[string]any)
	count := 0
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, _ := x["command"].(string); c == ccplatform.HookCommand {
				count++
			}
			for _, vv := range x {
				walk(vv)
			}
		case []any:
			for _, vv := range x {
				walk(vv)
			}
		}
	}
	walk(hooks)
	if count != 4 { // startup + clear + compact + UserPromptSubmit
		t.Errorf("二次安装后我们的 hook 条目数 = %d，want 4（幂等失败）", count)
	}
}

// TestInstallClaudeSettingsBadJSONPreserved 校验坏 JSON 三态：保留原文件、
// skipped、备注可执行；且结构不可控的跳过不得认领清单（重记哈希会污染基线）。
func TestInstallClaudeSettingsBadJSONPreserved(t *testing.T) {
	root := t.TempDir()
	setting := filepath.Join(root, ccplatform.SettingsPath)
	if err := os.MkdirAll(filepath.Dir(setting), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "{ not json"
	if err := os.WriteFile(setting, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := NewWriteRecorder()
	res, err := InstallClaudePlatform(root, false, rec)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(setting)
	if string(raw) != bad {
		t.Error("坏 JSON 应保留原文件未改动")
	}
	if rec.Tracked()[ccplatform.SettingsPath] {
		t.Error("结构不可控的跳过不得认领——那会把我们没写过的内容记成基线")
	}
	skipped := false
	for _, s := range res.Skipped {
		if s == ccplatform.SettingsPath {
			skipped = true
		}
	}
	if !skipped {
		t.Errorf("settings.json 应记 skipped，got %v", res.Skipped)
	}
	noted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "不是合法 JSON") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("应给出可执行备注，got %v", res.Notes)
	}
}

// TestClaudeSettingsUpdateTemplateMergesUserKeys 锁定 update 的合并目标：
// 目标必须从当前磁盘内容出发（保留用户键、补齐我方条目），而不是出厂模板
// ——直接取模板会在 update 判成 auto-update 的那一刻把用户配置冲掉。
func TestClaudeSettingsUpdateTemplateMergesUserKeys(t *testing.T) {
	current := `{
  "model": "opus",
  "env": {"MY_KEY": "x"},
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "echo stop"}]}]
  }
}`
	target, ok := ClaudeSettingsUpdateTemplate(current)
	if !ok {
		t.Fatal("合法 JSON 应可合并")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(target), &doc); err != nil {
		t.Fatalf("合并目标不是合法 JSON: %v", err)
	}
	if doc["model"] != "opus" {
		t.Error("用户顶层键丢失")
	}
	env := doc["env"].(map[string]any)
	if env["MY_KEY"] != "x" || env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"] != "1" {
		t.Errorf("env 合并结果不对: %v", env)
	}
	hooks := doc["hooks"].(map[string]any)
	if _, ok := hooks["Stop"].([]any); !ok {
		t.Error("用户 hooks 事件丢失")
	}
	for _, matcher := range claudeSessionMatchers {
		findMatcherGroup(t, hooks["SessionStart"].([]any), matcher)
	}
	if _, ok := hooks["UserPromptSubmit"].([]any); !ok {
		t.Error("UserPromptSubmit 未补齐")
	}
	// 目标必须是规范字节形态（与 init 写出形态一致），否则「无变化」会被
	// 判成差量。
	if !strings.HasSuffix(target, "}\n") {
		t.Errorf("合并目标应以规范 JSON + 换行收尾: %q", target)
	}
	// 幂等：对目标再算一次必须逐字节不变。
	if twice, ok := ClaudeSettingsUpdateTemplate(target); !ok || twice != target {
		t.Error("合并目标应幂等")
	}
}

// TestClaudeSettingsUpdateTemplateUnchangedKeepsBytes 锁定「无需改动」路径：
// 目标逐字节等于磁盘原文（含用户自己的格式），AnalyzeChanges 才能判 Unchanged、
// 零写入；换成重新序列化会在用户改过格式时产生假差量。
func TestClaudeSettingsUpdateTemplateUnchangedKeepsBytes(t *testing.T) {
	if target, ok := ClaudeSettingsUpdateTemplate(ccplatform.SettingsJSON()); !ok || target != ccplatform.SettingsJSON() {
		t.Error("默认 settings 的目标应逐字节等于磁盘原文")
	}
}

// TestClaudeSettingsUpdateTemplateRefusesUnmergeable 锁定不可合并的拒绝路径：
// 非法 JSON 与结构不可控（hooks / env 不是对象）必须原样返回 ok=false，
// 调用方（UpdateTemplateSet）据此把该路径排除出模板集——本次不写不删它。
func TestClaudeSettingsUpdateTemplateRefusesUnmergeable(t *testing.T) {
	cases := map[string]string{
		"非法 JSON":    `{broken`,
		"hooks 不是对象": `{"hooks": "wrong"}`,
		"env 不是对象":   `{"env": []}`,
	}
	for name, current := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := ClaudeSettingsUpdateTemplate(current)
			if ok || got != current {
				t.Fatalf("不可合并的输入必须原样返回且 ok=false（ok=%v）", ok)
			}
		})
	}
}

// TestClaudeSettingsUpdateTemplateToleratesNonObjectArrayElements 锁定合并内核
// 对「数组里混入非对象元素」的容忍：跳过并原样保留，不得单值断言 panic。
// update/ablate 的剪枝路径（prune→UpdateTemplateSet）也会走到这个内核，panic
// 会让只读命令整个崩掉。
func TestClaudeSettingsUpdateTemplateToleratesNonObjectArrayElements(t *testing.T) {
	cases := map[string]string{
		"事件数组里的字符串元素":         `{"hooks":{"SessionStart":["oops"]}}`,
		"分组内 hooks 数组里的字符串元素": `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":["oops"]}]}}`,
	}
	for name, current := range cases {
		t.Run(name, func(t *testing.T) {
			target, ok := ClaudeSettingsUpdateTemplate(current)
			if !ok {
				t.Fatal("非对象数组元素应被跳过而不是判为不可合并")
			}
			if !strings.Contains(target, `"oops"`) {
				t.Errorf("用户的非对象元素被丢弃: %s", target)
			}
			var doc map[string]any
			if err := json.Unmarshal([]byte(target), &doc); err != nil {
				t.Fatalf("合并目标不是合法 JSON: %v", err)
			}
			hooks := doc["hooks"].(map[string]any)
			for _, matcher := range claudeSessionMatchers {
				findMatcherGroup(t, hooks["SessionStart"].([]any), matcher)
			}
			// 幂等：对目标再算一次必须逐字节不变。
			if twice, ok := ClaudeSettingsUpdateTemplate(target); !ok || twice != target {
				t.Error("合并目标应幂等")
			}
		})
	}
}

// TestUpdateTemplateSetToleratesNonObjectArrayElements 是上一条的路径级形态：
// 本 diff 让 update/ablate 的剪枝（prune→UpdateTemplateSet）也走合并内核，
// 非对象数组元素不得让只读命令 panic，用户元素须保留在目标里。
func TestUpdateTemplateSetToleratesNonObjectArrayElements(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath))
	writeFile(t, abs, `{"hooks":{"SessionStart":["oops"]}}`)

	target, ok := UpdateTemplateSet(root)[ccplatform.SettingsPath]
	if !ok {
		t.Fatal("非对象数组元素应被跳过而不是把路径排除出模板集")
	}
	if !strings.Contains(target, "oops") {
		t.Error("用户的非对象元素在 update 目标里被丢弃")
	}
}

// TestUpdateTemplateSetKeepsClaudeUserKeys 是 prd 验收的包内形态：用户往
// settings.json 加了自己的键、又缺了我方一个事件条目，update 的目标内容必须
// 同时保留用户键、补齐我方条目——而不是拿纯净出厂模板整体替换。
func TestUpdateTemplateSetKeepsClaudeUserKeys(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath))
	var doc map[string]any
	if err := json.Unmarshal([]byte(readFile(t, abs)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["model"] = "opus"
	delete(doc["hooks"].(map[string]any), "UserPromptSubmit")
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, abs, string(out))

	target, ok := UpdateTemplateSet(root)[ccplatform.SettingsPath]
	if !ok {
		t.Fatal("已配置平台的 settings.json 必须进模板集")
	}
	var merged map[string]any
	if err := json.Unmarshal([]byte(target), &merged); err != nil {
		t.Fatalf("合并目标不是合法 JSON: %v", err)
	}
	if merged["model"] != "opus" {
		t.Error("用户键在 update 目标里丢失")
	}
	hooks := merged["hooks"].(map[string]any)
	if _, ok := hooks["UserPromptSubmit"].([]any); !ok {
		t.Error("我方缺失的事件条目未补齐")
	}
	for _, matcher := range claudeSessionMatchers {
		findMatcherGroup(t, hooks["SessionStart"].([]any), matcher)
	}
}

// TestClaudeSkippedFilesRespectOwnership 锁定认领门禁：跳过分支只在磁盘内容
// 与本次模板逐字节一致时认领；改过的文件不得重记哈希（那会把改动刷成 update
// 的基线，让后续 update 静默覆盖）。
func TestClaudeSkippedFilesRespectOwnership(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	agent := ccplatform.AgentDir + "/" + ccplatform.Agents()[0].Name
	writeFile(t, filepath.Join(root, filepath.FromSlash(agent)), "user edit")

	rec := NewWriteRecorder()
	if _, err := InstallClaudePlatform(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if rec.Tracked()[agent] {
		t.Error("改过的生成文件不得在跳过分支被认领")
	}
	untouched := ccplatform.AgentDir + "/" + ccplatform.Agents()[1].Name
	if !rec.Tracked()[untouched] {
		t.Error("未改动的跳过分支仍应认领（保留所有权）")
	}
	if got := readFile(t, filepath.Join(root, filepath.FromSlash(agent))); got != "user edit" {
		t.Error("跳过分支不得改动磁盘")
	}
}

// TestInstallClaudeSettingsUserMatcherMoved 校验幂等判据按 matcher 分组：
// 用户把 startup 分组挪成 resume，重装只补齐自己的三个 matcher，
// resume 里那条（用户的结构）不动、也不重复追加。
func TestInstallClaudeSettingsUserMatcherMoved(t *testing.T) {
	root := t.TempDir()
	// 先正常安装一次。
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	// 用户把 startup 分组里的 specrune 条目挪进 resume 分组（或别的结构）。
	setting := filepath.Join(root, ccplatform.SettingsPath)
	raw, _ := os.ReadFile(setting)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	session := doc["hooks"].(map[string]any)["SessionStart"].([]any)
	var kept []any
	for _, g := range session {
		if m, _ := g.(map[string]any)["matcher"].(string); m == "startup" {
			g.(map[string]any)["matcher"] = "resume"
		}
		kept = append(kept, g)
	}
	doc["hooks"].(map[string]any)["SessionStart"] = kept
	out, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(setting, out, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	// resume 分组里那条是用户挪的（不动），重装补齐 startup/clear/compact
	// 三条：resume 1 + 三 matcher 3 + UserPromptSubmit 1 = 5。
	raw2, _ := os.ReadFile(setting)
	count := strings.Count(string(raw2), ccplatform.HookCommand)
	if count != 5 {
		t.Errorf("HookCommand 出现 %d 次，want 5（补齐三 matcher，不动用户结构）", count)
	}
	// 再装一次幂等：仍是 5。
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	raw3, _ := os.ReadFile(setting)
	if count := strings.Count(string(raw3), ccplatform.HookCommand); count != 5 {
		t.Errorf("二次重装后 HookCommand 出现 %d 次，want 5（幂等失败）", count)
	}
}

func skillsAll(t *testing.T) []struct{ Name, Rel, Content string } {
	t.Helper()
	var out []struct{ Name, Rel, Content string }
	for _, s := range assets.Skills() {
		out = append(out, struct{ Name, Rel, Content string }{s.Name, s.Rel, s.Content})
	}
	return out
}

func findMatcherGroup(t *testing.T, groups []any, matcher string) map[string]any {
	t.Helper()
	for _, g := range groups {
		group, ok := g.(map[string]any)
		if !ok {
			continue
		}
		if m, _ := group["matcher"].(string); m == matcher {
			return group
		}
	}
	t.Fatalf("缺 matcher %q 分组: %v", matcher, groups)
	return nil
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestInitProjectClaudeOnly 校验 scaffold 分发：init 单选 claude 落齐
// `.claude/` 与共享技能根，且 platforms 能列出 claude。
func TestInitProjectClaudeOnly(t *testing.T) {
	root := t.TempDir()
	res, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"claude"}})
	if err != nil {
		t.Fatalf("init --claude 失败: %v", err)
	}
	// 核心落位抽查。
	for _, rel := range []string{
		".claude/settings.json",
		".claude/agents/specrune-implement.md",
		".claude/commands/specrune-start.md",
		".claude/skills/specrune-brainstorm/SKILL.md",
		SharedSkillDir + "/specrune-meta/SKILL.md", // 共享根照装
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("未落盘 %s: %v", rel, err)
		}
	}
	if len(res.Notes) > 0 {
		t.Logf("notes: %v", res.Notes)
	}
	configured := ConfiguredPlatforms(root)
	if !configured["claude"] || !configured[PlatformShared] {
		t.Errorf("ConfiguredPlatforms 应含 claude+shared，实际 %v", configured)
	}
	infos := ConfiguredPlatformInfos(root)
	if len(infos) != 1 || infos[0].ID != "claude" || infos[0].DisplayName != "Claude Code" {
		t.Errorf("platforms 展示异常: %v", infos)
	}
}

// TestInitProjectThreePlatforms 校验三平台同给：三家目录与共享根共存。
func TestInitProjectThreePlatforms(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"pi", "opencode", "claude"}}); err != nil {
		t.Fatalf("三平台 init 失败: %v", err)
	}
	for _, dir := range []string{".pi", ".opencode", ".claude", ".agents/skills"} {
		if fi, err := os.Stat(filepath.Join(root, dir)); err != nil || !fi.IsDir() {
			t.Errorf("目录缺失 %s: %v", dir, err)
		}
	}
}

// TestInitProjectUnknownPlatformStillRejected 校验未知平台照旧报错。
func TestInitProjectUnknownPlatformStillRejected(t *testing.T) {
	root := t.TempDir()
	_, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"unknown-platform"}})
	if err == nil || !strings.Contains(err.Error(), "claude / codex / opencode / pi / none") {
		t.Fatalf("未知平台应报错并提示新清单（ID 字典序），got: %v", err)
	}
}
