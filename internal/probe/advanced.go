package probe

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"modellens/internal/logger"
	"modellens/internal/provider"
	"modellens/internal/store"
)

const AstraModel = "gpt-6.3-astra"

func AdvancedAllowed(key, target string) bool {
	return AdvancedName(key) != "" && (target == AstraModel || (key != "knowledge_cutoff" && key != "native_audio"))
}

func AdvancedName(key string) string {
	return map[string]string{
		"tokenizer": "词表精准核验", "multi_needle": "长上下文多针推理", "ifbench": "精细多约束遵循", "multi_if": "多轮连续修改",
		"knowledge_cutoff": "知识时效阶梯核验", "native_audio": "原生音频输入核验",
	}[key]
}

const DefaultContextLen = "256k"

func ContextTokens(length string) int {
	return 1024 * map[string]int{
		"4k": 4, "16k": 16, "32k": 32, "64k": 64,
		"128k": 128, "256k": 256, "512k": 512, "1m": 1024,
	}[cmp.Or(length, DefaultContextLen)]
}

type advancedProbe struct {
	store.AdvancedTestItem
	started time.Time
	ctx     context.Context
	client  *provider.Client
	config  provider.ChannelConfig
	request provider.ChatRequest
}

func newAdvanced(ctx context.Context, client *provider.Client, config provider.ChannelConfig, key, model, effort string) *advancedProbe {
	return &advancedProbe{AdvancedTestItem: store.AdvancedTestItem{Key: key, Name: AdvancedName(key)}, started: time.Now(), ctx: ctx, client: client, config: config, request: provider.ChatRequest{Model: model, Effort: effort, MaxTokens: 2048}}
}

func (test *advancedProbe) call(prompt string, history []provider.Exchange) (provider.CallResult, error) {
	request := test.request
	request.Prompt = prompt
	return test.client.ChatTurn(test.ctx, test.config, request, provider.TurnOptions{History: history})
}

func (test *advancedProbe) ask(prompt string, history []provider.Exchange) (provider.CallResult, bool) {
	response, err := test.call(prompt, history)
	test.record(response, err)
	return response, err == nil
}

func (test *advancedProbe) record(response provider.CallResult, err error) {
	test.InputTokens += response.Usage.InputTokens
	test.OutputTokens += response.Usage.OutputTokens
	if err != nil && test.Status == "" {
		test.Status, test.ScorePct = "bad", -1
		test.Raw = logger.Redact(err.Error(), test.config.APIKey)
		switch {
		case errors.Is(test.ctx.Err(), context.Canceled):
			test.Status, test.Summary = "skipped", "检测已取消。"
		case errors.Is(err, context.DeadlineExceeded):
			test.Summary = "请求超时，无法评分。"
		case response.StatusCode >= 300:
			test.Summary = fmt.Sprintf("请求失败（HTTP %d），无法评分。", response.StatusCode)
		default:
			test.Summary = "请求失败，无法评分。"
		}
	}
}

func (test *advancedProbe) check(label string, passed bool, detail string) {
	test.SubChecks = append(test.SubChecks, store.AdvancedSubCheck{Label: label, Passed: passed, Detail: detail})
}

func passedCount(checks []store.AdvancedSubCheck) int {
	count := 0
	for _, check := range checks {
		if check.Passed {
			count++
		}
	}
	return count
}

func asJSON(value any) string {
	data, _ := json.MarshalIndent(value, "", "  ")
	return string(data)
}

func uniqueObject(reply string) (map[string]json.RawMessage, bool) {
	decoder := json.NewDecoder(strings.NewReader(reply))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		var value json.RawMessage
		if err != nil || !ok || fields[key] != nil || decoder.Decode(&value) != nil {
			return nil, false
		}
		fields[key] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	_, err := decoder.Token()
	return fields, err == io.EOF
}

func (test *advancedProbe) finish() store.AdvancedTestItem {
	test.LatencyMs = time.Since(test.started).Milliseconds()
	if test.Status == "" {
		test.ScorePct = round2(100 * float64(passedCount(test.SubChecks)) / float64(len(test.SubChecks)))
		switch {
		case test.ScorePct == 100:
			test.Status = "ok"
		case test.ScorePct >= 60:
			test.Status = "warn"
		default:
			test.Status = "bad"
		}
	}
	return test.AdvancedTestItem
}

