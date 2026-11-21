package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// pointerHost 描述一个宿主的命令面。
//
// 三个宿主的守护必须同一套判据：命令由插件安装器落盘、技能由
// `specrune skills install` 落盘，两条升级路径会各自漂移；`--force` 还会把
// 用户收敛过的副本覆盖回旧全文。claude 把技能与命令按**同名**并列展示
// （issue #119）；pi 另外注册 `/skill:<name>`，与命令不同名；opencode 用
// `specrune/` 命名空间。三者的重复正文同样要收。
type pointerHost struct {
	adapter string
	dir     []string // 仓库根相对的插件命令目录
	prefix  string   // 插件文件名前缀；claude 的命令名是 `specrune-<name>`
	// skillRoot 是宿主自己的技能根：命令先指这里，跨宿主的 `.agents/skills`
	// 只作兜底出现（claude 独有本条，因为只有它额外装一份宿主根）。
	skillRoot string
}

// sharedSkillRoot 是所有宿主共用的技能根：claude 把宿主根放前面、它作兜底。
const sharedSkillRoot = ".agents/skills"

var pointerHosts = []pointerHost{
	{adapter: "claude", dir: []string{"plugins", "claude", "commands"}, prefix: "specrune-", skillRoot: ".claude/skills"},
	{adapter: "opencode", dir: []string{"plugins", "opencode", "commands"}, skillRoot: sharedSkillRoot},
	{adapter: "pi", dir: []string{"plugins", "pi", "prompts"}, skillRoot: sharedSkillRoot},
}

// pointerTargets 是命令基名 → 技能名。
//
// `start` 没有同名技能（`specrune-start` 于 10-24 删除），与 `next` 共用
// `specrune-next` 的路由正文。表里没有的基名直接判红：新增命令时必须显式决定
// 它指向哪个技能，而不是悄悄回退到「自带步骤」的旧形态。
var pointerTargets = map[string]string{
	"start":       "specrune-next",
	"next":        "specrune-next",
	"finish-work": "specrune-finish-work",
}

// pointerBannedSteps 是复制正文的典型痕迹：指针自己不该复述任何一步。
//
// 这五条是字面量兜底，真正封住「另写一份流程」的是 specruneCallRe 的白名单：
// 只允许 `specrune skills install`，其余子命令一律判红。
var pointerBannedSteps = []string{
	"specrune context --mode record",
	"specrune context --mode phase --step",
	"specrune session record",
	"specrune task archive",
	"specrune task finish",
}

// hostByAdapter 按名字取宿主配置，避免测试依赖 pointerHosts 的顺序。
func hostByAdapter(t *testing.T, adapter string) pointerHost {
	t.Helper()
	for _, host := range pointerHosts {
		if host.adapter == adapter {
			return host
		}
	}
	t.Fatalf("未登记的宿主 %q", adapter)
	return pointerHost{}
}

// specruneCallRe 抓命令正文里对 CLI 的调用：`specrune <子命令> [<二级>]`。
//
// 只认「specrune + 空白」，`specrune-next` 这类技能名不会命中。指针唯一该做的
// 是让用户装技能，所以白名单只有 `skills install`。
var specruneCallRe = regexp.MustCompile(`specrune\s+([a-z][a-z-]*)(?:\s+([a-z][a-z-]*))?`)

// commandBase 把插件文件名折成 pointerTargets 的键（`specrune-next` → `next`）。
func commandBase(host pointerHost, file string) string {
	name := strings.TrimSuffix(file, ".md")
	return strings.TrimPrefix(name, host.prefix)
}

// hostCommands 读一个宿主的插件命令目录，返回文件名（含 .md）→ 正文。
//
// 读真实文件而不是编译期副本：被装进用户宿主目录的正是这些文件。
func hostCommands(t *testing.T, host pointerHost) map[string]string {
	t.Helper()
	dir := filepath.Join(append([]string{"..", "..", ".."}, host.dir...)...)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读 %s 命令目录 %s 失败: %v", host.adapter, filepath.Join(host.dir...), err)
	}
	cmds := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("读 %s 命令 %s 失败: %v", host.adapter, e.Name(), err)
		}
		cmds[e.Name()] = string(raw)
	}
	if len(cmds) == 0 {
		t.Fatalf("%s 命令目录为空，守护已失去意义", host.adapter)
	}
	return cmds
}

