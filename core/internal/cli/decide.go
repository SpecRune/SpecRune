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

	"specrune/internal/decisions"
	"specrune/internal/specrune"
)

const (
	decideMaxInputBytes    = 16 * 1024
	decideMaxSpecSideBytes = 8 * 1024
)

// decideTestDeps 是 decide 命令的测试注入点；生产路径为 nil。
type decideTestDeps struct {
	now         func() time.Time
	client      *decisions.Client
	writeRecord func(string, decisions.DecisionRecord) error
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

type decideReviewRiskOutput struct {
	SchemaVersion int                                   `json:"schema_version"`
	Outcome       string                                `json:"outcome"`
	Reason        string                                `json:"reason"`
	Suggestions   map[string]string                     `json:"suggestions"`
	Answers       map[string]decisions.AnswerEvaluation `json:"answers"`
	Threshold     float64                               `json:"threshold"`
	Model         string                                `json:"model"`
	Pack          string                                `json:"pack"`
	LatencyMS     int64                                 `json:"latency_ms"`
	AuditID       string                                `json:"audit_id"`
	Audited       bool                                  `json:"audited"`
}

const (
	decideUsage = "用法: specrune decide <request-route|review-risk|review-finding|spec-conflict|acceptance-verifiability> [选项]"

	decideRequestRouteUsage            = "用法: specrune decide request-route --text-file <路径|-> [--has-active-task] [--json]"
	decideReviewRiskUsage              = "用法: specrune decide review-risk --text-file <路径|-> [--json]"
	decideReviewFindingUsage           = "用法: specrune decide review-finding --text-file <路径|-> [--json]"
	decideSpecConflictUsage            = "用法: specrune decide spec-conflict --left-file <路径|-> --right-file <路径|-> [--json]"
	decideAcceptanceVerifiabilityUsage = "用法: specrune decide acceptance-verifiability --text-file <路径|-> [--json]"
)

var decideSubcommands = []string{"request-route", "review-risk", "review-finding", "spec-conflict", "acceptance-verifiability"}

func (a *App) cmdDecide(args []string) error {
	if len(args) == 0 {
		return usagef("%s", decideUsage)
	}
	sub, rest := args[0], args[1:]
	// 与 cmdTask 同构，首 token 定去留（req:cli-contract#cli-discovery-contract）：入口位的
	// help/-h/--help 打组帮助；已知入口的求助由入口自己判定（与这里是同一份文本）；未知入口
	// 后面跟着的 help 令牌不是求助。
	switch sub {
	case "help", "-h", "--help":
		a.decideHelp()
		return nil

	case "request-route":
		return a.cmdDecideRequestRoute(rest)
	case "review-risk":
		return a.cmdDecideReviewRisk(rest)
	case "review-finding":
		return a.cmdDecideReviewFinding(rest)
	case "spec-conflict":
		return a.cmdDecideSpecConflict(rest)
	case "acceptance-verifiability":
		return a.cmdDecideAcceptanceVerifiability(rest)
	}
	return usagef("未知 decide 子命令: %s（可选: request-route、review-risk、review-finding、spec-conflict、acceptance-verifiability）\n%s", sub, decideUsage)
}

// decideHelpRequested 是五个入口的求助判定，沿用 cmdDispatch 与 cmdTask 的约定：-h/--help 旗标，
// 或恰好一个取值为 help 的位置参数才是求助。选项的取值（--text-file help、--left-file=-h）、
// `--` 之后的 help 与带着别的参数的 help 都是数据，照常进入校验
// （req:cli-contract#cli-discovery-contract）。组级不走这里：cmdDecide 按首 token 分发，
// 未知入口带着 help 令牌同样是用法错误。
func decideHelpRequested(flags *argSet) bool {
	if flags.boolFlag("help", "h") {
		return true
	}
	// parseArgs 把 `--` 之后的 token 一并放进 positional，只有它记得那个终止符。
	return !flags.sawDashDash && len(flags.positional) == 1 && flags.positional[0] == "help"
}

func validateDecideFlagsFor(flags *argSet, subcommand string, allowed map[string]bool, required []string, usage string) error {
	if len(flags.positional) > 0 {
		return usagef("decide %s 不接受位置参数: %s\n%s", subcommand, strings.Join(flags.positional, " "), usage)
	}
	for name := range flags.flags {
		if !allowed[name] {
			return usagef("decide %s 不支持选项 --%s\n%s", subcommand, name, usage)
		}
	}
	for name := range flags.bools {
		if !allowed[name] {
			return usagef("decide %s 不支持选项 --%s\n%s", subcommand, name, usage)
		}
	}
	for _, name := range required {
		value, ok := flags.raw(name)
		if !ok || value == "" {
			return usagef("缺少 --%s <路径|->\n%s", name, usage)
		}
	}
	return nil
}

func validateDecideFlags(flags *argSet) error {
	return validateDecideFlagsFor(flags, "request-route",
		map[string]bool{"text-file": true, "repo": true, "json": true, "has-active-task": true},
		[]string{"text-file"}, decideRequestRouteUsage)
}

func (a *App) cmdDecideRequestRoute(args []string) error {
	flags := parseArgs(args, "json", "has-active-task")
	if decideHelpRequested(flags) {
		a.decideHelp()
		return nil
	}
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

func (a *App) cmdDecideReviewRisk(args []string) error {
	flags := parseArgs(args, "json")
	if decideHelpRequested(flags) {
		a.decideHelp()
		return nil
	}
	if err := validateDecideFlagsFor(flags, "review-risk",
		map[string]bool{"text-file": true, "repo": true, "json": true},
		[]string{"text-file"}, decideReviewRiskUsage); err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	textFile, _ := flags.raw("text-file")
	out, err := a.runDecideReviewRisk(root, textFile)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printDecideReviewRiskText(out)
}

func (a *App) cmdDecideReviewFinding(args []string) error {
	flags := parseArgs(args, "json")
	if decideHelpRequested(flags) {
		a.decideHelp()
		return nil
	}
	if err := validateDecideFlagsFor(flags, "review-finding",
		map[string]bool{"text-file": true, "repo": true, "json": true},
		[]string{"text-file"}, decideReviewFindingUsage); err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	textFile, _ := flags.raw("text-file")
	out, err := a.runDecideReviewFinding(root, textFile)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printDecideReviewRiskText(out)
}

func (a *App) cmdDecideSpecConflict(args []string) error {
	flags := parseArgs(args, "json")
	if decideHelpRequested(flags) {
		a.decideHelp()
		return nil
	}
	if err := validateDecideFlagsFor(flags, "spec-conflict",
		map[string]bool{"left-file": true, "right-file": true, "repo": true, "json": true},
		[]string{"left-file", "right-file"}, decideSpecConflictUsage); err != nil {
		return err
	}
	leftFile, _ := flags.raw("left-file")
	rightFile, _ := flags.raw("right-file")
	if leftFile == "-" && rightFile == "-" {
		return usagef("--left-file 与 --right-file 不能同时使用 stdin（-）\n%s", decideSpecConflictUsage)
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	out, err := a.runDecideSpecConflict(root, leftFile, rightFile)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printDecideText(out)
}

func (a *App) cmdDecideAcceptanceVerifiability(args []string) error {
	flags := parseArgs(args, "json")
	if decideHelpRequested(flags) {
		a.decideHelp()
		return nil
	}
	if err := validateDecideFlagsFor(flags, "acceptance-verifiability",
		map[string]bool{"text-file": true, "repo": true, "json": true},
		[]string{"text-file"}, decideAcceptanceVerifiabilityUsage); err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	textFile, _ := flags.raw("text-file")
	out, err := a.runDecideAcceptanceVerifiability(root, textFile)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printDecideText(out)
}

func newDecideOutput() decideOutput {
	return decideOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultDecisionsModel,
		Threshold:     specrune.DefaultDecisionsRequestRouteThreshold,
		Pack:          decisions.RequestRoutePack,
	}
}

func newSpecConflictDecideOutput() decideOutput {
	return decideOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultDecisionsModel,
		Threshold:     specrune.DefaultDecisionsSpecConflictThreshold,
		Pack:          decisions.SpecConflictPack,
	}
}

func newDecideReviewRiskOutput() decideReviewRiskOutput {
	return decideReviewRiskOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultDecisionsModel,
		Threshold:     specrune.DefaultDecisionsReviewRiskThreshold,
		Pack:          decisions.ReviewRiskPack,
	}
}