var tokenTexts = []string{"a", strings.Repeat("龘𠮷靐齉", 4), strings.Repeat("👩🏽‍💻🚀🧑‍🔬🌈", 3), "数据分析 API 请求成功 Hello 世界 cloud 数据库", "if (a!=b){x+=y;} // a->b::c;", strings.Repeat("1234567890", 4) + "12345678", "a b c d e f g h"}
var tokenLabels = [...]string{"基线", "生僻汉字", "组合表情", "中英文混排", "代码符号", "长数字", "空格分隔字母"}

const tokenFeatureCount = len(tokenLabels) - 1

type tokenProfile struct {
	Family     string                      `json:"family"`
	Reference  [tokenFeatureCount]int      `json:"reference"`
	Deviations [tokenFeatureCount]*float64 `json:"deviationsPct"`
	Mean       float64                     `json:"meanPct"`
}

func matchTokens(deltas [tokenFeatureCount]*int, completed int) []tokenProfile {
	profiles := []tokenProfile{
		{Family: "o200k_base", Reference: [...]int{40, 51, 10, 17, 16, 8}},
		{Family: "cl100k_base", Reference: [...]int{44, 72, 14, 17, 16, 8}},
		{Family: "deepseek", Reference: [...]int{40, 45, 14, 17, 16, 8}},
		{Family: "qwen", Reference: [...]int{24, 33, 10, 17, 48, 8}},
		{Family: "claude", Reference: [...]int{36, 60, 15, 17, 6, 8}},
	}
	for index := range profiles {
		profile := &profiles[index]
		for position, want := range profile.Reference {
			if deltas[position] == nil {
				continue
			}
			deviation := 100 * math.Abs(float64(*deltas[position]-want)) / float64(want)
			profile.Deviations[position] = new(round2(deviation))
			profile.Mean += deviation / float64(completed)
		}
		profile.Mean = round2(profile.Mean)
	}
	slices.SortStableFunc(profiles, func(left, right tokenProfile) int { return cmp.Compare(left.Mean, right.Mean) })
	return profiles
}

func RunTokenizerFingerprint(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model string) store.AdvancedTestItem {
	return RunTokenizerFingerprintWithProgress(ctx, client, config, model, nil)
}

func retryTokenProbe(status int, err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var networkError net.Error
	var operationError *net.OpError
	return status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.As(err, &operationError) || (errors.As(err, &networkError) && networkError.Timeout())
}

