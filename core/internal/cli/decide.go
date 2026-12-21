package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"specrune/internal/jev"
	"specrune/internal/specrune"
)

const decideMaxInputBytes = 16 * 1024

// decideTestDeps 是 decide 命令的测试注入点；生产路径为 nil。
type decideTestDeps struct {
	getenv      func(string) string
	now         func() time.Time
	client      *jev.Client
	writeRecord func(string, jev.DecisionRecord) error
}

type decideOutput struct {
	SchemaVersion int                `json:"schema_version"`
	Outcome       string             `json:"outcome"`
	Reason        string             `json:"reason"`
	Suggestion    *string            `json:"suggestion"`
	Probabilities map[string]float64 `json:"probabilities"`
	Confidence    *float64           `json:"confidence"`
	Threshold     float64            `json:"threshold"`
	Model         string             `json:"model"`
	Pack          string             `json:"pack"`
	LatencyMS     int64              `json:"latency_ms"`
	AuditID       string             `json:"audit_id"`
	Audited       bool               `json:"audited"`
}

const decideUsage = "用法: specrune decide request-route --text-file <路径|-> [--has-active-task] [--json]"

var decideSubcommands = []string{"request-route"}

func (a *App) decideHelp() {
	fmt.Fprint(a.Stdout, `用法: specrune decide request-route --text-file <路径|-> [--has-active-task] [--json]

可选的 Jev 新请求分流建议（decisions.jev.enabled 默认 false）。
  --text-file <路径|->   调用方显式提交的用户消息文本（≤16384 UTF-8 字节；- 为 stdin）
  --has-active-task      当前是否已有绑定任务（默认 false）
  --json                 输出稳定 JSON 字段

只返回建议：不改任务、工作流或状态；配置关闭时绝不出网。
`)
}

func (a *App) cmdDecide(args []string) error {
	if len(args) == 0 {
		return usagef("%s", decideUsage)
	}
	if decideHelpRequested(args) {
		a.decideHelp()
		return nil
	}
	if args[0] != "request-route" {
		return usagef("未知 decide 子命令: %s（可选: request-route）\n%s", args[0], decideUsage)
	}
	flags := parseArgs(args[1:], "json", "has-active-task")
	if err := validateDecideFlags(flags); err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	textFile, _ := flags.raw("text-file")
	out, err := a.runDecideRequestRoute(root, textFile, flags.boolFlag("has-active-task"))
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printDecideText(out)
}

func decideHelpRequested(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		return true
	}
	for _, arg := range args[1:] {
		if arg == "help" || arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

func validateDecideFlags(flags *argSet) error {
	if len(flags.positional) > 0 {
		return usagef("decide request-route 不接受位置参数: %s\n%s", strings.Join(flags.positional, " "), decideUsage)
	}
	allowed := map[string]bool{"text-file": true, "repo": true, "json": true, "has-active-task": true}
	for name := range flags.flags {
		if !allowed[name] {
			return usagef("decide request-route 不支持选项 --%s\n%s", name, decideUsage)
		}
	}
	for name := range flags.bools {
		if !allowed[name] {
			return usagef("decide request-route 不支持选项 --%s\n%s", name, decideUsage)
		}
	}
	textFile, ok := flags.raw("text-file")
	if !ok || textFile == "" {
		return usagef("缺少 --text-file <路径|->\n%s", decideUsage)
	}
	return nil
}

func newDecideOutput() decideOutput {
	return decideOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultJevModel,
		Threshold:     specrune.DefaultJevRequestRouteThreshold,
		Pack:          jev.RequestRoutePack,
	}
}

func fallbackDecideOutput(out decideOutput, reason string) decideOutput {
	out.Outcome = jev.OutcomeFallback
	out.Reason = reason
	out.Suggestion = nil
	out.Probabilities = nil
	out.Confidence = nil
	return out
}

func auditFailedDecideOutput(out decideOutput) decideOutput {
	out.Outcome = jev.OutcomeFallback
	out.Reason = jev.ReasonAuditError
	out.Suggestion = nil
	out.Audited = false
	return out
}

func (a *App) decideNow() time.Time {
	if a.decideDeps != nil && a.decideDeps.now != nil {
		return a.decideDeps.now()
	}
	return time.Now()
}

func (a *App) decideAPIKey() string {
	if a.decideDeps != nil && a.decideDeps.getenv != nil {
		return strings.TrimSpace(a.decideDeps.getenv("TYPESAFE_API_KEY"))
	}
	return strings.TrimSpace(os.Getenv("TYPESAFE_API_KEY"))
}

func (a *App) decideHTTPClient(baseURL string) *jev.Client {
	if a.decideDeps != nil && a.decideDeps.client != nil {
		return a.decideDeps.client
	}
	return jev.NewClientForBaseURL(baseURL)
}

