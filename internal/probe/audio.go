package probe

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"modellens/internal/provider"
	"modellens/internal/store"
)

type audioChallenge struct {
	wav       []byte
	groups    [3]int
	contour   string
	longGroup int
}

type audioContour struct {
	name string
	hz   [3]float64
}

var audioContours = [...]audioContour{
	{"rising", [3]float64{280, 440, 680}},
	{"falling", [3]float64{680, 440, 280}},
	{"peak", [3]float64{280, 680, 280}},
	{"valley", [3]float64{680, 280, 680}},
}

func synthAudio() audioChallenge {
	for {
		groups := [3]int{1 + rand.IntN(3), 1 + rand.IntN(3), 1 + rand.IntN(3)}
		if total := groups[0] + groups[1] + groups[2]; total >= 4 && total <= 7 {
			return renderAudio(groups, audioContours[rand.IntN(len(audioContours))], 1+rand.IntN(3))
		}
	}
}

func renderAudio(groups [3]int, contour audioContour, longGroup int) audioChallenge {
	const rate = 8000
	const samples, ms = 5 * rate, rate / 1000
	const short, long, gap, padding = 120 * ms, 340 * ms, 170 * ms, 250 * ms
	wav := make([]byte, 44+samples*2)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	order := binary.LittleEndian
	order.PutUint32(wav[4:], uint32(len(wav)-8))
	order.PutUint32(wav[16:], 16)
	order.PutUint16(wav[20:], 1)
	order.PutUint16(wav[22:], 1)
	order.PutUint32(wav[24:], rate)
	order.PutUint32(wav[28:], rate*2)
	order.PutUint16(wav[32:], 2)
	order.PutUint16(wav[34:], 16)
	order.PutUint32(wav[40:], samples*2)

	total := groups[0] + groups[1] + groups[2]
	occupied := total*short + groups[longGroup-1]*(long-short) + (total-3)*gap
	groupGap := (samples - 2*padding - occupied) / 2
	tuning := .985 + rand.Float64()*.03
	start := padding
	for group, count := range groups {
		duration, decay := short, 7.0
		if group+1 == longGroup {
			duration, decay = long, 3.0
		}
		freq := contour.hz[group] * tuning
		for note := range count {
			if note > 0 {
				start += gap
			}
			phase := rand.Float64() * 2 * math.Pi
			for sample := range duration {
				seconds := float64(sample) / rate
				angle := 2*math.Pi*freq*seconds + phase
				envelope := min(1, float64(sample)/(5*ms), float64(duration-1-sample)/(25*ms)) * math.Exp(-decay*seconds)
				wave := math.Sin(angle) + .30*math.Sin(2*angle) + .12*math.Sin(3*angle)
				offset := 44 + 2*(start+sample)
				order.PutUint16(wav[offset:], uint16(int16(22000*wave*envelope)))
			}
			start += duration
		}
		start += groupGap
	}
	return audioChallenge{wav: wav, groups: groups, contour: contour.name, longGroup: longGroup}
}

func RunNativeAudio(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort string) store.AdvancedTestItem {
	test := newAdvanced(ctx, client, config, "native_audio", model, effort)
	clip := synthAudio()
	test.request.AudioWAV = clip.wav
	response, ok := test.ask(`请听所附 WAV。较长的停顿将声音分为三组，每组内音高相同。
groups：按播放顺序数出每组的音符个数，返回三个整数，每个为 1 到 3。
contour：比较三组的音高，只选 rising（逐组升高）、falling（逐组降低）、peak（先升后降）或 valley（先降后升）。
longGroup：哪一组的单个音符持续时间明显更长？返回组号 1、2 或 3，不要比较整组总时长。
仅返回严格 JSON，格式为 {"groups":[g1,g2,g3],"contour":"类别","longGroup":组号}，不要添加其他字段、解释或代码块。`, nil)
	if config.Proto == provider.ProtoAnthropic {
		test.Status, test.Summary = "skipped", test.Raw
		test.check("原生音频协议接入", false, test.Summary)
		return test.finish()
	}
	test.AudioDataURI = "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(clip.wav)
	if !ok {
		test.check("原生音频协议接入", false, test.Summary)
		return test.finish()
	}
	test.scoreAudio(clip, response.Text)
	return test.finish()
}

func (test *advancedProbe) scoreAudio(clip audioChallenge, reply string) {
	test.Raw = reply
	text := strings.ToLower(reply)
	for _, refusal := range []string{"unsupported audio", "audio is not supported", "does not support audio", "audio input is not supported", "不支持音频", "不支持原生音频"} {
		if strings.Contains(text, refusal) {
			test.Summary = "接口返回不支持音频输入，未进行听辨评分。"
			test.check("原生音频协议接入", false, test.Summary)
			return
		}
	}
	test.check("原生音频协议接入", true, "接口已接收 WAV")
	fields, valid := uniqueObject(reply)
	var groups []int
	var contour string
	var longGroup int
	valid = valid && len(fields) == 3 && fields["groups"] != nil && fields["contour"] != nil && fields["longGroup"] != nil
	groupsOK := valid && json.Unmarshal(fields["groups"], &groups) == nil && slices.Equal(groups, clip.groups[:])
	contourOK := valid && json.Unmarshal(fields["contour"], &contour) == nil && contour == clip.contour
	longOK := valid && json.Unmarshal(fields["longGroup"], &longGroup) == nil && longGroup == clip.longGroup
	expected, _ := json.Marshal(clip.groups)
	test.check("分组节拍计数", groupsOK, fmt.Sprintf("预期 %s，回复 %s", expected, audioField(fields["groups"])))
	test.check("三段音高轮廓", contourOK, "预期 "+clip.contour+"，回复 "+audioField(fields["contour"]))
	test.check("长短音组别定位", longOK, fmt.Sprintf("预期第 %d 组，回复 %s", clip.longGroup, audioField(fields["longGroup"])))
	test.Detail = "本次发送的 WAV · 8 kHz / 16 bit / 单声道 · 5 秒"
	test.Summary = fmt.Sprintf("接口已接收音频，听辨通过 %d/3 项。", passedCount(test.SubChecks[1:]))
	if !valid {
		test.Summary = "接口已接收音频，但回复不符合约定的 JSON 格式。"
	}
}

func audioField(value json.RawMessage) string {
	if len(value) == 0 || len(value) > 24 {
		return "格式不符"
	}
	return strings.Trim(string(value), `"`)
}
