package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/tracker"
)

func writeFillTrackerConfig(t *testing.T, root, section string) string {
	t.Helper()
	path := filepath.Join(disk.WorkflowDir(root), disk.FileConfig)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "session_commit_message: \"chore: record session\"\n" + section
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestFillExternalTrackerFieldsOnlyFillsGaps：空位补上、已有值逐字不动、注释与
// 段外内容不受影响。这是「老仓库切 online」能过 Validate 的唯一保证。
func TestFillExternalTrackerFieldsOnlyFillsGaps(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  # 平台：github | gitlab | azure-devops\n"+
		"  mode: local\n"+
		"  type: github\n"+
		"  owner:\n"+
		"  token_env: KEEP_ME\n"+
		"\n"+
		"max_journal_lines: 2000\n")

	changed, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "NEW_TOKEN_ENV",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("应有字段被补上")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{"  owner: o\n", "  project: r\n", "  token_env: KEEP_ME\n", "# 平台：github | gitlab | azure-devops\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q：\n%s", want, got)
		}
	}
	if strings.Contains(got, "NEW_TOKEN_ENV") {
		t.Error("非空缺的键不该被改写")
	}
	if !strings.HasSuffix(got, "max_journal_lines: 2000\n") {
		t.Errorf("段外内容被改动：\n%s", got)
	}
	// 补完必须能通过 tracker.Config 的校验：这是切 online 的唯一目的。
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段丢了")
	}
	if err := ext.Validate(); err != nil {
		t.Fatalf("补完仍过不了 Validate: %v（%+v）", err, *ext)
	}
}

// TestFillExternalTrackerFieldsKeepsSectionIndent：段内是 4 空格缩进时，补键与改
// mode 都得跟着用 4 空格。写死两个空格会造出「第 N 行缩进意外加深」，而解析器
// 一报错整份 config.yaml 就读不出来——比不补还坏。
// TestExternalTrackerWorkItemTypeRoundTrip：work_item_type 读取、写盘、补空位三处都要打通。
func TestExternalTrackerWorkItemTypeRoundTrip(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  mode: online\n"+
		"  type: azure-devops\n"+
		"  owner: o\n"+
		"  project: p\n"+
		"  token_env: T\n"+
		"  work_item_type:\n")
	changed, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "online", Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T", WorkItemType: "User Story",
	})
	if err != nil || !changed {
		t.Fatalf("fill failed: changed=%v err=%v", changed, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "  work_item_type: 'User Story'\n") {
		t.Errorf("work_item_type 未写入或未加引号:\n%s", raw)
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok || ext.WorkItemType != "User Story" {
		t.Fatalf("work_item_type 读回不对: %+v ok=%v", ext, ok)
	}
	if err := ext.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestFillExternalTrackerFieldsKeepsSectionIndent(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"    mode: local\n"+
		"    type: github\n"+
		"    owner:\n"+
		"    project: r\n"+
		"    token_env: KEEP\n")

	if _, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP",
	}); err != nil {
		t.Fatal(err)
	}
	if err := config.SetTrackerMode(root, "online"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"    mode: online\n", "    owner: o\n"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("缺少 %q：\n%s", want, raw)
		}
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatalf("缩进被写坏，config.yaml 读不出来: %v", err)
	}
	ext, ok := cfg.ExternalTrackerSection()
	if !ok {
		t.Fatal("段丢了")
	}
	if err := ext.Validate(); err != nil {
		t.Fatalf("补完仍过不了 Validate: %v（%+v）", err, *ext)
	}
}

// 只认字面空串时，被引号包住的空值永远补不上——段过不了 Validate，而
// 没有任何入口能把那个空引号改掉。
func TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  mode: local\n"+
		"  type: github\n"+
		"  owner: ''\n"+
		"  project: \"\"\n"+
		"  token_env: KEEP "+"# 保留注释\n"+
		"  base_url: null\n")

	changed, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP",
		BaseURL: "https://ghe.corp/api/v3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("引号空值与 null 都算空位")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{
		"  owner: o\n",
		"  project: r\n",
		"  base_url: 'https://ghe.corp/api/v3'\n",
		"  token_env: KEEP # 保留注释\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q：\n%s", want, got)
		}
	}
}

// TestFillExternalTrackerFieldsIgnoresNestedKeys：嵌套映射里的同名键不是段内顶层
// 字段。把 `extra.token_env` 当成 `token_env` 会漏补真空位，写回的仍是一条坏配置。
func TestFillExternalTrackerFieldsIgnoresNestedKeys(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  mode: local\n"+
		"  type: github\n"+
		"  owner: o\n"+
		"  project: r\n"+
		"  extra:\n"+
		"    token_env: NESTED\n")

	changed, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "GITHUB_TOKEN",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("顶层 token_env 确实缺着，应补上")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, "  token_env: GITHUB_TOKEN\n") {
		t.Errorf("顶层 token_env 未补：\n%s", got)
	}
	if !strings.Contains(got, "    token_env: NESTED\n") {
		t.Errorf("嵌套值被误改：\n%s", got)
	}
}

// TestFillExternalTrackerFieldsKeepsTrailingComment：就地补空值时行尾注释必须
// 保住，且注释前的空白也要带回去——少了它 `owner: o# 注释` 会被解析成 `o# 注释`
// 一个坏值（stripYAMLComment 只在 `#` 前是空白时认注释），没有报错、没有提示。
func TestFillExternalTrackerFieldsKeepsTrailingComment(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  mode: local\n"+
		"  type: github\n"+
		"  owner:   # 自托管时填\n"+
		"  project: r\n"+
		"  token_env: KEEP\n")

	if _, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP",
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段丢了")
	}
	// 断言解析回来的值，不是行文本：行文本对上而解析结果是坏值，正是这个 bug。
	if ext.Owner != "o" {
		t.Errorf("owner = %q，应为 o（注释前的空白丢了就会粘成坏值）", ext.Owner)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "  owner: o   # 自托管时填\n") {
		t.Errorf("行尾注释与其前的空白应原样保留：\n%s", raw)
	}
}

// TestFillExternalTrackerFieldsNoopWhenComplete：字段齐全时不写盘（不碰 mtime、
// 不制造 diff），并报告 changed=false。
func TestFillExternalTrackerFieldsNoopWhenComplete(t *testing.T) {
	root := t.TempDir()
	path := writeFillTrackerConfig(t, root, ""+
		"external_tracker:\n"+
		"  mode: local\n"+
		"  type: github\n"+
		"  owner: o\n"+
		"  project: r\n"+
		"  token_env: KEEP_ME\n")

	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := config.FillExternalTrackerFields(root, tracker.Config{
		Mode: "local", Type: "gitlab", Owner: "OTHER", Project: "OTHER", TokenEnv: "OTHER",
	})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("字段齐全时不该报告改动")
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("字段齐全时不该重写文件")
	}
}
