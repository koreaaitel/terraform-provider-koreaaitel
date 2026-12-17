package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const testElevenLabsVoice = "aBcDeFgHiJkLmNoPqRsT"

func TestAgentEngineBlocks(t *testing.T) {
	api, tf := newAgentScenario(t, false)

	// Creating with an engine block sends the whole configuration in the creation request.
	tf.writeConfig(agentConfig(fmt.Sprintf(`
  name     = "상담"
  language = "ko"
  elevenlabs_agent = {
    llm           = "deepseek-v41-flash"
    voice         = %q
    first_message = "안녕하세요, 한국AI통신입니다."
  }
`, testElevenLabsVoice)))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	api.requireConfiguration(t, `{"outputMode":"elevenlabs_agent","language":"ko","llm":{"provider":"elevenlabs-agent","model":"elevenlabs-agent","llm":"deepseek-v41-flash","voice":"`+testElevenLabsVoice+`","first_message":"안녕하세요, 한국AI통신입니다."}}`, 1)
	tf.requirePlan(nil)

	// The API fills defaults and returns unused slots as null; neither is drift.
	api.mu.Lock()
	api.configuration = json.RawMessage(`{"outputMode":"elevenlabs_agent","language":"ko","knowledge":{"enabled":false,"topK":5},"stt":null,"tts":null,"vad":null,"session":null,"llm":{"provider":"elevenlabs-agent","model":"elevenlabs-agent","llm":"deepseek-v41-flash","voice":"` + testElevenLabsVoice + `","first_message":"안녕하세요, 한국AI통신입니다."}}`)
	api.mu.Unlock()
	tf.requirePlan(nil)

	// A setting left out keeps its current value while the engine stays the same.
	tf.writeConfig(agentConfig(fmt.Sprintf(`
  name     = "상담"
  language = "ko"
  elevenlabs_agent = {
    llm   = "gemini-3.5-flash"
    voice = %q
  }
`, testElevenLabsVoice)))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"elevenlabs_agent","language":"ko","knowledge":{"enabled":false,"topK":5},"llm":{"provider":"elevenlabs-agent","model":"elevenlabs-agent","llm":"gemini-3.5-flash","voice":"`+testElevenLabsVoice+`","first_message":"안녕하세요, 한국AI통신입니다."}}`, 2)
	tf.requirePlan(nil)

	// Switching engines starts from a clean configuration and keeps language and knowledge.
	tf.writeConfig(agentConfig(`
  name      = "상담"
  language  = "ko"
  knowledge = { enabled = true }
  openai_realtime = {
    model = "gpt-realtime-2.1"
    tts = {
      provider = "typecast"
      model    = "ssfm-v31"
      voice    = "tc_0123456789abcdef01234567"
    }
  }
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"external_tts","language":"ko","knowledge":{"enabled":true,"topK":5},"llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1"},"tts":{"provider":"typecast","model":"ssfm-v31","voice":"tc_0123456789abcdef01234567"}}`, 3)
	tf.requirePlan(nil)

	// Inside openai_realtime, voice and tts choose between the model voice and an external TTS voice.
	api.mu.Lock()
	api.configuration = json.RawMessage(`{"outputMode":"external_tts","language":"ko","knowledge":{"enabled":true,"topK":5},"llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1","turn_eagerness":"low"},"tts":{"provider":"typecast","model":"ssfm-v31","voice":"tc_0123456789abcdef01234567"},"vad":{"provider":"silero","min_silence_duration":0.4}}`)
	api.mu.Unlock()
	tf.writeConfig(agentConfig(`
  name      = "상담"
  language  = "ko"
  knowledge = { enabled = true }
  openai_realtime = {
    model = "gpt-realtime-2.1"
    voice = "marin"
  }
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	realtime := `{"outputMode":"realtime_voice","language":"ko","knowledge":{"enabled":true,"topK":5},"llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1","turn_eagerness":"low","voice":"marin"},"vad":{"provider":"silero","min_silence_duration":0.4}}`
	api.requireConfiguration(t, realtime, 4)
	tf.requirePlan(nil)

	// An engine changed outside Terraform is planned back.
	api.mu.Lock()
	api.configuration = json.RawMessage(`{"outputMode":"live","language":"ko","knowledge":{"enabled":true,"topK":5},"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"noeul"}}`)
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"realtime_voice","language":"ko","knowledge":{"enabled":true,"topK":5},"llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1","voice":"marin"}}`, 5)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(fmt.Sprintf(`
  name     = "상담"
  language = "ko"
  pipeline = {
    stt = { model = "gpt-4o-transcribe" }
    llm = { model = "gpt-5.4-mini" }
    tts = {
      provider = "elevenlabs"
      model    = "eleven_v4_turbo"
      voice    = %q
      speed    = 1.1
    }
    vad  = { min_silence_duration = 0.5 }
    turn = { allow_interruptions = false }
  }
