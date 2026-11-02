package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"specrune/internal/specrune/codexplatform"
)

func TestCodexInstallMergesAndScrubsUserHooks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	user := `{"description":"mine","hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]},"custom":true}`
	if err := os.WriteFile(path, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	recorder := NewWriteRecorder()
	if _, err := InstallCodexPlatform(root, false, recorder); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallCodexPlatform(root, false, recorder); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("重复安装不应叠加 hooks")
	}
	var doc map[string]any
	if err := json.Unmarshal(first, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["custom"] != true || doc["description"] != "mine" {
		t.Fatal("用户的其它 hooks.json 内容丢失")
	}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "SubagentStart"} {
		groups := doc["hooks"].(map[string]any)[event].([]any)
		found := false
		for _, group := range groups {
			found = found || isSpecRuneCodexHook(group)
		}
		if !found {
			t.Fatalf("%s 缺少 SpecRune hook", event)
		}
	}
	scrub := ScrubCodexHooks(string(first))
	if scrub.FullyEmpty || strings.Contains(scrub.Content, "specrune codex-hook") || !strings.Contains(scrub.Content, "my-hook") {
		t.Fatalf("擦除后应只剩用户 hook: %+v", scrub)
	}
	if PlatformOfTemplate(codexplatform.HooksPath) != "codex" || PlatformTemplates()[codexplatform.HooksPath] != codexplatform.HooksJSON() {
		t.Fatal("Codex hooks 未登记为平台模板")
	}
	for _, agent := range codexplatform.Agents() {
		rel := codexplatform.AgentDir + "/" + agent.Name
		if PlatformTemplates()[rel] != agent.Content || PlatformOfTemplate(rel) != "codex" {
			t.Fatalf("Codex 代理未登记为平台模板: %s", rel)
		}
	}
}

