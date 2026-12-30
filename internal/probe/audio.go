package probe

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"modellens/internal/provider"
	"modellens/internal/store"
)

type audioChallenge struct {
	wav   []byte
	beeps int
	trend string
}

func synthAudio() audioChallenge {
	const rate, samples, tone, stride = 8000, 20000, 1760, 3840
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
	count := 2 + rand.IntN(4)
	trend := "rising"
	if rand.IntN(2) == 1 {
		trend = "falling"
	}
	base := 320 + rand.Float64()*16
	start := (samples - tone - (count-1)*stride) / 2
	for index := range count {
		level := index
		if trend == "falling" {
			level = count - 1 - index
		}
		freq := base * math.Exp2(float64(level)/float64(count-1))
		phase := rand.Float64() * 2 * math.Pi
		for sample := range tone {
			seconds := float64(sample) / rate
			angle := 2*math.Pi*freq*seconds + phase
			envelope := min(1, float64(sample)/80, float64(tone-1-sample)/280) * math.Exp(-7*seconds)
			wave := math.Sin(angle) + .30*math.Sin(2*angle) + .12*math.Sin(3*angle)
			offset := 44 + 2*(start+index*stride+sample)
			order.PutUint16(wav[offset:], uint16(int16(22000*wave*envelope)))
		}
	}
	return audioChallenge{wav, count, trend}
}

func RunNativeAudio(ctx context.Context, client *provider.Client, config provider.ChannelConfig, model, effort string) store.AdvancedTestItem {
	test := newAdvanced(ctx, client, config, "native_audio", model, effort)
	clip := synthAudio()
	test.request.AudioWAV = clip.wav
	response, ok := test.ask(`请听所附 WAV，数出独立提示音的次数，判断音高逐次升高（rising）还是降低（falling）。仅返回严格 JSON {"beeps":整数,"trend":"rising"或"falling"}，不要解释或代码块。`, nil)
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
	var count int
	var trend string
	valid = valid && len(fields) == 2 && fields["beeps"] != nil && fields["trend"] != nil
	countOK := valid && json.Unmarshal(fields["beeps"], &count) == nil && count == clip.beeps
	trendOK := valid && json.Unmarshal(fields["trend"], &trend) == nil && trend == clip.trend
	test.check("提示音次数识别", countOK, fmt.Sprintf("预期 %d 次，回复 %s", clip.beeps, audioField(fields["beeps"])))
	test.check("音高变化趋势识别", trendOK, "预期 "+clip.trend+"，回复 "+audioField(fields["trend"]))
	test.Detail = "本次发送的 WAV · 8 kHz / 16 bit / 单声道 · 2.5 秒"
	test.Summary = fmt.Sprintf("接口已接收音频，听辨通过 %d/2 项。", passedCount(test.SubChecks[1:]))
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