`, testElevenLabsVoice)))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"pipeline","language":"ko","knowledge":{"enabled":true,"topK":5},"stt":{"provider":"openai","model":"gpt-4o-transcribe"},"llm":{"provider":"openai","model":"gpt-5.4-mini"},"tts":{"provider":"elevenlabs","model":"eleven_v4_turbo","voice":"`+testElevenLabsVoice+`","speed":1.1},"vad":{"provider":"silero","min_silence_duration":0.5},"session":{"allow_interruptions":false}}`, 6)
	tf.requirePlan(nil)

	// Removing the engine block stops managing it and leaves the agent as it is.
	tf.writeConfig(agentConfig(`name = "상담"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"pipeline","language":"ko","knowledge":{"enabled":true,"topK":5},"stt":{"provider":"openai","model":"gpt-4o-transcribe"},"llm":{"provider":"openai","model":"gpt-5.4-mini"},"tts":{"provider":"elevenlabs","model":"eleven_v4_turbo","voice":"`+testElevenLabsVoice+`","speed":1.1},"vad":{"provider":"silero","min_silence_duration":0.5},"session":{"allow_interruptions":false}}`, 6)
	tf.requirePlan(nil)
}

func TestAgentEngineLanguageOnlyCreate(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	// Without an engine the agent is created with the API default and then updated.
	tf.writeConfig(agentConfig(`
  name      = "상담"
  language  = "en"
  knowledge = { top_k = 3 }
`))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	var want map[string]any
	if err := json.Unmarshal([]byte(defaultTestAgentConfiguration), &want); err != nil {
		t.Fatal(err)
	}
	want["language"] = "en"
	want["knowledge"] = map[string]any{"enabled": false, "topK": 3}
	for key, value := range want {
		if value == nil {
			delete(want, key)
		}
	}
	encoded, _ := json.Marshal(want)
	api.requireConfiguration(t, string(encoded), 1)
	tf.requirePlan(nil)
}