func newReviewFindingDecideOutput() decideReviewRiskOutput {
	return decideReviewRiskOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultDecisionsModel,
		Threshold:     specrune.DefaultDecisionsReviewFindingThreshold,
		Pack:          decisions.ReviewFindingPack,
	}
}

func newAcceptanceVerifiabilityDecideOutput() decideOutput {
	return decideOutput{
		SchemaVersion: 1,
		Model:         specrune.DefaultDecisionsModel,
		Threshold:     specrune.DefaultDecisionsAcceptanceVerifiabilityThreshold,
		Pack:          decisions.AcceptanceVerifiabilityPack,
	}
}

func fallbackDecideOutput(out decideOutput, reason string) decideOutput {
	out.Outcome = decisions.OutcomeFallback
	out.Reason = reason
	out.Suggestion = nil
	out.Probabilities = nil
	out.Confidence = nil
	return out
}

func auditFailedDecideOutput(out decideOutput) decideOutput {
	out.Outcome = decisions.OutcomeFallback
	out.Reason = decisions.ReasonAuditError
	out.Suggestion = nil
	out.Audited = false
	return out
}

func fallbackDecideReviewRiskOutput(out decideReviewRiskOutput, reason string) decideReviewRiskOutput {
	out.Outcome = decisions.OutcomeFallback
	out.Reason = reason
	out.Suggestions = nil
	out.Answers = nil
	return out
}

