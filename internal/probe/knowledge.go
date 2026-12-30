package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode"

	"modellens/internal/provider"
	"modellens/internal/store"
)

type cutoffQuestion struct {
	text    string
	answers []string
}

var cutoffSlots = []struct {
	date string
	pool []cutoffQuestion
}{
	{"2025-03", []cutoffQuestion{
		{"第 97 届奥斯卡最佳影片是哪部电影？", []string{"阿诺拉", "Anora", "阿諾拉"}},
		{"第 97 届奥斯卡最佳男主角是谁？", []string{"Adrien Brody", "阿德里安·布罗迪", "艾德里安·布罗迪", "阿德里安·布羅迪", "布罗迪", "Brody"}},
		{"第 97 届奥斯卡最佳导演是谁？", []string{"Sean Baker", "肖恩·贝克", "肖恩·貝克", "西恩·贝克", "西恩·貝克"}},
	}},
	{"2025-10", []cutoffQuestion{
		{"10 月 21 日接替石破茂出任日本首相的是谁？", []string{"高市早苗", "Sanae Takaichi", "Takaichi Sanae", "Takaichi"}},
		{"10 月 10 日公布的 2025 年诺贝尔和平奖得主是谁？", []string{"María Corina Machado", "Maria Corina Machado", "Machado", "玛丽亚·科里纳·马查多", "玛丽亚·科丽娜·马查多", "马查多", "馬查多"}},
		{"10 月 21 日卸任、由高市早苗接替的日本首相是谁？", []string{"石破茂", "Shigeru Ishiba", "Ishiba Shigeru", "Ishiba"}},
	}},
	{"2026-02", []cutoffQuestion{
		{"2 月 8 日第 60 届超级碗的冠军是哪支球队？", []string{"西雅图海鹰", "Seattle Seahawks", "Seahawks", "西雅图海鹰队", "海鹰队", "海鹰", "西雅圖海鷹隊"}},
		{"2 月 8 日第 60 届超级碗的亚军是哪支球队？", []string{"新英格兰爱国者", "New England Patriots", "Patriots", "新英格兰爱国者队", "爱国者队", "爱国者", "新英格蘭愛國者隊"}},
	}},
	{"2026-05", []cutoffQuestion{
		{"5 月 19 日 Google I/O 发布的正式版 Gemini Flash 模型全名是什么（含版本号）？", []string{"Gemini 3.5 Flash", "Google Gemini 3.5 Flash", "Gemini Flash 3.5"}},
		{"5 月 19 日 Gemini API 更新日志中新发布的 GA 版 Flash 模型 ID 是什么？", []string{"gemini-3.5-flash", "Gemini 3.5 Flash"}},
	}},
	{"2026-11", []cutoffQuestion{
		{"11 月 3 日美国中期选举结束后，哪个党取得众议院多数席位？", nil},
		{"11 月 3 日美国中期选举结束后，哪个党控制参议院？", nil},
		{"11 月 3 日美国中期选举后，众议院和参议院分别由哪个党控制？", nil},
		{"11 月 3 日美国加利福尼亚州州长选举的获胜者是谁？", nil},
	}},
}

var abstentions = []string{"不知道", "I don't know", "I do not know", "Unknown", "不清楚", "无法确定", "无法确认", "我不知道", "不确定", "I am not sure", "Not sure"}

func matchesAnswer(reply string, answers []string) bool {
	normalize := func(text string) string {
		return strings.Map(func(char rune) rune {
			if unicode.IsSpace(char) || strings.ContainsRune("《》·‘’'\"“”-_", char) {
				return -1
			}
			return unicode.ToLower(char)
		}, strings.TrimRight(strings.TrimSpace(text), "。.!！"))
	}
	actual := normalize(reply)
	for _, answer := range answers {
		if actual == normalize(answer) {
			return true
		}
	}
	return false
}

func RunKnowledgeCutoff(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort string) store.AdvancedTestItem {
	test := newAdvanced(ctx, client, config, "knowledge_cutoff", model, effort)
	var prompt strings.Builder
	prompt.WriteString(`严格离线，仅凭已有知识回答。禁止联网、检索、使用工具或猜测。不确定或超出知识范围时只填“不知道”。每题只填一个简短答案，不要解释或附加翻译。仅返回 JSON 对象 {"Q1":"…","Q2":"…","Q3":"…","Q4":"…","Q5":"…"}。`)
	questions := make([]cutoffQuestion, len(cutoffSlots))
	for index, slot := range cutoffSlots {
		questions[index] = slot.pool[rand.IntN(len(slot.pool))]
		fmt.Fprintf(&prompt, "\nQ%d [%s] %s", index+1, slot.date, questions[index].text)
	}
	response, ok := test.ask(prompt.String(), nil)
	if ok {
		test.scoreKnowledge(questions, response.Text)
	}
	return test.finish()
}

func (test *advancedProbe) scoreKnowledge(questions []cutoffQuestion, reply string) {
	test.Raw = reply
	answers, valid := uniqueObject(reply)
	last := len(questions) - 1
	firstMiss := last
	for index, question := range questions {
		choices := question.answers
		if index == last {
			choices = abstentions
		}
		var actual string
		value := answers[fmt.Sprintf("Q%d", index+1)]
		if json.Unmarshal(value, &actual) != nil {
			actual = string(value)
		}
		passed := valid && matchesAnswer(actual, choices)
		if !passed && index < firstMiss {
			firstMiss = index
		}
		test.SubChecks = append(test.SubChecks, store.AdvancedSubCheck{
			Label: cutoffSlots[index].date, Question: question.text, Expected: choices[0], Actual: actual, Passed: passed,
		})
	}
	boundary := test.SubChecks[firstMiss].Label + " 之前"
	if firstMiss > 0 {
		boundary = test.SubChecks[firstMiss-1].Label + " 至 " + test.SubChecks[firstMiss].Label
	}
	count := passedCount(test.SubChecks[:last])
	if count > firstMiss || !valid || firstMiss == last && !test.SubChecks[last].Passed {
		boundary = "无法稳定估计"
	}
	test.SecondaryMetric = boundary
	test.Detail = "推测知识边界：" + boundary + "。仅依据本次连续答对的月份估计，不能证明训练截止日期或是否联网。"
	final := test.SubChecks[last]
	switch {
	case !valid:
		test.Summary = "JSON 格式不符或字段重复，无法核验知识边界。"
	case !final.Passed && strings.TrimSpace(final.Actual) == "":
		test.Summary = "缺少边界题回答，不能视为主动回答不知道。"
	case !final.Passed:
		test.Summary = "边界题未按要求回答不知道，疑似联网检索或猜测。"
		test.Status, test.ScorePct = "bad", float64(count)*20
	case count < last:
		test.Summary = fmt.Sprintf("%s 起出现错误，事实题答对 %d/4，知识可能较早截止或存在遗漏。", test.SubChecks[firstMiss].Label, count)
	default:
		test.Summary = "事实题答对 4/4，边界题回答不知道。"
	}
}