func TestAgentEnginePlanValidation(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	for _, tc := range []struct{ name, attributes, diagnostic string }{
		{"gemini_voice", `
  gemini_duplex = { voice = "marin" }`, "Gemini Duplex 설정 값이 올바르지 않습니다."},
		{"gemini_thinking", `
  gemini_duplex = { thinking_level = "default" }`, "Gemini Duplex 설정 값이 올바르지 않습니다."},
		{"gemini_backchannel", `
  gemini_duplex = { backchannel_frequency = "medium" }`, "Gemini Duplex 설정 값이 올바르지 않습니다."},
		{"gemini_interruption", `
  gemini_duplex = { interruption_frequency = "off" }`, "Gemini Duplex 설정 값이 올바르지 않습니다."},
		{"gemini_idle", `
  gemini_duplex = {}
  idle = { enabled = true }`, "Gemini Duplex는 무응답 재안내를 지원하지 않습니다."},
		{"two_engines", `
  openai_live = { model = "gpt-live-1.1", voice = "marin" }
  xai_realtime = { model = "grok-voice-3.0", voice = "luna" }`, "에이전트 엔진은 하나만 지정할 수 있습니다."},
		{"voice_and_tts", `
  openai_realtime = {
    model = "gpt-realtime-2.1"
    voice = "marin"
    tts   = { provider = "google", model = "chirp_3", voice = "ko-KR-Chirp3-HD-Aoede" }
  }`, "목소리를 하나만 지정하세요."},
		{"no_voice", `
  openai_realtime = { model = "gpt-realtime-2.1" }`, "목소리를 하나만 지정하세요."},
		{"realtime_voice", `
  openai_realtime = { model = "gpt-realtime-2.1", voice = "noeul" }`, "모델에서 지원하지 않는 음성입니다."},
		{"live_model", `
  openai_live = { model = "gpt-live-1", voice = "marin" }`, "지원하지 않는 GPT-Live 모델입니다."},
		{"elevenlabs_voice", `
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = "short" }`, "ElevenLabs 음성 ID가 올바르지 않습니다."},
		{"tts_elevenlabs_voice", `
  pipeline = {
    stt = { model = "gpt-4o-transcribe" }
    llm = { model = "gpt-5.4-mini" }
    tts = { provider = "elevenlabs", model = "eleven_v4_turbo", voice = "short" }
  }`, "ElevenLabs 음성 ID가 올바르지 않습니다."},
		{"first_message", fmt.Sprintf(`
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = %q, first_message = %q }`, testElevenLabsVoice, strings.Repeat("가", 401)), "첫 인사 문장이 너무 깁니다."},
		{"begin_delay", fmt.Sprintf(`
  begin_message_delay_ms = 500
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = %q }`, testElevenLabsVoice), "elevenlabs_agent와 함께 쓸 수 없습니다."},
		{"prewarm", fmt.Sprintf(`
  outbound_prewarm = true
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = %q }`, testElevenLabsVoice), "elevenlabs_agent와 함께 쓸 수 없습니다."},
		{"idle_prompt", fmt.Sprintf(`
  idle = { enabled = true, prompt = "여보세요?" }
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = %q }`, testElevenLabsVoice), "elevenlabs_agent와 함께 쓸 수 없습니다."},
		{"configuration_mix", `
  language = "ko"
  configuration = { language = "en" }`, "configuration은 새 엔진 설정과 함께 쓸 수 없습니다."},
		{"top_k", `
  knowledge = { top_k = 11 }`, "검색할 문서 조각 수가 올바르지 않습니다."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tf.writeConfig(agentConfig(`  name = "상담"` + tc.attributes))
			out, err := tf.run("plan", "-input=false", "-no-color")
			tf.requireFailure(out, err, tc.diagnostic)
		})
	}

	// The ElevenLabs agent accepts the idle timeout and count.
	tf.writeConfig(agentConfig(fmt.Sprintf(`
  name = "상담"
  idle = { enabled = true, timeout = 10, max_nudges = 1 }
  elevenlabs_agent = { llm = "deepseek-v41-flash", voice = %q }`, testElevenLabsVoice)))
	tf.requirePlan(map[string]string{agentAddress: "create"})
	api.requireAgent(t, testAgentRecord{})
}

