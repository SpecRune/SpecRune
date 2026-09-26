package daemon

import (
	"strings"
	"testing"
)

// 新版 npm（node 26 / npm 10+ 实测）的 .cmd shim 是两段式模板：
// dp0 由 :find_dp0 段计算，入口写成 "%dp0%\..."，shim 里不再出现
// 内联的 %~dp0。曾经只认旧模板的正则把所有新装机器上的子代理派发
// 打成「无法解析入口脚本」，两种形态都必须钉死在回归用例里。
const (
	shimLegacy = "@ECHO off\r\n" +
		"node \"%~dp0\\node_modules\\@earendil-works\\pi-coding-agent\\dist\\bundle\\cli.js\" %*\r\n"

	// 逐行对应本机实测 shim（npm 10+ / node 26），含入口之前的
	// IF EXIST 段——它里面出现 %dp0%\node.exe，正好钉死提取只认
	// .js 结尾、不被前置的 .exe 行带偏。
	shimModern = "@ECHO off\r\n" +
		"GOTO start\r\n" +
		":find_dp0\r\n" +
		"SET dp0=%~dp0\r\n" +
		"EXIT /b\r\n" +
		":start\r\n" +
		"SETLOCAL\r\n" +
		"CALL :find_dp0\r\n" +
		"\r\n" +
		"IF EXIST \"%dp0%\\node.exe\" (\r\n" +
		"  SET \"_prog=%dp0%\\node.exe\"\r\n" +
		") ELSE (\r\n" +
		"  SET \"_prog=node\"\r\n" +
		"  SET PATHEXT=%PATHEXT:;.JS;=;%\r\n" +
		")\r\n" +
		"\r\n" +
		"endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  " +
		"\"%dp0%\\node_modules\\@earendil-works\\pi-coding-agent\\dist\\bundle\\cli.js\" %*\r\n"
)

// 斜杠路径期望值：shimEntryRel 返回纯 / 路径，两种平台下同值。
const wantEntry = "node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js"

func TestShimEntryRelLegacyTemplate(t *testing.T) {
	got, err := shimEntryRel(shimLegacy)
	if err != nil {
		t.Fatalf("旧模板解析失败: %v", err)
	}
	if got != wantEntry {
		t.Fatalf("旧模板入口不符: got %q want %q", got, wantEntry)
	}
}

func TestShimEntryRelModernTemplate(t *testing.T) {
	got, err := shimEntryRel(shimModern)
	if err != nil {
		t.Fatalf("新版两段式模板解析失败: %v", err)
	}
	if got != wantEntry {
		t.Fatalf("新版模板入口不符: got %q want %q", got, wantEntry)
	}
}

func TestShimEntryRelNoEntry(t *testing.T) {
	_, err := shimEntryRel("@ECHO off\r\necho hello\r\n")
	if err == nil {
		t.Fatal("无入口脚本的 shim 应当报错")
	}
	if !strings.Contains(err.Error(), "CreateProcess") {
		t.Fatalf("错误信息应保留可操作的处置提示, got: %v", err)
	}
}