func auditFailedDecideReviewRiskOutput(out decideReviewRiskOutput) decideReviewRiskOutput {
	out.Outcome = decisions.OutcomeFallback
	out.Reason = decisions.ReasonAuditError
	out.Suggestions = nil
	out.Audited = false
	return out
}

func (a *App) decideNow() time.Time {
	if a.decideDeps != nil && a.decideDeps.now != nil {
		return a.decideDeps.now()
	}
	return time.Now()
}

// decideSettings 读取用户级语义判断配置。读不出来时向 stderr 写恰好一行诊断——只有
// 键路径或行号加问题，不含任何配置值——并返回 false，调用方按 fallback/invalid_config
// 失效关闭：stdout 契约与退出码不变，--json 的机器输出里不混入诊断。
func (a *App) decideSettings() (specrune.DecisionsSettings, bool) {
	cfg, err := specrune.LoadUserConfig()
	var settings specrune.DecisionsSettings
	if err == nil {
		settings, err = cfg.DecisionsSettings()
	}
	if err != nil {
		a.uiErr().Warn("! 语义判断配置无效，本次按 fallback/invalid_config 处理：%s", specrune.DecisionsConfigDiagnosis(err))
		return specrune.DecisionsSettings{}, false
	}
	return settings, true
}

func (a *App) decideHTTPClient(baseURL string) *decisions.Client {
	if a.decideDeps != nil && a.decideDeps.client != nil {
		return a.decideDeps.client
	}
	return decisions.NewClientForBaseURL(baseURL)
}

func (a *App) decideWriteRecord(repoRoot string, rec decisions.DecisionRecord) error {
	if a.decideDeps != nil && a.decideDeps.writeRecord != nil {
		return a.decideDeps.writeRecord(repoRoot, rec)
	}
	return decisions.WriteDecisionRecord(repoRoot, rec)
}

func (a *App) readDecideInput(flagName, inputPath string, limit int) ([]byte, error) {
	var r io.Reader
	if inputPath == "-" {
		if a.Stdin == nil {
			r = bytes.NewReader(nil)
		} else {
			r = a.Stdin
		}
	} else {
		path := inputPath
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.Cwd, path)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("读取 --%s 失败: %w", flagName, err)
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	raw, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("读取 --%s 失败: %w", flagName, err)
	}
	return raw, nil
}

func (a *App) readDecideText(textFile string) ([]byte, error) {
	return a.readDecideInput("text-file", textFile, decideMaxInputBytes)
}

func validDecideInput(raw []byte, limit int) bool {
	return len(raw) > 0 && len(raw) <= limit && utf8.Valid(raw) && len(bytes.TrimSpace(raw)) > 0
}

