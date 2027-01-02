package doctor

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/workflow"
)

// PromptSurface 汇总面向模型的提示面体量，供 doctor 报告与减法评估使用。
// 单位统一为字节，不估算 token（不同模型分词器会制造假精度）。
type PromptSurface struct {
	Breadcrumbs BreadcrumbSurface `json:"breadcrumbs"`
	Skills      SkillSurface      `json:"skills"`
	Spec        SpecSurface       `json:"spec"`
}

// BreadcrumbSurface 是逐轮注入面包屑的体量：每个状态块正文（去首尾空白）的字节。
type BreadcrumbSurface struct {
	States   int    `json:"states"`
	Bytes    int    `json:"bytes"`
	MaxBytes int    `json:"maxBytes"`
	MaxState string `json:"maxState,omitempty"`
}

// SkillSurface 是受管技能 SKILL.md 正文的体量；项目与全局清单按各自基准计。
type SkillSurface struct {
	Skills int `json:"skills"`
	Bytes  int `json:"bytes"`
}

// SpecSurface 是规范树 .specrune/spec/**/*.md 的体量。
type SpecSurface struct {
	Files int `json:"files"`
	Bytes int `json:"bytes"`
}

// BuildPromptSurface 计算仓库的提示面体量。只读且 fail-soft：任何文件或清单
// 读不到都按缺失跳过，不返回错误，不影响 doctor 的 errors / warnings / 退出码。
func BuildPromptSurface(repoRoot string) *PromptSurface {
	return &PromptSurface{
		Breadcrumbs: breadcrumbSurface(repoRoot),
		Skills:      skillSurface(repoRoot),
		Spec:        specSurface(repoRoot),
	}
}

func breadcrumbSurface(repoRoot string) BreadcrumbSurface {
	w, err := workflow.LoadWorkflow(repoRoot)
	if err != nil {
		return BreadcrumbSurface{}
	}
	var out BreadcrumbSurface
	seen := map[string]bool{}
	for _, blk := range workflow.FindStateBlocks(w.Text) {
		if seen[blk.Name] {
			continue
		}
		seen[blk.Name] = true
		size := len(strings.TrimSpace(blk.Body))
		out.States++
		out.Bytes += size
		if size > out.MaxBytes {
			out.MaxBytes = size
			out.MaxState = blk.Name
		}
	}
	return out
}

func skillSurface(repoRoot string) SkillSurface {
	var out SkillSurface
	addManifest := func(manifestPath, baseDir string) {
		manifest, ok, err := install.LoadSkillsManifest(manifestPath)
		if err != nil || !ok || manifest == nil {
			return
		}
		seen := map[string]bool{}
		for _, f := range manifest.Files {
			if !strings.HasSuffix(f.Path, "/SKILL.md") {
				continue
			}
			key := filepath.ToSlash(f.Path)
			if seen[key] {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join(baseDir, filepath.FromSlash(key)))
			if rerr != nil {
				continue
			}
			seen[key] = true
			out.Skills++
			out.Bytes += len(raw)
		}
	}
	addManifest(install.ProjectSkillsManifestPath(repoRoot), repoRoot)
	for _, adapter := range install.SkillsAdapters {
		if globalRoot, err := install.SkillsGlobalRootForAdapter(adapter); err == nil {
			addManifest(filepath.Join(globalRoot, install.GlobalSkillsManifestName), globalRoot)
		}
	}
	return out
}

func specSurface(repoRoot string) SpecSurface {
	var out SpecSurface
	_ = filepath.WalkDir(disk.SpecDir(repoRoot, ""), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || !info.Mode().IsRegular() {
			return nil
		}
		out.Files++
		out.Bytes += int(info.Size())
		return nil
	})
	return out
}

// FormatPromptSurface 是 doctor 文本输出的单行摘要，与 JSON 字段一一对应。
func FormatPromptSurface(ps *PromptSurface) string {
	if ps == nil {
		return "提示面: 未计算"
	}
	maxPart := ""
	if ps.Breadcrumbs.MaxState != "" {
		maxPart = fmt.Sprintf("（最大 %s %d B）", ps.Breadcrumbs.MaxState, ps.Breadcrumbs.MaxBytes)
	}
	return fmt.Sprintf("提示面: 面包屑 %d 状态/%d B%s；技能 %d 个/%d B；规范 %d 文件/%d B",
		ps.Breadcrumbs.States, ps.Breadcrumbs.Bytes, maxPart,
		ps.Skills.Skills, ps.Skills.Bytes, ps.Spec.Files, ps.Spec.Bytes)
}
