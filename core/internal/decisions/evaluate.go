package decisions

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
)

var (
	returnedModelVersionPattern = regexp.MustCompile(`^jev-[0-9]+\.[0-9]+\.[0-9]+$`)
	modelProviderPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

// canonicalModelName 去掉网关路由用的 provider 前缀，返回线协议里的模型名（jev-x.y.z 或 jev-latest）。
func canonicalModelName(model string) (string, bool) {
	if model == "jev-latest" || returnedModelVersionPattern.MatchString(model) {
		return model, true
	}
	provider, base, ok := strings.Cut(model, "/")
	if !ok || !modelProviderPattern.MatchString(provider) {
		return "", false
	}
	if base == "jev-latest" || returnedModelVersionPattern.MatchString(base) {
		return base, true
	}
	return "", false
}

// modelMatches 允许 provider 前缀和最新版别名解析为实际版本，但固定版本之间仍须一致。
func modelMatches(requestedModel, returnedModel string) bool {
	requested, ok := canonicalModelName(requestedModel)
	if !ok {
		return false
	}
	returned, ok := canonicalModelName(returnedModel)
	if !ok {
		return false
	}
	if requested == "jev-latest" {
		return returnedModelVersionPattern.MatchString(returned)
	}
	return requested == returned
}

// AnswerEvaluation 是单个问题的校验与阈值诊断。
// 它仅供宿主理解分布；只有顶层 outcome=accepted 才可消费建议。
type AnswerEvaluation struct {
	Outcome       string             `json:"outcome"`
	Reason        string             `json:"reason"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
	Confidence    *float64           `json:"confidence,omitempty"`
}

// Evaluation 是一次回答校验与阈值判断的结果。
type Evaluation struct {
	Outcome       string
	Reason        string
	Suggestion    *string
	Suggestions   map[string]string
	Answers       map[string]AnswerEvaluation
	Probabilities map[string]float64
	Confidence    *float64
	ModelReturned string
	Usage         json.RawMessage
}

type responseEnvelope struct {
	modelReturned string
	usage         json.RawMessage
	answers       map[string]json.RawMessage
	answersOK     bool
}

type choiceSpec struct {
	id           string
	labels       []string
	threshold    float64
	insufficient string
}

func fallbackEvaluation(reason string) Evaluation {
	return Evaluation{Outcome: OutcomeFallback, Reason: reason}
}

func decodeResponseEnvelope(raw []byte) (responseEnvelope, bool) {
	var out responseEnvelope
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope == nil {
		return out, false
	}
	if mraw, ok := envelope["model"]; ok {
		var model string
		if json.Unmarshal(mraw, &model) == nil {
			out.modelReturned = model
		}
	}
	if uraw, ok := envelope["usage"]; ok && len(uraw) > 0 && string(uraw) != "null" {
		out.usage = sanitizeUsage(uraw)
	}
	if araw, ok := envelope["answers"]; ok {
		var answers map[string]json.RawMessage
		if err := json.Unmarshal(araw, &answers); err == nil && answers != nil {
			out.answers = answers
			out.answersOK = true
		}
	}
	return out, true
}

const (
	// maxUsageKeys 与 maxUsageBytes 是审计里 usage 的白名单上限：响应正文只有这一处
	// 可能落盘，兼容网关不可信，超限的形态整体丢弃而不是截断。
	maxUsageKeys  = 16
	maxUsageBytes = 512
)

// sanitizeUsage 是审计 usage 的白名单：只有「至多 maxUsageKeys 个成员、值全为有限非负
// 数」的平铺对象才保留，重编码后不得超过 maxUsageBytes，否则返回 nil（审计里省略该字段）。
//
// 放行时按原键序重编码，落盘的只有校验过的成员：响应里的空白、重复键或被遮蔽的值
// 不会原样进入审计。它只影响审计记录，不影响 outcome、reason 与概率。
func sanitizeUsage(raw json.RawMessage) json.RawMessage {
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.ReadToken(); err != nil || start.Kind() != '{' {
		return nil
	}
	out := []byte{'{'}
	for keys := 0; dec.PeekKind() != '}'; keys++ {
		if keys >= maxUsageKeys {
			return nil
		}
		if keys > 0 {
			out = append(out, ',')
		}
		name, err := dec.ReadToken()
		if err != nil {
			return nil
		}
		if out, err = jsontext.AppendQuote(out, name.String()); err != nil {
			return nil
		}
		value, err := dec.ReadToken()
		if err != nil || value.Kind() != '0' {
			return nil
		}
		if n, err := value.Float(); err != nil || n < 0 || math.IsInf(n, 0) {
			return nil
		}
		out = append(out, ':')
		out = append(out, value.String()...)
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil
	}
	out = append(out, '}')
	if len(out) > maxUsageBytes {
		return nil
	}
	return out
}

func containsChoiceLabel(labels []string, want string) bool {
	return slices.Contains(labels, want)
}

func evaluateChoiceAnswer(raw json.RawMessage, spec choiceSpec) (AnswerEvaluation, string, bool) {
	var out AnswerEvaluation
	var answer struct {
		Type          string          `json:"type"`
		Choice        string          `json:"choice"`
		Confidence    json.RawMessage `json:"confidence"`
		Probabilities json.RawMessage `json:"probabilities"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return out, "", false
	}
	if answer.Type != "choice" || !containsChoiceLabel(spec.labels, answer.Choice) {
		return out, "", false
	}
	confidence, ok := decodeFiniteNumber(answer.Confidence)
	if !ok || confidence < 0 || confidence > 1 {
		return out, "", false
	}
	var probRaw map[string]json.RawMessage
	if err := json.Unmarshal(answer.Probabilities, &probRaw); err != nil || len(probRaw) != len(spec.labels) {
		return out, "", false
	}
	probs := make(map[string]float64, len(spec.labels))
	sum := 0.0
	for _, label := range spec.labels {
		rawValue, ok := probRaw[label]
		if !ok {
			return out, "", false
		}
		p, ok := decodeFiniteNumber(rawValue)
		if !ok || p < 0 || p > 1 {
			return out, "", false
		}
		probs[label] = p
		sum += p
	}
	if math.Abs(sum-1) > 0.01+1e-9 {
		return out, "", false
	}
	top := probs[answer.Choice]
	for _, label := range spec.labels {
		if probs[label] > top {
			return out, "", false
		}
	}

	out.Probabilities = probs
	out.Confidence = &confidence
	if spec.insufficient != "" && answer.Choice == spec.insufficient {
		out.Outcome = OutcomeEscalated
		out.Reason = ReasonInsufficientEvidence
		return out, answer.Choice, true
	}
	if top < spec.threshold {
		out.Outcome = OutcomeEscalated
		out.Reason = ReasonBelowThreshold
		return out, answer.Choice, true
	}
	out.Outcome = OutcomeAccepted
	out.Reason = ReasonThresholdMet
	return out, answer.Choice, true
}