func (a *App) runDecideRequestRoute(repoRoot, textFile string, hasActiveTask bool) (decideOutput, error) {
	start := time.Now()
	out := newDecideOutput()
	finish := func(o decideOutput) (decideOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	settings, ok := a.decideSettings()
	if !ok {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.RequestRouteThreshold
	if !settings.Enabled {
		return finish(fallbackDecideOutput(out, decisions.ReasonDisabled))
	}
	apiKey := settings.APIKey
	if apiKey == "" && settings.APIKeyRequired {
		return finish(fallbackDecideOutput(out, decisions.ReasonMissingCredentials))
	}
	raw, err := a.readDecideText(textFile)
	if err != nil {
		return decideOutput{}, err
	}
	if !validDecideInput(raw, decideMaxInputBytes) {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidInput))
	}

	request := decisions.NewRequestRouteRequest(string(raw), hasActiveTask, settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev decisions.Evaluation
	if callErr != nil {
		ev = decisions.Evaluation{Outcome: decisions.OutcomeFallback, Reason: decisions.CallErrorReason(callErr)}
	} else {
		ev = decisions.EvaluateResponse(response, settings.Model, settings.RequestRouteThreshold, hasActiveTask)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestion = ev.Suggestion
	out.Probabilities = ev.Probabilities
	out.Confidence = ev.Confidence

	now := a.decideNow()
	id, idErr := decisions.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := decisions.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           decisions.RequestRoutePack,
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
		Input:          decisions.InputDigest(raw),
	}
	if err := a.decideWriteRecord(repoRoot, rec); err != nil {
		return auditFailedDecideOutput(out), nil
	}
	out.Audited = true
	return out, nil
}

func (a *App) runDecideReviewRisk(repoRoot, textFile string) (decideReviewRiskOutput, error) {
	start := time.Now()
	out := newDecideReviewRiskOutput()
	finish := func(o decideReviewRiskOutput) (decideReviewRiskOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	settings, ok := a.decideSettings()
	if !ok {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.ReviewRiskThreshold
	if !settings.Enabled {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonDisabled))
	}
	apiKey := settings.APIKey
	if apiKey == "" && settings.APIKeyRequired {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonMissingCredentials))
	}
	raw, err := a.readDecideText(textFile)
	if err != nil {
		return decideReviewRiskOutput{}, err
	}
	if !validDecideInput(raw, decideMaxInputBytes) {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonInvalidInput))
	}

	request := decisions.NewReviewRiskRequest(string(raw), settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev decisions.Evaluation
	if callErr != nil {
		ev = decisions.Evaluation{Outcome: decisions.OutcomeFallback, Reason: decisions.CallErrorReason(callErr)}
	} else {
		ev = decisions.EvaluateReviewRiskResponse(response, settings.Model, settings.ReviewRiskThreshold)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestions = ev.Suggestions
	out.Answers = ev.Answers

	now := a.decideNow()
	id, idErr := decisions.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideReviewRiskOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := decisions.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           decisions.ReviewRiskPack,
		ModelRequested: settings.Model,
		ModelReturned:  ev.ModelReturned,
		Threshold:      settings.ReviewRiskThreshold,
		Outcome:        ev.Outcome,
		Reason:         ev.Reason,
		Suggestions:    ev.Suggestions,
		Answers:        ev.Answers,
		LatencyMS:      out.LatencyMS,
		Usage:          ev.Usage,
		Input:          decisions.InputDigest(raw),
	}
	if err := a.decideWriteRecord(repoRoot, rec); err != nil {
		return auditFailedDecideReviewRiskOutput(out), nil
	}
	out.Audited = true
	return out, nil
}

func (a *App) runDecideReviewFinding(repoRoot, textFile string) (decideReviewRiskOutput, error) {
	start := time.Now()
	out := newReviewFindingDecideOutput()
	finish := func(o decideReviewRiskOutput) (decideReviewRiskOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	settings, ok := a.decideSettings()
	if !ok {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.ReviewFindingThreshold
	if !settings.Enabled {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonDisabled))
	}
	apiKey := settings.APIKey
	if apiKey == "" && settings.APIKeyRequired {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonMissingCredentials))
	}
	raw, err := a.readDecideText(textFile)
	if err != nil {
		return decideReviewRiskOutput{}, err
	}
	if !validDecideInput(raw, decideMaxInputBytes) {
		return finish(fallbackDecideReviewRiskOutput(out, decisions.ReasonInvalidInput))
	}

	request := decisions.NewReviewFindingRequest(string(raw), settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev decisions.Evaluation
	if callErr != nil {
		ev = decisions.Evaluation{Outcome: decisions.OutcomeFallback, Reason: decisions.CallErrorReason(callErr)}
	} else {
		ev = decisions.EvaluateReviewFindingResponse(response, settings.Model, settings.ReviewFindingThreshold)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestions = ev.Suggestions
	out.Answers = ev.Answers

	now := a.decideNow()
	id, idErr := decisions.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideReviewRiskOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := decisions.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           decisions.ReviewFindingPack,
		ModelRequested: settings.Model,
		ModelReturned:  ev.ModelReturned,
		Threshold:      settings.ReviewFindingThreshold,
		Outcome:        ev.Outcome,
		Reason:         ev.Reason,
		Suggestions:    ev.Suggestions,
		Answers:        ev.Answers,
		LatencyMS:      out.LatencyMS,
		Usage:          ev.Usage,
		Input:          decisions.InputDigest(raw),
	}
	if err := a.decideWriteRecord(repoRoot, rec); err != nil {
		return auditFailedDecideReviewRiskOutput(out), nil
	}
	out.Audited = true
	return out, nil
}