func TestAgentVoiceDataSource(t *testing.T) {
	_, tf := newAgentScenario(t, false)
	tf.writeConfig(testProviderConfig + `
data "koreaaitel_agent_voice" "suah" {
  voice_provider = "elevenlabs"
  name           = "한수아"
}

data "koreaaitel_agent_voice" "typecast" {
  voice_provider = "typecast"
  name           = "지우"
}

output "suah" { value = data.koreaaitel_agent_voice.suah.id }
output "suah_custom" { value = data.koreaaitel_agent_voice.suah.is_custom }
output "typecast" { value = data.koreaaitel_agent_voice.typecast.id }
`)
	tf.mustRun("apply", "-input=false", "-auto-approve", "-no-color")
	var outputs map[string]struct{ Value any }
	if err := json.Unmarshal([]byte(tf.mustRun("output", "-json")), &outputs); err != nil {
		t.Fatal(err)
	}
	if outputs["suah"].Value != testElevenLabsVoice || outputs["suah_custom"].Value != true || outputs["typecast"].Value != "tc_0123456789abcdef01234567" {
		t.Fatalf("voice outputs = %+v", outputs)
	}

	for _, tc := range []struct{ provider, name, diagnostic string }{
		{"elevenlabs", "민준", "이름이 여러 개 있습니다"},
		{"elevenlabs", "없는 음성", "이름을 찾을 수 없습니다"},
		{"cartesia", "한수아", "이름을 찾을 수 없습니다"},
		{"azure", "한수아", "지원하지 않는 음성 제공자입니다."},
	} {
		tf.writeConfig(testProviderConfig + fmt.Sprintf(`
data "koreaaitel_agent_voice" "voice" {
  voice_provider = %q
  name           = %q
}
`, tc.provider, tc.name))
		out, err := tf.run("plan", "-input=false", "-no-color")
		tf.requireFailure(out, err, tc.diagnostic)
	}
}

func serveTestAgentVoices(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Authorization") != "Bearer "+testAPIKey || req.Method != http.MethodGet {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	query := req.URL.Query()
	if query.Get("provider") == "typecast" {
		if query.Get("q") != "지우" {
			fmt.Fprint(w, `{"data":[],"meta":{"page":1,"pageSize":100,"total":0}}`)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"tc_0123456789abcdef01234567","provider":"typecast","model":"ssfm-v31","name":"지우","description":"밝은","isCustom":false}],"meta":{"page":1,"pageSize":100,"total":1}}`)
		return
	}
	fmt.Fprintf(w, `{"data":[
  {"id":%q,"provider":"elevenlabs","model":"eleven_flash_v2_5","name":"한수아","description":"차분한","isCustom":true},
  {"id":"bBcDeFgHiJkLmNoPqRsT","provider":"elevenlabs","model":"eleven_flash_v2_5","name":"민준","description":"","isCustom":false},
  {"id":"cBcDeFgHiJkLmNoPqRsT","provider":"elevenlabs","model":"eleven_flash_v2_5","name":"민준","description":"","isCustom":true},
  {"id":"00000000-0000-0000-0000-000000000000","provider":"cartesia","model":"sonic-3.5","name":"민지","description":"","isCustom":false}
]}`, testElevenLabsVoice)
}

func TestAgentEngineMigrationFromConfiguration(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentVoiceConfig("상담", "realtime_voice", "", "gpt-realtime-2.1-mini", "marin"))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	want := `{"outputMode":"realtime_voice","llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1-mini","voice":"marin"}}`
	api.requireConfiguration(t, want, 1)

	// Moving the same settings to the engine block does not write the configuration again.
	tf.writeConfig(agentConfig(`
  name = "상담"
  openai_realtime = {
    model = "gpt-realtime-2.1-mini"
    voice = "marin"
  }
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 1)
	tf.requirePlan(nil)
}

func TestGeminiDuplexEngine(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`
  name = "상담"
  language = "ko"
  gemini_duplex = {
    voice = "Kore"
    thinking_level = "high"
    backchannel_frequency = "high"
    interruption_frequency = "low"
  }`))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	api.requireConfiguration(t, `{"outputMode":"gemini_duplex","language":"ko","llm":{"provider":"gemini-live-duplex","model":"gemini-live-duplex-1","voice":"Kore","thinking_level":"high","backchannel_frequency":"high","interruption_frequency":"low"}}`, 1)
	tf.requirePlan(nil)
	tf.writeConfig(agentConfig(`
  name = "상담"
  language = "ko"
  gemini_duplex = { voice = "Puck" }`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"gemini_duplex","language":"ko","llm":{"provider":"gemini-live-duplex","model":"gemini-live-duplex-1","voice":"Puck","thinking_level":"high","backchannel_frequency":"high","interruption_frequency":"low"}}`, 2)
	tf.requirePlan(nil)
}