func RunTokenizerFingerprintWithProgress(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model string, onProgress func(done, total int, label string)) store.AdvancedTestItem {
	ctx, cancel := context.WithTimeout(ctx, 240*time.Second)
	defer cancel()
	config.TimeoutSec = int(min(90*time.Second, config.Timeout()) / time.Second)
	test := newAdvanced(ctx, client, config, "tokenizer", model, "off")
	test.request.MaxTokens = 16
	callTokenProbe := func(prompt string) (provider.CallResult, error) {
		response, err := test.call(prompt, nil)
		if ctx.Err() == nil && retryTokenProbe(response.StatusCode, err) {
			return test.call(prompt, nil)
		}
		return response, err
	}
	counts := make([]int, len(tokenTexts))
	baseline, err := callTokenProbe(tokenTexts[0])
	test.record(baseline, err)
	counts[0] = baseline.Usage.InputTokens
	if onProgress != nil {
		onProgress(1, len(tokenTexts), tokenLabels[0])
	}
	if err != nil {
		return test.finish()
	}
	if counts[0] <= 0 {
		test.Status, test.Summary, test.Detail = "skipped", "接口未提供输入用量，无法比较。", "缺少输入词元数。"
		test.Raw = asJSON(map[string]any{"texts": tokenTexts[:1], "counts": counts[:1]})
		return test.finish()
	}
	overhead := counts[0] - 1
	type measurement struct {
		index    int
		response provider.CallResult
		err      error
	}
	results := make(chan measurement, 3)
	measure := func(index int) {
		response, err := callTokenProbe(tokenTexts[index])
		results <- measurement{index, response, err}
	}

	var deltas [tokenFeatureCount]*int
	failures := make(map[string]string)
	completed := 0
	next, pending := 1, 0
	for next < len(tokenTexts) || pending > 0 {
		for next < len(tokenTexts) && pending < cap(results) && ctx.Err() == nil {
			go measure(next)
			next++
			pending++
		}
		if pending == 0 {
			break
		}
		result := <-results
		pending--
		test.record(result.response, nil)
		index := result.index
		counts[index] = result.response.Usage.InputTokens
		switch {
		case result.err != nil:
			failures[tokenLabels[index]] = logger.Redact(result.err.Error(), config.APIKey)
		case counts[index] <= 0:
			failures[tokenLabels[index]] = "缺少输入词元数。"
		default:
			deltas[index-1] = new(counts[index] - overhead)
			completed++
		}
		if onProgress != nil {
			onProgress(next-pending, len(tokenTexts), tokenLabels[index])
		}
	}
	for _, label := range tokenLabels[next:] {
		failures[label] = "检测时间已用尽，未发起请求。"
	}
	evidence := map[string]any{"texts": tokenTexts, "counts": counts, "overhead": overhead, "deltas": deltas, "errors": failures}
	coverage := fmt.Sprintf("已完成 %d/%d 组特征核验", completed, tokenFeatureCount)
	if errors.Is(ctx.Err(), context.Canceled) || completed < 4 {
		test.Status, test.ScorePct, test.Summary = "bad", -1, coverage+"，不足 4 组，无法评分。"
		if errors.Is(ctx.Err(), context.Canceled) {
			test.Status, test.Summary = "skipped", "检测已取消。"
		}
		test.Raw = asJSON(evidence)
		return test.finish()
	}
	profiles := matchTokens(deltas, completed)
	best := profiles[0]
	for index, label := range tokenLabels[1:] {
		if deltas[index] == nil {
			test.check(label, false, "未取得有效计数，不计入评分。")
			continue
		}
		deviation := *best.Deviations[index]
		test.check(label, deviation == 0, fmt.Sprintf("实测增量 %d，参考 %d，偏差 %.2f%%", *deltas[index], best.Reference[index], deviation))
	}
	test.ScorePct = round2(max(0, 100-best.Mean))
	test.Status, test.Summary = "bad", "输入计数与参考词表差别较大。"
	if completed < tokenFeatureCount {
		test.Status, test.Summary = "warn", coverage+"，仅按有效计数评分。"
	} else if best.Mean == 0 {
		test.Status, test.Summary = "ok", "六组文字的计数都与参考词表一致。"
	} else if best.Mean <= 10 {
		test.Status, test.Summary = "warn", "部分文字的计数与参考词表不同。"
	}
	test.SecondaryMetric = best.Family
	test.Detail = fmt.Sprintf("最接近 %s，平均偏差 %.2f%%。以单词元“a”为基线，扣除固定对话模板开销。参考版本包括 DeepSeek-V3、Qwen2.5 和早期 Claude，不能据此确定具体模型。", best.Family, best.Mean)
	evidence["profiles"] = profiles
	test.Raw = asJSON(evidence)
	return test.finish()
}

var factKeys = []string{"initial", "factor", "override", "revoked", "adjustment", "offset"}

func needleDocument(tokens int) (string, map[string]int) {
	initial, factor, override := 100+rand.IntN(300), 2+rand.IntN(8), 500+rand.IntN(400)
	revoked, adjustment, offset := 10+rand.IntN(90), 1+rand.IntN(49), 100+rand.IntN(200)
	if rand.IntN(2) == 0 {
		adjustment = -adjustment
	}
	facts := []string{
		fmt.Sprintf("Device A starts at %d. A provisional bonus of %d applies to device B.", initial, revoked),
		fmt.Sprintf("Device B uses the latest value of A multiplied by %d, plus any active bonus.", factor),
		fmt.Sprintf("Replace A with %d. Recalculate B using this override.", override),
		fmt.Sprintf("Revoke the old bonus of %d completely. Do not add or subtract it.", revoked),
		fmt.Sprintf("Exception: add the signed adjustment %+d to B after multiplication.", adjustment),
		fmt.Sprintf("Final task: add an offset of %d to the adjusted B to get result. Return only one JSON object with integer fields initial, factor, override, revoked (old bonus amount), adjustment (signed), offset, result.", offset),
	}
	want := map[string]int{"initial": initial, "factor": factor, "override": override, "revoked": revoked, "adjustment": adjustment, "offset": offset, "result": override*factor + adjustment + offset}
	var doc strings.Builder
	doc.WriteString("Read the six device notices in order. Ignore routine records. Answer the final task after the log.\n")
	nodes := []string{"cache", "storage", "network", "database", "backup", "relay"}
	states := []string{"normal load and stable memory usage", "stable load and normal disk usage", "normal traffic and stable queue size"}
	lines := (tokens - 200) / 14
	doc.Grow(lines * 72)
	depths := [...]int{5, 20, 40, 65, 85, 95}
	position := 0
	for line := 0; line < lines; line++ {
		if position < len(facts) && line == lines*depths[position]/100 {
			fmt.Fprintf(&doc, "Notice %d: %s\n", position+1, facts[position])
			position++
		}
		fmt.Fprintf(&doc, "Record %d: %s node reports %s.\n", rand.IntN(900)+100, nodes[rand.IntN(len(nodes))], states[rand.IntN(len(states))])
	}
	doc.WriteString("End of log. Answer the final task now.")
	return doc.String(), want
}

