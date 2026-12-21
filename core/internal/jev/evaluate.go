package jev

import (
	"encoding/json"
	"math"
)

// Evaluation 是一次回答校验与阈值判断的结果。
type Evaluation struct {
	Outcome       string
	Reason        string
	Suggestion    *string
	Probabilities map[string]float64
	Confidence    *float64
	ModelReturned string
	Usage         json.RawMessage
}

func fallbackEvaluation(reason string) Evaluation {
	return Evaluation{Outcome: OutcomeFallback, Reason: reason}
}

// EvaluateResponse 校验 System One 的原始 JSON 响应并给出 accepted / escalated / fallback。
//
// 这是纯函数：不读环境、不写盘、不发请求。confidence 只记录，绝不参与阈值判断。
func EvaluateResponse(raw []byte, requestedModel string, threshold float64, hasActiveTask bool) Evaluation {
	out := fallbackEvaluation(ReasonInvalidResponse)
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope == nil {
		return out
	}
	if mraw, ok := envelope["model"]; ok {
		var model string
		if json.Unmarshal(mraw, &model) == nil {
			out.ModelReturned = model
		}
	}
	if uraw, ok := envelope["usage"]; ok && len(uraw) > 0 && string(uraw) != "null" {
		out.Usage = append(json.RawMessage(nil), uraw...)
	}
	if out.ModelReturned != requestedModel {
		return out
	}
	answersRaw, ok := envelope["answers"]
	if !ok {
		return out
	}
	var answers map[string]json.RawMessage
	if err := json.Unmarshal(answersRaw, &answers); err != nil || answers == nil {
		return out
	}
	answerRaw, ok := answers[RequestRouteQuestionID]
	if !ok {
		return out
	}
	var answer struct {
		Type          string          `json:"type"`
		Choice        string          `json:"choice"`
		Confidence    json.RawMessage `json:"confidence"`
		Probabilities json.RawMessage `json:"probabilities"`
	}
	if err := json.Unmarshal(answerRaw, &answer); err != nil {
		return out
	}
	if answer.Type != RequestRouteType || !validRequestRouteLabel(answer.Choice) {
		return out
	}
	confidence, ok := decodeFiniteNumber(answer.Confidence)
	if !ok || confidence < 0 || confidence > 1 {
		return out
	}
	var probRaw map[string]json.RawMessage
	if err := json.Unmarshal(answer.Probabilities, &probRaw); err != nil || len(probRaw) != len(requestRouteLabels) {
		return out
	}
	probs := make(map[string]float64, len(requestRouteLabels))
	sum := 0.0
	for _, label := range requestRouteLabels {
		rawValue, ok := probRaw[label]
		if !ok {
			return out
		}
		p, ok := decodeFiniteNumber(rawValue)
		if !ok || p < 0 || p > 1 {
			return out
		}
		probs[label] = p
		sum += p
	}
	if math.Abs(sum-1) > 0.01+1e-9 {
		return out
	}
	top := probs[answer.Choice]
	for _, label := range requestRouteLabels {
		if probs[label] > top {
			return out
		}
	}

	out.Probabilities = probs
	out.Confidence = &confidence
	if top < threshold {
		out.Outcome = OutcomeEscalated
		out.Reason = ReasonBelowThreshold
		return out
	}
	if answer.Choice == RequestRouteLabelContinueTask && !hasActiveTask {
		out.Outcome = OutcomeEscalated
		out.Reason = ReasonContextConflict
		return out
	}
	suggestion := answer.Choice
	out.Outcome = OutcomeAccepted
	out.Reason = ReasonThresholdMet
	out.Suggestion = &suggestion
	return out
}

func validRequestRouteLabel(s string) bool {
	for _, label := range requestRouteLabels {
		if s == label {
			return true
		}
	}
	return false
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
