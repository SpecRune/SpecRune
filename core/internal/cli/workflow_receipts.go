package cli

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/specrune"
)

// 回执中的身份和结果不能由后一个同名或大小写不同的字段覆盖。
// v2 默认拒绝重复键、精确匹配字段名，再拒绝所有未匹配的成员。
func decodeWorkflowJSON(raw []byte, dst any) error {
	if jsonv2.Unmarshal(raw, dst, jsonv2.RejectUnknownMembers(true)) != nil {
		return errors.New("工作流参数无效")
	}
	return nil
}

// 普通命令找不到项目时可回退起点。观察必须在实际工作树内找到项目，
// 不能越过家目录或独立仓库（含以 .git 文件标识的工作树）。
func workflowProject(cwd string) string {
	start, err := filepath.EvalSymlinks(cwd)
	if err != nil || !filepath.IsAbs(start) {
		return ""
	}
	home, _ := os.UserHomeDir()
	homeInfo, _ := os.Stat(home)
	for dir := start; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() || dir != start && os.SameFile(info, homeInfo) {
			break
		}
		if file, err := os.Lstat(filepath.Join(dir, disk.DirWorkflow, disk.FileWorkflowMD)); err == nil && file.Mode().IsRegular() {
			return dir
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
			break
		}
	}
	return ""
}

// 请求中的路径仅用于核对。桥不允许借帧参数读写另一个工作树，也不从
// 调用进程继承会话身份。新方法的错误和旧方法一样在帧内返回。
func (a *App) hookWorkflow(method string, params json.RawMessage, resp *hookResponse) error {
	root := workflowProject(a.Cwd)
	decode := func(dst any, supplied *string) error {
		if err := decodeWorkflowJSON(params, dst); err != nil {
			return err
		}
		// 比较实际目录，兼容 macOS /var 别名和 Windows 大小写。
		if root == "" || !filepath.IsAbs(*supplied) || disk.IsFilesystemRoot(root) || config.ProjectDisabled(root) {
			return errors.New("工作流项目不可用")
		}
		here, err := os.Stat(root)
		target, terr := os.Stat(*supplied)
		if err != nil || terr != nil || !os.SameFile(here, target) {
			return errors.New("工作流项目与当前工作树不符")
		}
		return nil
	}
	if method == "workflow.record" {
		var req struct {
			RepoRoot   string `json:"repoRoot"`
			ContextKey string `json:"contextKey"`
			specrune.WorkflowInput
		}
		if err := decode(&req, &req.RepoRoot); err != nil {
			return err
		}
		return specrune.RecordWorkflowEvent(root, req.ContextKey, req.WorkflowInput)
	}
	var req struct {
		RepoRoot string `json:"repoRoot"`
		Schema   int    `json:"schema"`
		Epoch    string `json:"epoch"`
		After    uint64 `json:"after"`
	}
	req.Schema = specrune.WorkflowSchema
	if err := decode(&req, &req.RepoRoot); err != nil {
		return err
	}
	window, err := specrune.ReadWorkflowWindow(root, req.Epoch, req.After, req.Schema)
	if err != nil {
		return err
	}
	resp.Window = window
	return nil
}
