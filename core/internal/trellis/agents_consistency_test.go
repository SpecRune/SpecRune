package trellis

// 三平台 specrune-research 证据卡模板的一致性护栏（req:cli-commands#option-registration-background / req:sessions-memory#session-record-authoritative）。
//
// 这份模板活在六处：三份源（ccplatform/ocplatform/piplatform 的
// agents/specrune-research.md，编译期嵌入）与三份安装副本（各平台
// AgentDir 下，随 init 写进仓库）。2026-10-07 补 req:sessions-memory#session-record-authoritative URL 形态时六处
// 靠手工同步——与 quality-guidelines「改流程措辞同改 4 处」同族：漏一
// 处不报错，只是下一份调查报告的卡又回到旧形态。锁三件事：模板含
// req:sessions-memory#session-record-authoritative URL 形态、三份源的 Evidence card 节同构、安装副本与源逐字节一致。

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/trellis/ccplatform"
	"specrune/internal/trellis/ocplatform"
	"specrune/internal/trellis/piplatform"
)

// evidenceCardSection 抽 `## Evidence card` 节正文（到下一个二级标题）。
// 三份源的这一节应当逐字同构；frontmatter 与工具清单是平台差异，不比。
func evidenceCardSection(doc string) string {
	const heading = "## Evidence card"
	start := strings.Index(doc, heading)
	if start < 0 {
		return ""
	}
	rest := doc[start+len(heading):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		return doc[start : start+len(heading)+end+1]
	}
	return doc[start:]
}

func TestResearchAgentEvidenceCardConsistency(t *testing.T) {
	const name = "specrune-research.md"
	sources := []struct {
		id   string
		dir  string
		body string
	}{}
	for _, a := range ccplatform.Agents() {
		if a.Name == name {
			sources = append(sources, struct {
				id   string
				dir  string
				body string
			}{"cc", ccplatform.AgentDir, a.Content})
		}
	}
	for _, a := range ocplatform.Agents() {
		if a.Name == name {
			sources = append(sources, struct {
				id   string
				dir  string
				body string
			}{"oc", ocplatform.AgentDir, a.Content})
		}
	}
	for _, a := range piplatform.Agents() {
		if a.Name == name {
			sources = append(sources, struct {
				id   string
				dir  string
				body string
			}{"pi", piplatform.AgentDir, a.Content})
		}
	}
	if len(sources) != 3 {
		t.Fatalf("三平台应各有 %s，实得 %d 份", name, len(sources))
	}

	// URL 示例行与 req:sessions-memory#session-record-authoritative 指引：主代理照模板派调查员，模板缺了 URL 形态，
	// 外部仓库调研就只会落相对路径卡（doctor 全报悬空，req:sessions-memory#session-record-authoritative 落空）。
	// 精确到整行的等值匹配：Contains 遇「8 空格缩进包含 6 空格锚」这类
	// 子串形态毫无防御（quality-guidelines「锁形态必须精确等值」），而
	// 缩进错了 YAML 就错位，调查员照抄出的是坏卡。
	const urlEntry = "      - path: https://github.com/<org>/<repo>/blob/<rev>/<path>"
	for _, s := range sources {
		if !slices.Contains(strings.Split(s.body, "\n"), urlEntry) {
			t.Errorf("%s 源的模板缺 req:sessions-memory#session-record-authoritative URL 示例行 %q", s.id, urlEntry)
		}
		if !strings.Contains(s.body, "http(s)://") || !strings.Contains(s.body, "req:sessions-memory#session-record-authoritative") {
			t.Errorf("%s 源的模板缺 req:sessions-memory#session-record-authoritative 指引（应同时含 http(s):// 与 req:sessions-memory#session-record-authoritative）", s.id)
		}
	}

	// 三份源的 Evidence card 节同构：防「改一份漏两份」。
	want := evidenceCardSection(sources[0].body)
	if want == "" {
		t.Fatal("cc 源缺 Evidence card 节，同构基准不存在")
	}
	for _, s := range sources[1:] {
		if got := evidenceCardSection(s.body); got != want {
			t.Errorf("%s 源的 Evidence card 节与 cc 不同构：\n got: %q\nwant: %q", s.id, got, want)
		}
	}

	// 安装副本与源逐字节一致：源改了、init 没跑，用户拿到的还是旧模板。
	// 安装位不存在的仓库（如上游不收录该平台的安装副本）跳过——「存在
	// 才锁」：锁的是「副本落后于源」，不是「仓库必须有哪些目录」。
	for _, s := range sources {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(s.dir), name))
		if os.IsNotExist(err) {
			t.Logf("%s 安装位（%s/%s）本仓不存在，跳过副本一致性", s.id, s.dir, name)
			continue
		}
		if err != nil {
			t.Fatalf("读 %s 安装副本失败: %v", s.id, err)
		}
		if string(raw) != s.body {
			t.Errorf("%s 安装副本（%s/%s）与嵌入源不一致，跑 specrune init --force 刷新", s.id, s.dir, name)
		}
	}
}