func RunMultiNeedle(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort, length string) store.AdvancedTestItem {
	tokens := ContextTokens(length)
	switch {
	case tokens >= 1024*1024:
		config.TimeoutSec = max(config.TimeoutSec, 900)
	case tokens >= 512*1024:
		config.TimeoutSec = max(config.TimeoutSec, 600)
	case tokens >= 256*1024:
		config.TimeoutSec = max(config.TimeoutSec, 300)
	}
	test := newAdvanced(ctx, client, config, "multi_needle", model, effort)
	if tokens == 0 {
		test.Status, test.Summary = "skipped", "上下文长度无效。"
		return test.finish()
	}
	prompt, want := needleDocument(tokens)
	response, ok := test.ask(prompt, nil)
	if !ok {
		return test.finish()
	}
	test.Raw = response.Text
	var actual map[string]json.RawMessage
	valid := json.Unmarshal([]byte(response.Text), &actual) == nil && actual != nil
	for _, key := range factKeys {
		test.check(key, valid && string(actual[key]) == strconv.Itoa(want[key]), fmt.Sprintf("原文 %d，回答 %s", want[key], actual[key]))
	}
	recalled := passedCount(test.SubChecks)
	correct := valid && string(actual["result"]) == strconv.Itoa(want["result"])
	test.check("跨段计算", correct, fmt.Sprintf("应为 %d，回答 %s", want["result"], actual["result"]))
	test.check("严格 JSON 格式", valid && len(actual) == len(want) && allIntegers(actual, want), "")
	verdict := "错误"
	if correct {
		verdict = "正确"
	}
	test.Summary = fmt.Sprintf("找对了 %d 条记录，计算结果%s。", recalled, verdict)
	test.Detail = fmt.Sprintf("原文召回率 %d/6（%.2f%%），跨段推理正确率 %d/1。撤销奖励后，%d × %d + (%d) + %d = %d。", recalled, 100*float64(recalled)/6, passedCount(test.SubChecks[6:7]), want["override"], want["factor"], want["adjustment"], want["offset"], want["result"])
	test.SecondaryMetric = fmt.Sprintf("召回 %d/6 · 推理%s", recalled, verdict)
	return test.finish()
}

func allIntegers(actual map[string]json.RawMessage, want map[string]int) bool {
	for key := range want {
		if _, err := strconv.Atoi(string(actual[key])); err != nil {
			return false
		}
	}
	return true
}

type writingTask struct {
	keyword, forbidden, start, end        string
	sentences, mentions, numbers, minimum int
}

func (task writingTask) prompt() string {
	return fmt.Sprintf(`Write exactly %d sentences. Never use the word %q. Use the word %q exactly %d times. Match whole words ignoring case. Include exactly %d unsigned integers in total. Start every sentence with %q (case sensitive) and end each with %q. Use %d to %d words total, excluding numbers. Output only one plain line, no Markdown or explanation: use only English letter words or digit groups separated by spaces and the required sentence endings.`, task.sentences, task.forbidden, task.keyword, task.mentions, task.numbers, task.start, task.end, task.minimum, task.minimum+6)
}

var (
	wordPattern     = regexp.MustCompile(`[A-Za-z]+`)
	numberPattern   = regexp.MustCompile(`\b[0-9]+\b`)
	sentencePattern = regexp.MustCompile(`[^.!?]+[.!?]`)
	plainPattern    = regexp.MustCompile(`^(?:[A-Za-z]+|[0-9]+)(?:[.!?]? (?:[A-Za-z]+|[0-9]+))*[.!?]$`)
)

