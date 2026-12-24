package decisions

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/specrune"
)

// DecisionInput 只记录原文的长度与摘要，绝不记录原文。
type DecisionInput struct {
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// DecisionInputs 保存成对输入的独立摘要；不保存任一侧原文或拼接正文。
type DecisionInputs struct {
	Left  DecisionInput `json:"left"`
	Right DecisionInput `json:"right"`
}

// DecisionRecord 是 .specrune/.state/decisions/<id>.json 的审计结构。
type DecisionRecord struct {
	SchemaVersion  int                         `json:"schema_version"`
	ID             string                      `json:"id"`
	At             string                      `json:"at"`
	Pack           string                      `json:"pack"`
	ModelRequested string                      `json:"model_requested"`
	ModelReturned  string                      `json:"model_returned,omitempty"`
	Threshold      float64                     `json:"threshold"`
	Outcome        string                      `json:"outcome"`
	Reason         string                      `json:"reason"`
	Suggestion     *string                     `json:"suggestion"`
	Suggestions    map[string]string           `json:"suggestions,omitempty"`
	Answers        map[string]AnswerEvaluation `json:"answers,omitempty"`
	Probabilities  map[string]float64          `json:"probabilities,omitempty"`
	Confidence     *float64                    `json:"confidence,omitempty"`
	LatencyMS      int64                       `json:"latency_ms"`
	Usage          json.RawMessage             `json:"usage,omitempty"`
	Input          DecisionInput               `json:"input,omitzero"`
	Inputs         *DecisionInputs             `json:"inputs,omitempty"`
}

// InputDigest 生成审计用的输入摘要（不保留原文）。
func InputDigest(text []byte) DecisionInput {
	sum := sha256.Sum256(text)
	return DecisionInput{Bytes: len(text), SHA256: hex.EncodeToString(sum[:])}
}

// NewDecisionID 生成「UTC 时间-16 位随机 hex」的不可预测审计 id。
func NewDecisionID(now time.Time) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return now.UTC().Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(b[:]), nil
}

// DecisionsDir 返回 .specrune/.state/decisions（.state 已属本地可删观测区）。
func DecisionsDir(repoRoot string) string {
	return filepath.Join(specrune.SpecruneDir(repoRoot), "decisions")
}

// WriteDecisionRecord 以 0700 目录、0600 文件原子写入一条新记录；不覆写旧记录。
func WriteDecisionRecord(repoRoot string, rec DecisionRecord) error {
	if rec.ID == "" || rec.ID == "." || rec.ID == ".." || strings.ContainsAny(rec.ID, `/\`) {
		return fmt.Errorf("无效的决策记录 id")
	}
	dir := DecisionsDir(repoRoot)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, rec.ID+".json")
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("决策记录已存在")
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return specrune.WriteFileAtomic(path, data, 0o600)
}