func (a *App) decideWriteRecord(repoRoot string, rec jev.DecisionRecord) error {
	if a.decideDeps != nil && a.decideDeps.writeRecord != nil {
		return a.decideDeps.writeRecord(repoRoot, rec)
	}
	return jev.WriteDecisionRecord(repoRoot, rec)
}

func (a *App) readDecideText(textFile string) ([]byte, error) {
	var r io.Reader
	if textFile == "-" {
		if a.Stdin == nil {
			r = bytes.NewReader(nil)
		} else {
			r = a.Stdin
		}
	} else {
		path := textFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.Cwd, path)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("读取 --text-file 失败: %w", err)
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	raw, err := io.ReadAll(io.LimitReader(r, decideMaxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取 --text-file 失败: %w", err)
	}
	return raw, nil
}

func (a *App) runDecideRequestRoute(repoRoot, textFile string, hasActiveTask bool) (decideOutput, error) {
	start := time.Now()
	out := newDecideOutput()
	finish := func(o decideOutput) (decideOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	cfg, err := specrune.LoadConfig(repoRoot)
	if err != nil {
		return finish(fallbackDecideOutput(out, jev.ReasonInvalidConfig))
	}
	settings, err := cfg.JevSettings()
	if err != nil {
		return finish(fallbackDecideOutput(out, jev.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.RequestRouteThreshold
	if !settings.Enabled {
		return finish(fallbackDecideOutput(out, jev.ReasonDisabled))
	}
	apiKey := a.decideAPIKey()
	if apiKey == "" {
		return finish(fallbackDecideOutput(out, jev.ReasonMissingCredentials))
	}
	raw, err := a.readDecideText(textFile)
	if err != nil {
		return decideOutput{}, err
	}
	if len(raw) == 0 || len(raw) > decideMaxInputBytes || !utf8.Valid(raw) || len(bytes.TrimSpace(raw)) == 0 {
		return finish(fallbackDecideOutput(out, jev.ReasonInvalidInput))
	}

	request := jev.NewRequestRouteRequest(string(raw), hasActiveTask, settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev jev.Evaluation
	if callErr != nil {
		ev = jev.Evaluation{Outcome: jev.OutcomeFallback, Reason: jev.CallErrorReason(callErr)}
	} else {
		ev = jev.EvaluateResponse(response, settings.Model, settings.RequestRouteThreshold, hasActiveTask)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestion = ev.Suggestion
	out.Probabilities = ev.Probabilities
	out.Confidence = ev.Confidence

	now := a.decideNow()
	id, idErr := jev.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := jev.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           jev.RequestRoutePack,
		ModelRequested: settings.Model,
		ModelReturned:  ev.ModelReturned,
		Threshold:      settings.RequestRouteThreshold,
		Outcome:        ev.Outcome,
		Reason:         ev.Reason,
		Suggestion:     ev.Suggestion,
		Probabilities:  ev.Probabilities,
		Confidence:     ev.Confidence,
		LatencyMS:      out.LatencyMS,
		Usage:          ev.Usage,
		Input:          jev.InputDigest(raw),
	}
	if err := a.decideWriteRecord(repoRoot, rec); err != nil {
		return auditFailedDecideOutput(out), nil
	}
	out.Audited = true
	return out, nil
}

func formatDecideNumber(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func (a *App) printDecideText(out decideOutput) error {
	var b strings.Builder
	fmt.Fprintf(&b, "schema_version: %d\n", out.SchemaVersion)
	fmt.Fprintf(&b, "outcome: %s\n", out.Outcome)
	fmt.Fprintf(&b, "reason: %s\n", out.Reason)
	if out.Suggestion == nil {
		b.WriteString("suggestion: null\n")
	} else {
		fmt.Fprintf(&b, "suggestion: %s\n", *out.Suggestion)
	}
	if out.Probabilities == nil {
		b.WriteString("probabilities: null\n")
	} else {
		for _, label := range jev.RequestRouteLabels() {
			fmt.Fprintf(&b, "probabilities.%s: %s\n", label, formatDecideNumber(out.Probabilities[label]))
		}
	}
	if out.Confidence == nil {
		b.WriteString("confidence: null\n")
	} else {
		fmt.Fprintf(&b, "confidence: %s\n", formatDecideNumber(*out.Confidence))
	}
	fmt.Fprintf(&b, "threshold: %s\n", formatDecideNumber(out.Threshold))
	fmt.Fprintf(&b, "model: %s\n", out.Model)
	fmt.Fprintf(&b, "pack: %s\n", out.Pack)
	fmt.Fprintf(&b, "latency_ms: %d\n", out.LatencyMS)
	fmt.Fprintf(&b, "audit_id: %s\n", out.AuditID)
	fmt.Fprintf(&b, "audited: %t\n", out.Audited)
	_, err := io.WriteString(a.Stdout, b.String())
	return err
}