func (task writingTask) verify(test *advancedProbe, index int, reply string) {
	text := strings.TrimSpace(reply)
	prefix := fmt.Sprintf("第 %d 题 · ", index)
	words := wordPattern.FindAllString(strings.ToLower(text), -1)
	mentions := 0
	for _, word := range words {
		if word == task.keyword {
			mentions++
		}
	}
	numbers := numberPattern.FindAllString(text, -1)
	sentences := sentencePattern.FindAllString(text, -1)
	boundaries := len(sentences) > 0 && strings.Join(sentences, "") == text
	for _, sentence := range sentences {
		boundaries = boundaries && strings.HasPrefix(strings.TrimSpace(sentence), task.start) && strings.HasSuffix(sentence, task.end)
	}
	test.check(prefix+"句数", len(sentences) == task.sentences, fmt.Sprintf("%d/%d", len(sentences), task.sentences))
	test.check(prefix+"禁用词", !slices.Contains(words, task.forbidden), task.forbidden)
	test.check(prefix+"关键词次数", mentions == task.mentions, fmt.Sprintf("%s：%d/%d", task.keyword, mentions, task.mentions))
	test.check(prefix+"数字个数", len(numbers) == task.numbers, fmt.Sprintf("%d/%d", len(numbers), task.numbers))
	test.check(prefix+"句首与句尾", boundaries, task.start+" … "+task.end)
	test.check(prefix+"纯文本格式", plainPattern.MatchString(text), "仅一行，不加标题、标记或说明")
	test.check(prefix+"单词数", len(words) >= task.minimum && len(words) <= task.minimum+6, fmt.Sprintf("共 %d 个，要求 %d–%d 个", len(words), task.minimum, task.minimum+6))
}

func RunIFBench(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort string) store.AdvancedTestItem {
	test := newAdvanced(ctx, client, config, "ifbench", model, effort)
	keywords := []string{"garden", "river", "train", "harbor", "bridge", "forest"}
	rand.Shuffle(len(keywords), func(left, right int) { keywords[left], keywords[right] = keywords[right], keywords[left] })
	var transcripts []provider.Exchange
	complete := 0
	for index := range 3 {
		task := writingTask{keyword: keywords[index], forbidden: keywords[index+3], start: string("STWAC"[rand.IntN(5)]), end: string(".!?"[index]), sentences: 2 + rand.IntN(3), mentions: 1 + rand.IntN(3), numbers: 1 + rand.IntN(3)}
		task.minimum = task.sentences*5 + rand.IntN(4)
		prompt := task.prompt()
		response, ok := test.ask(prompt, nil)
		if !ok {
			return test.finish()
		}
		transcripts = append(transcripts, provider.Exchange{Prompt: prompt, Reply: response.Text})
		before := len(test.SubChecks)
		task.verify(test, index+1, response.Text)
		if passedCount(test.SubChecks[before:]) == len(test.SubChecks)-before {
			complete++
		}
	}
	test.Raw = asJSON(transcripts)
	test.SecondaryMetric = fmt.Sprintf("整题通过率 %d/3", complete)
	passed := passedCount(test.SubChecks)
	test.Summary = fmt.Sprintf("共满足 %d 条要求，%d 道题全部答对。", passed, complete)
	test.Detail = fmt.Sprintf("单条指令遵循率 %.2f%%（%d/%d），%s。", 100*float64(passed)/float64(len(test.SubChecks)), passed, len(test.SubChecks), test.SecondaryMetric)
	return test.finish()
}

type product struct {
	id, category string
	cents, stock int
}

func (item product) price() string { return fmt.Sprintf("%d.%02d", item.cents/100, item.cents%100) }

type catalogTask struct {
	items    []product
	category string
	discount int
}

func newCatalog() catalogTask {
	categories := []string{"office", "kitchen", "outdoor", "travel", "books", "games"}
	rand.Shuffle(len(categories), func(left, right int) { categories[left], categories[right] = categories[right], categories[left] })
	task := catalogTask{category: categories[rand.IntN(3)], discount: 5 + rand.IntN(26)}
	seed := 1000 + rand.IntN(9000)
	stock := rand.Perm(20)
	for index := range 6 {
		quantity := stock[index] + 1
		if index == 1 || index == 5 {
			quantity = 0
		}
		task.items = append(task.items, product{id: fmt.Sprintf("P%d-%d", seed, index+1), category: categories[index%3], cents: 1000 + rand.IntN(19000), stock: quantity})
	}
	return task
}