func evaluateSingleResponse(raw []byte, requestedModel string, spec choiceSpec) (Evaluation, string) {
	out := fallbackEvaluation(ReasonInvalidResponse)
	env, ok := decodeResponseEnvelope(raw)
	if !ok {
		return out, ""
	}
	out.ModelReturned = env.modelReturned
	out.Usage = env.usage
	if !modelMatches(requestedModel, out.ModelReturned) || !env.answersOK {
		return out, ""
	}
	answer, choice, ok := evaluateChoiceAnswer(env.answers[spec.id], spec)
	if !ok {
		return out, ""
	}
	out.Probabilities = answer.Probabilities
	out.Confidence = answer.Confidence
	out.Outcome = answer.Outcome
	out.Reason = answer.Reason
	return out, choice
}

// EvaluateResponse 校验 request-route@1 的原始 JSON 响应并给出 accepted / escalated / fallback。
//
// 这是纯函数：不读环境、不写盘、不发请求。confidence 只记录，绝不参与阈值判断。
func EvaluateResponse(raw []byte, requestedModel string, threshold float64, hasActiveTask bool) Evaluation {
	spec := choiceSpec{
		id:        RequestRouteQuestionID,
		labels:    requestRouteLabels[:],
		threshold: threshold,
	}
	out, choice := evaluateSingleResponse(raw, requestedModel, spec)
	if choice == "" {
		return out
	}
	if out.Outcome == OutcomeAccepted && choice == RequestRouteLabelContinueTask && !hasActiveTask {
		out.Outcome = OutcomeEscalated
		out.Reason = ReasonContextConflict
		return out
	}
	if out.Outcome == OutcomeAccepted {
		suggestion := choice
		out.Suggestion = &suggestion
	}
	return out
}

// EvaluateSpecConflictResponse 校验 spec-conflict@1 的单题回答。
// 高概率的 insufficient_evidence 仍然升级，不产生建议。
func EvaluateSpecConflictResponse(raw []byte, requestedModel string, threshold float64) Evaluation {
	spec := choiceSpec{
		id:           SpecConflictQuestionID,
		labels:       specConflictLabels[:],
		threshold:    threshold,
		insufficient: SpecConflictLabelInsufficientEvidence,
	}
	return evaluateSingleSuggestionResponse(raw, requestedModel, spec)
}