// skillBodies 读全部技能的 SKILL.md，返回技能名 → 正文。
func skillBodies() map[string]string {
	out := map[string]string{}
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		out[s.Name] = s.Content
	}
	return out
}

// frontmatterValue 从一段 markdown 的首个 `---` 块里取 key 的值。
//
// 手写行级拆分而不是引 yaml，理由同 doctor_skills.go：宿主就是这么解析的，
// 宽松解析器会放过宿主读不出来的头。CRLF 先归一，免得 Windows 检出时
// 断言整段失效（同一处理见 parseSkillFrontmatter）。
func frontmatterValue(t *testing.T, body, key string) string {
	t.Helper()
	body = strings.ReplaceAll(body, "\r\n", "\n")
	rest, ok := strings.CutPrefix(body, "---\n")
	if !ok {
		t.Fatalf("缺少起始 `---`")
	}
	head, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		t.Fatalf("frontmatter 未闭合")
	}
	for ln := range strings.SplitSeq(head, "\n") {
		k, v, found := strings.Cut(ln, ":")
		if !found || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.TrimSpace(v)
		// 块标量两边都会取到 `>` / `|`，逐字比较就成了拿哨兵比哨兵。
		if strings.HasPrefix(v, ">") || strings.HasPrefix(v, "|") {
			t.Fatalf("不支持块标量的 %s（`%s`）：本测试按单行取值比较", key, v)
		}
		return v
	}
	t.Fatalf("frontmatter 缺少 %s", key)
	return ""
}

// TestCommandsAreThinPointers 守护 K11 在三个平台的成立：命令只加载技能，
// 不复制正文；同名并列展示时 description 是唯一可见差异，必须逐字一致。
func TestCommandsAreThinPointers(t *testing.T) {
	skills := skillBodies()
	found := 0

	for _, host := range pointerHosts {
		cmds := hostCommands(t, host)
		// 目录非空不等于文件齐：删掉一条命令，正文断言会一条不剩地跳过。
		for base := range pointerTargets {
			if want := host.prefix + base + ".md"; cmds[want] == "" {
				t.Errorf("%s 缺命令 %s：start / next / finish-work 三份都要有", host.adapter, want)
			}
		}
		files := make([]string, 0, len(cmds))
		for file := range cmds {
			files = append(files, file)
		}
		sort.Strings(files)

		for _, file := range files {
			t.Run(host.adapter+"/"+file, func(t *testing.T) {
				body := cmds[file]
				base := commandBase(host, file)
				target, ok := pointerTargets[base]
				if !ok {
					t.Fatalf("%s 没有登记目标技能：新增命令必须在 pointerTargets 里显式决定指向哪个技能", file)
				}
				skillBody, ok := skills[target]
				if !ok {
					t.Fatalf("指向的技能 %s 不存在（assets.Skills() 里没有 SKILL.md）", target)
				}

				for _, want := range []string{
					target + "/SKILL.md",
					host.skillRoot + "/" + target + "/SKILL.md",
					"specrune skills install --adapter " + host.adapter,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("指针必须给出技能落位与安装提示，缺少 %q：\n%s", want, body)
					}
				}

				// 跨宿主根只有 claude 需要：`.agents/skills` 是共享根，单独装
				// Claude 的项目里可能没有；其它宿主的根就是 `.agents/skills`。
				if host.adapter == "claude" && !strings.Contains(body, ".agents/skills/"+target+"/SKILL.md") {
					t.Errorf("claude 指针必须给出 `.agents/skills` 兜底落位：\n%s", body)
				}

				for _, other := range pointerHosts {
					if other.adapter == host.adapter {
						continue
					}
					if hint := "--adapter " + other.adapter; strings.Contains(body, hint) {
						t.Errorf("命令只能给本宿主的安装提示，出现了 %q：\n%s", hint, body)
					}
					// `.agents/skills` 是共享根，claude 有意把它列为兜底；opencode 与
					// pi 的根也是它。只拦既非本宿主根、又非共享根的落位。
					if other.skillRoot != host.skillRoot && other.skillRoot != sharedSkillRoot {
						if foreign := other.skillRoot + "/" + target + "/SKILL.md"; strings.Contains(body, foreign) {
							t.Errorf("命令只能给本宿主的技能落位，出现了别的宿主根 %q：\n%s", foreign, body)
						}
					}
				}

				for _, banned := range pointerBannedSteps {
					if strings.Contains(body, banned) {
						t.Errorf("命令不应复制技能步骤，出现了 %q", banned)
					}
				}
				for _, m := range specruneCallRe.FindAllStringSubmatch(body, -1) {
					if got := strings.TrimSpace(m[1] + " " + m[2]); got != "skills install" {
						t.Errorf("指针只该让用户装技能，出现了 `specrune %s`：\n%s", got, body)
					}
				}

				got := frontmatterValue(t, body, "description")
				want := frontmatterValue(t, skillBody, "description")
				if got != want {
					t.Errorf("%s 的 description 与 `%s` 技能必须逐字一致\n命令: %s\n技能: %s",
						file, target, got, want)
				}

				found++
			})
		}
	}

	if found != len(pointerHosts)*len(pointerTargets) {
		t.Fatalf("只检查了 %d 条命令，应为 %d（三宿主 × start/next/finish-work）",
			found, len(pointerHosts)*len(pointerTargets))
	}
}