func (a *App) runDecideSpecConflict(repoRoot, leftFile, rightFile string) (decideOutput, error) {
	start := time.Now()
	out := newSpecConflictDecideOutput()
	finish := func(o decideOutput) (decideOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	settings, ok := a.decideSettings()
	if !ok {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.SpecConflictThreshold
	if !settings.Enabled {
		return finish(fallbackDecideOutput(out, decisions.ReasonDisabled))
	}
	apiKey := settings.APIKey
	if apiKey == "" && settings.APIKeyRequired {
		return finish(fallbackDecideOutput(out, decisions.ReasonMissingCredentials))
	}
	left, err := a.readDecideInput("left-file", leftFile, decideMaxSpecSideBytes)
	if err != nil {
		return decideOutput{}, err
	}
	right, err := a.readDecideInput("right-file", rightFile, decideMaxSpecSideBytes)
	if err != nil {
		return decideOutput{}, err
	}
	if !validDecideInput(left, decideMaxSpecSideBytes) || !validDecideInput(right, decideMaxSpecSideBytes) ||
		len(left)+len(right) > decideMaxInputBytes {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidInput))
	}

	request := decisions.NewSpecConflictRequest(string(left), string(right), settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev decisions.Evaluation
	if callErr != nil {
		ev = decisions.Evaluation{Outcome: decisions.OutcomeFallback, Reason: decisions.CallErrorReason(callErr)}
	} else {
		ev = decisions.EvaluateSpecConflictResponse(response, settings.Model, settings.SpecConflictThreshold)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestion = ev.Suggestion
	out.Probabilities = ev.Probabilities
	out.Confidence = ev.Confidence

	now := a.decideNow()
	id, idErr := decisions.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := decisions.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           decisions.SpecConflictPack,
		ModelRequested: settings.Model,
		ModelReturned:  ev.ModelReturned,
		Threshold:      settings.SpecConflictThreshold,
		Outcome:        ev.Outcome,
		Reason:         ev.Reason,
		Suggestion:     ev.Suggestion,
		Probabilities:  ev.Probabilities,
		Confidence:     ev.Confidence,
		LatencyMS:      out.LatencyMS,
		Usage:          ev.Usage,
		Inputs: &decisions.DecisionInputs{
			Left:  decisions.InputDigest(left),
			Right: decisions.InputDigest(right),
		},
	}
	if err := a.decideWriteRecord(repoRoot, rec); err != nil {
		return auditFailedDecideOutput(out), nil
	}
	out.Audited = true
	return out, nil
}

func (a *App) runDecideAcceptanceVerifiability(repoRoot, textFile string) (decideOutput, error) {
	start := time.Now()
	out := newAcceptanceVerifiabilityDecideOutput()
	finish := func(o decideOutput) (decideOutput, error) {
		o.LatencyMS = time.Since(start).Milliseconds()
		return o, nil
	}

	settings, ok := a.decideSettings()
	if !ok {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidConfig))
	}
	out.Model = settings.Model
	out.Threshold = settings.AcceptanceVerifiabilityThreshold
	if !settings.Enabled {
		return finish(fallbackDecideOutput(out, decisions.ReasonDisabled))
	}
	apiKey := settings.APIKey
	if apiKey == "" && settings.APIKeyRequired {
		return finish(fallbackDecideOutput(out, decisions.ReasonMissingCredentials))
	}
	raw, err := a.readDecideText(textFile)
	if err != nil {
		return decideOutput{}, err
	}
	if !validDecideInput(raw, decideMaxInputBytes) {
		return finish(fallbackDecideOutput(out, decisions.ReasonInvalidInput))
	}

	request := decisions.NewAcceptanceVerifiabilityRequest(string(raw), settings.Model)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutMS)*time.Millisecond)
	defer cancel()
	response, callErr := a.decideHTTPClient(settings.BaseURL).Judge(ctx, apiKey, request)
	var ev decisions.Evaluation
	if callErr != nil {
		ev = decisions.Evaluation{Outcome: decisions.OutcomeFallback, Reason: decisions.CallErrorReason(callErr)}
	} else {
		ev = decisions.EvaluateAcceptanceVerifiabilityResponse(response, settings.Model, settings.AcceptanceVerifiabilityThreshold)
	}
	out.Outcome = ev.Outcome
	out.Reason = ev.Reason
	out.Suggestion = ev.Suggestion
	out.Probabilities = ev.Probabilities
	out.Confidence = ev.Confidence

	now := a.decideNow()
	id, idErr := decisions.NewDecisionID(now)
	if idErr != nil {
		return finish(auditFailedDecideOutput(out))
	}
	out.AuditID = id
	out.LatencyMS = time.Since(start).Milliseconds()
	rec := decisions.DecisionRecord{
		SchemaVersion:  1,
		ID:             id,
		At:             now.UTC().Format(time.RFC3339Nano),
		Pack:           decisions.AcceptanceVerifiabilityPack,
		ModelRequested: settings.Model,
		ModelReturned:  ev.ModelReturned,
		Threshold:      settings.AcceptanceVerifiabilityThreshold,
		Outcome:        ev.Outcome,
		Reason:         ev.Reason,
		Suggestion:     ev.Suggestion,
		Probabilities:  ev.Probabilities,
		Confidence:     ev.Confidence,
		LatencyMS:      out.LatencyMS,
		Usage:          ev.Usage,
		Input:          decisions.InputDigest(raw),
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

func decideProbabilityLabels(pack string) []string {
	switch pack {
	case decisions.SpecConflictPack:
		return decisions.SpecConflictLabels()
	case decisions.AcceptanceVerifiabilityPack:
		return decisions.AcceptanceVerifiabilityLabels()
	default:
		return decisions.RequestRouteLabels()
	}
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
		for _, label := range decideProbabilityLabels(out.Pack) {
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

func (a *App) printDecideReviewRiskText(out decideReviewRiskOutput) error {
	questions := []string{decisions.ReviewRiskQuestionID, decisions.ReviewFocusQuestionID}
	labelsByQuestion := map[string][]string{
		decisions.ReviewRiskQuestionID:  decisions.ReviewRiskLabels(),
		decisions.ReviewFocusQuestionID: decisions.ReviewFocusLabels(),
	}
	if out.Pack == decisions.ReviewFindingPack {
		questions = []string{decisions.ReviewFindingSeverityQuestionID, decisions.ReviewFindingFixKindQuestionID}
		labelsByQuestion = map[string][]string{
			decisions.ReviewFindingSeverityQuestionID: decisions.ReviewFindingSeverityLabels(),
			decisions.ReviewFindingFixKindQuestionID:  decisions.ReviewFindingFixKindLabels(),
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "schema_version: %d\n", out.SchemaVersion)
	fmt.Fprintf(&b, "outcome: %s\n", out.Outcome)
	fmt.Fprintf(&b, "reason: %s\n", out.Reason)
	if out.Suggestions == nil {
		b.WriteString("suggestions: null\n")
	} else {
		for _, question := range questions {
			value, ok := out.Suggestions[question]
			if !ok {
				b.WriteString("suggestions." + question + ": null\n")
			} else {
				fmt.Fprintf(&b, "suggestions.%s: %s\n", question, value)
			}
		}
	}
	if out.Answers == nil {
		b.WriteString("answers: null\n")
	} else {
		for _, question := range questions {
			answer, ok := out.Answers[question]
			if !ok {
				fmt.Fprintf(&b, "answers.%s: null\n", question)
				continue
			}
			fmt.Fprintf(&b, "answers.%s.outcome: %s\n", question, answer.Outcome)
			fmt.Fprintf(&b, "answers.%s.reason: %s\n", question, answer.Reason)
			for _, label := range labelsByQuestion[question] {
				fmt.Fprintf(&b, "answers.%s.probabilities.%s: %s\n", question, label, formatDecideNumber(answer.Probabilities[label]))
			}
			if answer.Confidence == nil {
				fmt.Fprintf(&b, "answers.%s.confidence: null\n", question)
			} else {
				fmt.Fprintf(&b, "answers.%s.confidence: %s\n", question, formatDecideNumber(*answer.Confidence))
			}
		}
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