func TestCodexHooksInvalidUserConfigIsPreserved(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, action, note, err := mergeCodexHooks(root)
	if err != nil || action != "skipped" || note == "" {
		t.Fatalf("坏配置应保留并提示: %s %s %v", action, note, err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "{broken" {
		t.Fatal("坏配置被改写")
	}
	recorder := NewWriteRecorder()
	if _, err := InstallCodexPlatform(root, false, recorder); err != nil {
		t.Fatal(err)
	}
	if recorder.Tracked()[codexplatform.HooksPath] {
		t.Fatal("未安装的用户配置不应被清单认领")
	}
}

func TestCodexUninstallPlanKeepsUserHooks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitProject(root, InitParams{Developer: "tester", Platforms: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	plan, err := BuildManagedRemovalPlan(root, LoadHashes(root), BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range plan.Modifications {
		if item.PosixPath == codexplatform.HooksPath {
			if item.Result.FullyEmpty || !strings.Contains(item.Result.Content, "my-hook") || strings.Contains(item.Result.Content, "specrune codex-hook") {
				t.Fatalf("卸载规划误删用户 Hook: %+v", item.Result)
			}
			return
		}
	}
	t.Fatal("混合所有权 hooks.json 未走擦除规划")
}

func TestCodexPreinstalledHooksAreOwnedForUninstall(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(codexplatform.HooksJSON()), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitProject(root, InitParams{Developer: "tester", Platforms: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	if LoadHashes(root)[codexplatform.HooksPath] == "" {
		t.Fatal("已存在的 SpecRune Hook 未记入清单")
	}
	plan, err := BuildManagedRemovalPlan(root, LoadHashes(root), BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range plan.Deletions {
		if item.PosixPath == codexplatform.HooksPath {
			return
		}
	}
	t.Fatal("卸载规划未删除只含自有 Hook 的文件")
}

func TestCodexHooksUpdateTemplateKeepsUserAndRefreshesOwned(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &doc); err != nil {
		t.Fatal(err)
	}
	hooks := doc["hooks"].(map[string]any)
	start := hooks["SessionStart"].([]any)
	start[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["timeout"] = float64(1)
	hooks["SessionStart"] = append(start, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "my-hook"}}})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := CodexHooksUpdateTemplate(string(raw))
	if !strings.Contains(updated, "my-hook") || strings.Contains(updated, `"timeout": 1`) {
		t.Fatalf("用户 Hook 应保留，自有 Hook 应升级: %s", updated)
	}
	if twice, ok := CodexHooksUpdateTemplate(updated); !ok || twice != updated {
		t.Fatal("更新模板应幂等")
	}
	for _, malformed := range []string{`{broken`, `{"hooks":{"SessionStart":"wrong-shape"}}`} {
		if got, ok := CodexHooksUpdateTemplate(malformed); ok || got != malformed {
			t.Fatalf("不能用默认模板覆盖无法安全合并的用户文件: %s", malformed)
		}
	}
}

func TestCodexMixedGroupOwnership(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &doc); err != nil {
		t.Fatal(err)
	}
	group := doc["hooks"].(map[string]any)["SessionStart"].([]any)[0].(map[string]any)
	group["matcher"] = "user-matcher"
	group["hooks"] = append(group["hooks"].([]any), map[string]any{"type": "command", "command": "my-hook", "timeout": float64(13)})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallCodexPlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(installed), "specrune codex-hook") != 3 {
		t.Fatalf("重复安装: %s", installed)
	}
	// Exercise update and removal directly on the mixed input, independently of init.
	updated, ok := CodexHooksUpdateTemplate(string(raw))
	if !ok {
		t.Fatal("混合组应可合并")
	}
	directScrub := ScrubCodexHooks(string(raw))
	if strings.Contains(directScrub.Content, "specrune codex-hook") || !strings.Contains(directScrub.Content, "my-hook") {
		t.Fatalf("混合组卸载残留: %s", directScrub.Content)
	}
	if strings.Count(updated, "specrune codex-hook") != 3 {
		t.Fatalf("重复更新: %s", updated)
	}
	if got, ok := CodexHooksUpdateTemplate(updated); !ok || got != updated {
		t.Fatal("更新不幂等")
	}
	scrub := ScrubCodexHooks(updated)
	if strings.Contains(scrub.Content, "specrune codex-hook") || !strings.Contains(scrub.Content, "my-hook") || !strings.Contains(scrub.Content, "user-matcher") || !strings.Contains(scrub.Content, `"timeout": 13`) {
		t.Fatalf("错误擦除: %s", scrub.Content)
	}
}

// TestScrubCodexHooksToleratesMalformedArrayElements 锁 codex 侧擦除器对畸形
// 数组元素的容忍：分组数组里混入 null / 数字 / 字符串时不得 panic，我方那条
// 命令照摘、其余元素与分组原样保留。codex 的 hooks.json 与 cc 一样是用户
// 手写的混合所有权文件。
func TestScrubCodexHooksToleratesMalformedArrayElements(t *testing.T) {
	in := `{"hooks":{"SessionStart":[null,42,"str",{"hooks":[` +
		`{"command":"specrune codex-hook"},null,"mine"]}]}}`
	got := ScrubCodexHooks(in)

	if got.FullyEmpty {
		t.Fatalf("还有用户元素时不该判成全空:\n%s", got.Content)
	}
	if strings.Contains(got.Content, "specrune codex-hook") {
		t.Errorf("我方命令应当被摘掉:\n%s", got.Content)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.Content), &doc); err != nil {
		t.Fatalf("擦除结果不是合法 JSON: %v", err)
	}
	groups := doc["hooks"].(map[string]any)["SessionStart"].([]any)
	// 非对象分组（null/42/"str"）不是我们的分组，原样保留；我方那条摘掉后
	// 分组里还剩 null 与 "mine"，分组本身也必须留下。
	if len(groups) != 4 {
		t.Fatalf("分组数应为 4，实际 %d: %v", len(groups), groups)
	}
	if !containsAllLiterals(t, got.Content, []string{"null", "42", `"str"`, `"mine"`}) {
		t.Errorf("用户元素未逐个保留:\n%s", got.Content)
	}
}

// TestScrubCodexHooksKeepsFullyMalformedGroups 锁「非我方分组原值返回」：
// 整份 hooks 里没有我方命令时，擦除不得改写任何分组。
func TestScrubCodexHooksKeepsFullyMalformedGroups(t *testing.T) {
	in := `{"hooks":{"SessionStart":[null,42,"str",{"hooks":[null,"mine"]}]}}`
	got := ScrubCodexHooks(in)
	if got.FullyEmpty {
		t.Fatal("全是用户分组时不该判成全空")
	}
	var doc, want map[string]any
	if err := json.Unmarshal([]byte(got.Content), &doc); err != nil {
		t.Fatalf("擦除结果不是合法 JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc, want) {
		t.Errorf("无我方条目时不应改写任何分组:\n got %v\nwant %v", doc, want)
	}
}

func TestCodexMixedHooksAblateRestore(t *testing.T) {
	root := t.TempDir()
	t.Setenv(AblationStateRootEnv, t.TempDir())
	path := filepath.Join(root, ".codex", "hooks.json")
	writeFile(t, path, `{"hooks":{"SessionStart":[{"matcher":"user-matcher","hooks":[{"type":"command","command":"my-hook"},{"type":"command","command":"specrune codex-hook"}]}]}}`)
	if _, err := InitProject(root, InitParams{Developer: "tester", Platforms: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	original := readFile(t, path)
	hashes := LoadHashes(root)
	plan, err := BuildManagedRemovalPlan(root, hashes, BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := buildEntriesForTest(root, plan)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := StageAblationTransaction(StageAblationInput{ProjectRoot: root, ConfiguredPlatforms: []string{"codex"}, Manifest: hashes, Entries: entries}, StageAblationOptions{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range plan.Modifications {
		writeFile(t, m.AbsPath, m.Result.Content)
	}
	for _, d := range plan.Deletions {
		if !isWorkflowPath(d.PosixPath) {
			if err := os.RemoveAll(d.AbsPath); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.RemoveAll(filepath.Join(root, DirWorkflow)); err != nil {
		t.Fatal(err)
	}
	remaining := readFile(t, path)
	if !strings.Contains(remaining, "my-hook") || !strings.Contains(remaining, "user-matcher") || strings.Contains(remaining, "specrune codex-hook") {
		t.Fatalf("user hook ownership lost: %s", remaining)
	}
	if err := VerifyAblatedState(tx); err != nil {
		t.Fatal(err)
	}
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAblationTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := RestoreAblationTransaction(reloaded, RestoreAblationOptions{DeleteAfterRestore: true}); err != nil {
		t.Fatal(err)
	}
	if restored := readFile(t, path); restored != original {
		t.Fatal("hooks not restored byte-for-byte")
	}
	if restored := LoadHashes(root); len(restored) != len(hashes) {
		t.Fatal("manifest not restored")
	}
}

func TestCodexInitRepairsMatcherCoverage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, codexplatform.HooksPath)
	writeFile(t, path, `{"hooks":{"SessionStart":[{"matcher":"startup","custom":true,"hooks":[{"type":"command","command":"my-hook"},{"type":"command","command":"specrune codex-hook"}]}],"SubagentStart":[{"matcher":"^specrune_implement$","hooks":[{"type":"command","command":"specrune codex-hook"}]}]}}`)
	if _, err := InstallCodexPlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	first := readFile(t, path)
	var doc map[string]any
	if err := json.Unmarshal([]byte(first), &doc); err != nil {
		t.Fatal(err)
	}
	hooks := doc["hooks"].(map[string]any)
	for event, want := range map[string]string{"SessionStart": "", "SubagentStart": "^specrune_(implement|check|research)$"} {
		count := 0
		for _, g := range hooks[event].([]any) {
			group := g.(map[string]any)
			if isSpecRuneCodexHook(group) {
				count++
				matcher, _ := group["matcher"].(string)
				if matcher != want {
					t.Fatalf("%s matcher=%q", event, matcher)
				}
			}
		}
		if count != 1 {
			t.Fatalf("%s registered %d times", event, count)
		}
	}
	user := hooks["SessionStart"].([]any)[0].(map[string]any)
	if user["matcher"] != "startup" || user["custom"] != true || !strings.Contains(first, "my-hook") {
		t.Fatal("lost user group")
	}
	if _, err := InstallCodexPlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != first {
		t.Fatal("repeated init changed hooks")
	}
}

func TestCodexReinitRecoversAgentOwnership(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "tester", Platforms: []string{"codex"}}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(HashesPath(root)); err != nil {
		t.Fatal(err)
	}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	hashes := LoadHashes(root)
	plan, err := BuildManagedRemovalPlan(root, hashes, BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range codexplatform.Agents() {
		rel := codexplatform.AgentDir + "/" + agent.Name
		if _, ok := hashes[rel]; !ok {
			t.Errorf("missing ownership: %s", rel)
		}
		found := false
		for _, d := range plan.Deletions {
			if d.PosixPath == rel {
				found = true
			}
		}
		if !found {
			t.Errorf("uninstall omits %s", rel)
		}
	}
}

// TestCodexSkippedAgentsRespectOwnership 锁定跳过分支的认领门禁（2026-10-11
// 语义修正）：只有磁盘内容与本次模板逐字节一致才认领。旧行为「清单里有条目
// 即认领」会把用户改动后的内容重记成哈希基线，后续 update 判成 auto-update
// 静默覆盖——本用例的第二个子用例就是那条路径的回归锚。
func TestCodexSkippedAgentsRespectOwnership(t *testing.T) {
	agent := codexplatform.Agents()[0]
	rel := codexplatform.AgentDir + "/" + agent.Name

	t.Run("内容等于模板时认领", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), agent.Content)
		recorder := NewWriteRecorder()
		if _, err := InstallCodexPlatform(root, false, recorder); err != nil {
			t.Fatal(err)
		}
		if !recorder.Tracked()[rel] {
			t.Fatal("未改动的既存模板应被认领（清单丢失时靠它恢复所有权）")
		}
	})

	t.Run("改过时不认领", func(t *testing.T) {
		root := t.TempDir()
		content := "user-maintained agent"
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
		// 清单里已有条目也不豁免门禁：owned 且内容被改动时不得重记哈希。
		if err := SaveHashes(root, TemplateHashes{rel: ComputeHash("previous template")}); err != nil {
			t.Fatal(err)
		}
		recorder := NewWriteRecorder()
		if _, err := InstallCodexPlatform(root, false, recorder); err != nil {
			t.Fatal(err)
		}
		if recorder.Tracked()[rel] {
			t.Fatal("改过的文件不得认领——重记哈希会污染基线")
		}
		if readFile(t, filepath.Join(root, filepath.FromSlash(rel))) != content {
			t.Fatal("跳过分支不得改动磁盘")
		}
	})
}

// TestCodexInstalledByMarker 锁定痕迹判据（req:backend/storage-guidelines#platform-detection）：
// `.codex/` 目录与用户自建的 agent TOML 都不算证据，只有本工具写入的 hook 命令或
// 我们登记过的 agent 落位才算。坏 JSON 与不可读文件必须容错为 false。
func TestCodexInstalledByMarker(t *testing.T) {
	marker := codexplatform.Agents()[0].Name

	cases := []struct {
		name string
		root func(t *testing.T) string
		want bool
	}{
		{"空仓库", func(t *testing.T) string { return t.TempDir() }, false},
		{"只有 .codex 目录", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, codexplatform.PlatformDir, "placeholder"), "x")
			return root
		}, false},
		{"只有用户自建 agent", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.AgentDir), "mine.toml"), "x")
			return root
		}, false},
		{"只有用户的 hooks", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)),
				`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`)
			return root
		}, false},
		{"hooks 含我方命令", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)),
				`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"specrune codex-hook"}]}]}}`)
			return root
		}, true},
		{"我们登记的 agent 落位", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.AgentDir), marker), "x")
			return root
		}, true},
		{"hooks 非法 JSON", func(t *testing.T) string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)), "{broken")
			return root
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (codexPlatform{}).InstalledByMarker(tc.root(t)); got != tc.want {
				t.Fatalf("InstalledByMarker=%v，期望 %v", got, tc.want)
			}
		})
	}
}