// TestClaudeFinishWorkCommandIsThinPointer 守护 issue #119 的修复边界。
//
// 泛化后的 TestCommandsAreThinPointers 已覆盖同一形态，这条保留 claude 侧的
// 具体落位断言：`.claude/skills` 在前、安装命令不得换成别的 adapter。
func TestClaudeFinishWorkCommandIsThinPointer(t *testing.T) {
	command, ok := hostCommands(t, hostByAdapter(t, "claude"))["specrune-finish-work.md"]
	if !ok {
		t.Fatal("claude 缺少 specrune-finish-work 命令")
	}

	for _, want := range []string{
		"specrune-finish-work",
		".claude/skills/specrune-finish-work/SKILL.md",
		"specrune skills install --adapter claude",
	} {
		if !strings.Contains(command, want) {
			t.Errorf("命令必须指向技能正文，缺少 %q", want)
		}
	}

	for _, banned := range []string{"specrune context --mode record", "specrune session record", "specrune task archive"} {
		if strings.Contains(command, banned) {
			t.Errorf("命令不应复制技能步骤，出现了 %q", banned)
		}
	}
}

// TestRepoInstalledCommandsMatchPluginSources 守护 dogfood 安装副本：仓库里
// `.opencode/commands/specrune/` 与 `.pi/prompts/specrune-*.md` 必须与插件源
// 逐字节一致，否则用户在本仓敲到的是另一份正文。
func TestRepoInstalledCommandsMatchPluginSources(t *testing.T) {
	pairs := []struct {
		label   string
		srcDir  []string
		dstDir  []string
		dstName func(string) string
	}{
		{"opencode", []string{"plugins", "opencode", "commands"}, []string{".opencode", "commands", "specrune"}, func(n string) string { return n }},
		{"pi", []string{"plugins", "pi", "prompts"}, []string{".pi", "prompts"}, func(n string) string { return "specrune-" + n }},
	}

	checked := 0
	for _, p := range pairs {
		src := filepath.Join(append([]string{"..", "..", ".."}, p.srcDir...)...)
		entries, err := os.ReadDir(src)
		if err != nil {
			t.Fatalf("读 %s 插件命令目录失败: %v", p.label, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			want, err := os.ReadFile(filepath.Join(src, e.Name()))
			if err != nil {
				t.Fatalf("读 %s 插件命令 %s 失败: %v", p.label, e.Name(), err)
			}
			rel := filepath.Join(append(append([]string{"..", "..", ".."}, p.dstDir...), p.dstName(e.Name()))...)
			got, err := os.ReadFile(rel)
			if err != nil {
				t.Errorf("%s 安装副本 %s 不存在或不可读：%v", p.label, filepath.ToSlash(rel), err)
				continue
			}
			if string(got) != string(want) {
				t.Errorf("%s 安装副本 %s 与插件源 `%s` 不一致：改插件源后要同步安装副本",
					p.label, filepath.ToSlash(rel), filepath.Join(append(p.srcDir, e.Name())...))
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("一条安装副本都没比对，守护已静默空转")
	}
}