func (task catalogTask) prompts() []string {
	var seed, stock strings.Builder
	for _, item := range task.items {
		fmt.Fprintf(&seed, "%s %s %s\n", item.id, item.category, item.price())
		fmt.Fprintf(&stock, "%s %d\n", item.id, item.stock)
	}
	return []string{
		"Create a JSON array in this order with exactly these fields: id and category as strings, price as a number with exactly two decimal places. For every turn output only the JSON array, no commentary or fences.\n" + seed.String(),
		fmt.Sprintf("Discount only category %s by %d%%, rounding prices half up to two decimals. Preserve order and all existing fields and other prices. Add only integer stock as listed by id. Return the entire JSON array only.\n%s", task.category, task.discount, stock.String()),
		"Remove all products with stock == 0, then sort by stock descending. Preserve every remaining field and value including two decimal places for prices. Return only the JSON array.",
	}
}

func (task catalogTask) expected(turn int) []product {
	items := slices.Clone(task.items)
	if turn >= 2 {
		for index, item := range items {
			if item.category == task.category {
				items[index].cents = (item.cents*(100-task.discount) + 50) / 100
			}
		}
	}
	if turn == 3 {
		items = slices.DeleteFunc(items, func(item product) bool { return item.stock == 0 })
		slices.SortFunc(items, func(left, right product) int { return cmp.Compare(right.stock, left.stock) })
	}
	return items
}

func (task catalogTask) verify(test *advancedProbe, turn int, reply string) {
	prefix := fmt.Sprintf("第 %d 轮 · ", turn)
	var rows []map[string]json.RawMessage
	valid := json.Unmarshal([]byte(reply), &rows) == nil && rows != nil
	test.check(prefix+"纯 JSON 数组", valid, "")
	expected := task.expected(turn)
	byID := make(map[string]map[string]json.RawMessage)
	order := valid && len(rows) == len(expected)
	for index, row := range rows {
		var id string
		if json.Unmarshal(row["id"], &id) == nil {
			byID[id] = row
		}
		order = order && index < len(expected) && id == expected[index].id
	}
	identities := valid && len(rows) == len(expected) && len(byID) == len(expected)
	fields, discounted, untouched, stock := valid, valid, valid, valid
	fieldCount := 3
	if turn > 1 {
		fieldCount = 4
	}
	for _, item := range expected {
		row, found := byID[item.id]
		identities = identities && found
		var category string
		fields = fields && len(row) == fieldCount && json.Unmarshal(row["category"], &category) == nil && category == item.category && row["price"] != nil && (row["stock"] != nil) == (turn > 1)
		priceOK := string(row["price"]) == item.price()
		if turn > 1 && item.category == task.category {
			discounted = discounted && priceOK
		} else {
			untouched = untouched && priceOK
		}
		stock = stock && string(row["stock"]) == strconv.Itoa(item.stock)
	}
	orderLabel, idsLabel := "原始顺序", "商品编号与数量"
	if turn == 3 {
		orderLabel, idsLabel = "库存降序", "仅移除零库存商品"
	}
	test.check(prefix+idsLabel, identities, fmt.Sprintf("应有 %d 件，实际 %d 件", len(expected), len(rows)))
	test.check(prefix+orderLabel, order, "")
	test.check(prefix+"字段与分类不变", fields, "")
	test.check(prefix+"原价保留两位小数", untouched, "")
	if turn > 1 {
		test.check(prefix+"指定分类折扣", discounted, fmt.Sprintf("%s 降价 %d%%", task.category, task.discount))
		test.check(prefix+"库存数量", stock, "")
	}
}

func RunMultiIF(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort string) store.AdvancedTestItem {
	test := newAdvanced(ctx, client, config, "multi_if", model, effort)
	task := newCatalog()
	var history []provider.Exchange
	complete := 0
	for index, prompt := range task.prompts() {
		response, ok := test.ask(prompt, history)
		if !ok {
			return test.finish()
		}
		history = append(history, provider.Exchange{Prompt: prompt, Reply: response.Text})
		before := len(test.SubChecks)
		task.verify(test, index+1, response.Text)
		if passedCount(test.SubChecks[before:]) == len(test.SubChecks)-before {
			complete++
		}
	}
	test.SecondaryMetric = fmt.Sprintf("通过 %d/3 轮", complete)
	test.Summary = fmt.Sprintf("三轮修改中，有 %d 轮符合全部要求。", complete)
	test.Detail = fmt.Sprintf("核对 6 件商品，仅对 %s 降价 %d%%，最后移除零库存商品并按库存降序排列。", task.category, task.discount)
	test.Raw = asJSON(history)
	return test.finish()
}