func evaluateSingleSuggestionResponse(raw []byte, requestedModel string, spec choiceSpec) Evaluation {
	out, choice := evaluateSingleResponse(raw, requestedModel, spec)
	if choice != "" && out.Outcome == OutcomeAccepted {
		suggestion := choice
		out.Suggestion = &suggestion
	}
	return out
}

// EvaluateAcceptanceVerifiabilityResponse 校验 acceptance-verifiability@1 的单题回答。
// 高概率的 insufficient_evidence 仍然升级；其他 accepted 标签都只是改写建议。
func EvaluateAcceptanceVerifiabilityResponse(raw []byte, requestedModel string, threshold float64) Evaluation {
	spec := choiceSpec{
		id:           AcceptanceVerifiabilityQuestionID,
		labels:       acceptanceVerifiabilityLabels[:],
		threshold:    threshold,
		insufficient: AcceptanceVerifiabilityLabelInsufficientEvidence,
	}
	return evaluateSingleSuggestionResponse(raw, requestedModel, spec)
}

// EvaluateReviewRiskResponse 校验 review-risk@1 的两个回答，只有全部通过且风险不是证据不足时才整体采用。
// Answers 保留每个合法回答的诊断；Suggestions 只在整体 accepted 时非空。
func EvaluateReviewRiskResponse(raw []byte, requestedModel string, threshold float64) Evaluation {
	specs := []choiceSpec{
		{
			id:           ReviewRiskQuestionID,
			labels:       reviewRiskLabels[:],
			threshold:    threshold,
			insufficient: ReviewRiskLabelInsufficientEvidence,
		},
		{
			id:        ReviewFocusQuestionID,
			labels:    reviewFocusLabels[:],
			threshold: threshold,
		},
	}
	return evaluateMultiChoiceResponse(raw, requestedModel, specs)
}

// EvaluateReviewFindingResponse 校验 review-finding@1 的严重度与归因两题。
// 任一道题的 insufficient_evidence 都会让整次判断升级；只有两题都 accepted 才给出建议。
func EvaluateReviewFindingResponse(raw []byte, requestedModel string, threshold float64) Evaluation {
	specs := []choiceSpec{
		{
			id:           ReviewFindingSeverityQuestionID,
			labels:       reviewFindingSeverityLabels[:],
			threshold:    threshold,
			insufficient: ReviewFindingLabelInsufficientEvidence,
		},
		{
			id:           ReviewFindingFixKindQuestionID,
			labels:       reviewFindingFixKindLabels[:],
			threshold:    threshold,
			insufficient: ReviewFindingLabelInsufficientEvidence,
		},
	}
	return evaluateMultiChoiceResponse(raw, requestedModel, specs)
}

func evaluateMultiChoiceResponse(raw []byte, requestedModel string, specs []choiceSpec) Evaluation {
	out := fallbackEvaluation(ReasonInvalidResponse)
	env, ok := decodeResponseEnvelope(raw)
	if !ok {
		return out
	}
	out.ModelReturned = env.modelReturned
	out.Usage = env.usage
	if !modelMatches(requestedModel, out.ModelReturned) || !env.answersOK {
		return out
	}
	answers := make(map[string]AnswerEvaluation, len(specs))
	choices := make(map[string]string, len(specs))
	for _, spec := range specs {
		answer, choice, ok := evaluateChoiceAnswer(env.answers[spec.id], spec)
		if !ok {
			if len(answers) > 0 {
				out.Answers = answers
			}
			return out
		}
		answers[spec.id] = answer
		choices[spec.id] = choice
	}
	out.Answers = answers
	for _, spec := range specs {
		if answers[spec.id].Reason == ReasonInsufficientEvidence {
			out.Outcome = OutcomeEscalated
			out.Reason = ReasonInsufficientEvidence
			return out
		}
	}
	for _, spec := range specs {
		if answers[spec.id].Outcome != OutcomeAccepted {
			out.Outcome = OutcomeEscalated
			out.Reason = ReasonBelowThreshold
			return out
		}
	}
	out.Outcome = OutcomeAccepted
	out.Reason = ReasonThresholdMet
	out.Suggestions = choices
	return out
}

// decodeFiniteNumber 只接受 JSON number（含整数）；null、字符串、布尔、NaN/Inf 都拒绝。
func decodeFiniteNumber(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var p *float64
	if err := json.Unmarshal(raw, &p); err != nil || p == nil {
		return 0, false
	}
	v := *p
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}
