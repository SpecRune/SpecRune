package mem

// =============================================================================
// 文本分片收集
// =============================================================================
//
// 「遍历分片 → 按 type 取文本 → 累计原始长度 → 清洗 → 空行拼接」这条循环在
// 七个平台各写了一遍。这里是它唯一的实现。
//
// 它之所以能被归并，是因为各平台的差异只落在**三个数据点**上，而不是三段
// 控制流：取哪个 `type` 值（textPartKinds）、从哪取分片数据（dataOf）、清洗后
// 为空时收不收（keepEmpty）。控制流本身逐行相同。
//
// 刻意**没有**做的事：把平台适配器表驱动化。各平台真正不同的地方——存储形态、
// 遍历方式、压缩语义——都在这层循环之外，抹平它们只会毁掉平台文件里那些解释
// 「为什么这个平台是这样」的长注释。

// textPartKinds 是一个平台认可的文本分片 `type` 值集合。
//
// 用集合而不是布尔开关：Codex 的对话分片叫 input_text / output_text，其余六个
// 平台叫 text。这是数据差异，不是行为差异。
type textPartKinds map[string]bool

// 各平台的文本分片类型集合。
var (
	// textKind 是六个平台共用的 `type == "text"`。
	textKind = textPartKinds{"text": true}

	// codexTextPartKinds 是 Codex 的两个对话分片类型。
	//
	// Codex 的 content 里 reasoning（推理）、加密负载、工具输出与对话混在同一个
	// 数组里，只认这两个 type 才不会把内部思考当成用户可见的发言。
	codexTextPartKinds = textPartKinds{"input_text": true, "output_text": true}
)

// collectTextParts 遍历分片数组，返回拼好的文本与**原始**长度的合计。
//
// 三个参数各自对应一处真实的平台差异：
//
//   - parts / dataOf：分片来源。JSONL 系（Claude / Grok / Pi / Codex）的分片是
//     `[]any`，取数据要过 obj()；SQLite 系（ZCode / OpenCode）的分片行自带
//     `Data map[string]any`。
//   - kinds：哪些 `type` 算文本分片。
//   - keepEmpty：清洗后为空的分片收不收。**这是刻意保留的行为差异，不是笔误**：
//     ZCode 无条件收录（于是分段之间会多出空行），OpenCode 只收非空的。两者都要
//     与上游逐字节一致，所以这里用参数把差异**表达出来**而不是抹平。
//
// 返回的 rawLength 是**原始**文本的 UTF-16 长度，供 isBootstrapTurn 判定引导轮次。
// 用清洗后的长度会让「注入内容很长、清洗后很短」的轮次恰好逃过阈值判断。
//
// 第三个返回值 count 是**被收录的分片数**。keepEmpty 为假时它与 `text != ""`
// 等价，但为真时不等价：唯一存活的分片若清洗后为空，count == 1 而 text == ""。
// 调用方据此区分「没有文本分片」（整条丢弃）与「有分片但清洗后为空」（走各自的
// 后续判定）。ZCode 依赖这个区分——它的压缩摘要分支排在末尾的空白判定**之前**。
func collectTextParts[T any](parts []T, dataOf func(T) map[string]any, kinds textPartKinds, keepEmpty bool) (string, int, int) {
	var collected []string
	rawLength := 0
	for _, part := range parts {
		data := dataOf(part)
		if data == nil {
			continue
		}
		if !kinds[str(data["type"])] {
			continue
		}
		txt, ok := data["text"].(string)
		// 空串在这里跳过而不是留给清洗后判断：keepEmpty 为真时（只有 ZCode）
		// 一个空分片会被收进去，于是 join 后多出一段空行——这条只在 ZCode 可观测，
		// 对其余平台是空操作（清洗后必为空、长度贡献为 0），所以统一跳过即可。
		if !ok || txt == "" {
			continue
		}
		rawLength += utf16Length(txt)
		cleaned := stripInjectionTags(txt)
		if keepEmpty || cleaned != "" {
			collected = append(collected, cleaned)
		}
	}
	return joinWithBlankLine(collected), rawLength, len(collected)
}

// zcodePartData 取 ZCode 分片行的 data 列。
func zcodePartData(p zcodePartRow) map[string]any { return p.Data }

// opencodePartData 取 OpenCode 分片行的 data 列。
func opencodePartData(p opencodePartRow) map[string]any { return p.Data }
