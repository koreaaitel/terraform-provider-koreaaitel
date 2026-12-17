package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// An engine block selects how the agent talks. Each block name matches the API's llm.provider value
// (hyphens become underscores), so REST, MCP and Terraform use the same words.

type engineLeaf struct {
	key      string // JSON key inside the mapped object
	typ      attr.Type
	required bool
	desc     string
}

type engineObject struct {
	key      string            // JSON key under the configuration root
	consts   map[string]string // fixed JSON values written with the object
	leaves   map[string]engineLeaf
	required bool
	desc     string
}

type agentEngine struct {
	name     string // Terraform attribute
	provider string // configuration.llm.provider
	model    string // fixed configuration.llm.model, if the API keeps a constant there
	desc     string
	llm      map[string]engineLeaf   // leaves mapped to configuration.llm
	objects  map[string]engineObject // nested blocks mapped to configuration.<key>
	mode     func(fields map[string]attr.Value) string
}

var elevenLabsVoicePattern = regexp.MustCompile(`^[A-Za-z0-9]{20}$`)

func stringLeaf(key string, required bool, desc string) engineLeaf {
	return engineLeaf{key: key, typ: types.StringType, required: required, desc: desc}
}

func numberLeaf(key, desc string) engineLeaf {
	return engineLeaf{key: key, typ: types.Float64Type, desc: desc}
}

func ttsObject(required bool) engineObject {
	return engineObject{
		key:      "tts",
		required: required,
		desc:     "음성 합성(TTS) 설정입니다.",
		leaves: map[string]engineLeaf{
			"provider": stringLeaf("provider", true, "TTS 제공자입니다. cartesia, elevenlabs, google, typecast, xai 중 하나입니다."),
			"model":    stringLeaf("model", true, "TTS 모델 ID입니다. 예: eleven_v4_turbo, sonic-3.5, chirp_3."),
			"voice":    stringLeaf("voice", true, "TTS 음성 ID입니다. koreaaitel_agent_voice 데이터 소스로 찾을 수 있습니다."),
			"speed":    numberLeaf("speed", "말하기 속도입니다. 제공자마다 범위가 다릅니다."),
		},
	}
}

var vadObject = engineObject{
	key:    "vad",
	consts: map[string]string{"provider": "silero"},
	desc:   "우리 쪽 발화 감지(VAD) 설정입니다. 지정하면 모델 서버의 턴 감지 대신 이 설정을 씁니다.",
	leaves: map[string]engineLeaf{
		"min_silence_duration":    numberLeaf("min_silence_duration", "말이 끝났다고 볼 침묵 길이(초)입니다. 0~3."),
		"min_speech_duration":     numberLeaf("min_speech_duration", "말로 인정할 최소 길이(초)입니다. 0~1."),
		"prefix_padding_duration": numberLeaf("prefix_padding_duration", "말 앞에 붙여 보낼 길이(초)입니다. 0~2."),
		"activation_threshold":    numberLeaf("activation_threshold", "말로 판정할 확률 기준입니다. 0~1."),
	},
}

var turnObject = engineObject{
	key:  "session",
	desc: "말 차례와 끼어들기 설정입니다.",
	leaves: map[string]engineLeaf{
		"allow_interruptions":       {key: "allow_interruptions", typ: types.BoolType, desc: "상대가 말하면 에이전트 말을 멈춥니다."},
		"min_endpointing_delay":     numberLeaf("min_endpointing_delay", "말이 끝난 뒤 응답 전 최소 대기(초)입니다. 0~5."),
		"max_endpointing_delay":     numberLeaf("max_endpointing_delay", "말이 끝난 뒤 응답 전 최대 대기(초)입니다. 0~15."),
		"min_interruption_duration": numberLeaf("min_interruption_duration", "끼어들기로 인정할 최소 길이(초)입니다. 0~2."),
	},
}

func constMode(mode string) func(map[string]attr.Value) string {
	return func(map[string]attr.Value) string { return mode }
}

var agentEngines = []agentEngine{
	{
		name:     "openai_realtime",
		provider: "openai-realtime",
		desc:     "OpenAI Realtime 음성 모델입니다. voice를 주면 모델이 직접 말하고, tts를 주면 외부 TTS 목소리로 말합니다.",
		llm: map[string]engineLeaf{
			"model": stringLeaf("model", true, "Realtime 모델 ID입니다. gpt-realtime-2.1 또는 gpt-realtime-2.1-mini."),
			"voice": stringLeaf("voice", false, "모델 내장 음성 ID입니다. tts와 함께 쓸 수 없습니다."),
		},
		objects: map[string]engineObject{"tts": ttsObject(false), "vad": vadObject, "turn": turnObject},
		mode: func(fields map[string]attr.Value) string {
			if fields["tts"].IsNull() {
				return "realtime_voice"
			}
			return "external_tts"
		},
	},
	{
		name:     "openai_live",
		provider: "openai-live",
		desc:     "OpenAI GPT-Live 전이중 음성 모델입니다.",
		llm: map[string]engineLeaf{
			"model": stringLeaf("model", true, "GPT-Live 모델 ID입니다. 예: gpt-live-1.1."),
			"voice": stringLeaf("voice", true, "모델 내장 음성 ID입니다."),
		},
		mode: constMode("live"),
	},
	{
		name:     "gemini_duplex",
		provider: "gemini-live-duplex",
		model:    "gemini-live-duplex-1",
		desc:     "Gemini Live Duplex 1 전이중 음성 모델입니다. 첫 인사 시점은 모델이 결정합니다.",
		llm: map[string]engineLeaf{
			"voice":                  stringLeaf("voice", false, "모델 내장 음성입니다. Fola, Kore, Puck."),
			"thinking_level":         stringLeaf("thinking_level", false, "추론 강도입니다. low, medium, high."),
			"backchannel_frequency":  stringLeaf("backchannel_frequency", false, "AI 맞장구 빈도입니다. low, default, high."),
			"interruption_frequency": stringLeaf("interruption_frequency", false, "AI 끼어들기 빈도입니다. low, default, high."),
		},
		mode: constMode("gemini_duplex"),
	},
	{
		name:     "xai_realtime",
		provider: "xai-realtime",
		desc:     "xAI Grok Voice 실시간 음성 모델입니다.",
		llm: map[string]engineLeaf{
			"model": stringLeaf("model", true, "Grok Voice 모델 ID입니다. 예: grok-voice-3.0."),
			"voice": stringLeaf("voice", true, "모델 내장 음성 ID입니다."),
			"speed": numberLeaf("speed", "말하기 속도입니다. 0.7~1.5."),
		},
		mode: constMode("grok"),
	},
	{
		name:     "elevenlabs_realtime",
		provider: "elevenlabs-realtime",
		desc:     "ElevenLabs Realtime 음성 모델입니다.",
		llm: map[string]engineLeaf{
			"model":          stringLeaf("model", true, "ElevenLabs Realtime 모델 ID입니다. 예: eleven_realtime_v1_max."),
			"voice":          stringLeaf("voice", true, "ElevenLabs 음성 ID(20자)입니다."),
			"turn_eagerness": stringLeaf("turn_eagerness", false, "상대 말이 끝났다고 보는 빠르기입니다. low, medium, high."),
		},
		mode: constMode("elevenlabs"),
	},
	{
		name:     "elevenlabs_agent",
		provider: "elevenlabs-agent",
		model:    "elevenlabs-agent",
		desc:     "ElevenLabs 에이전트 엔진입니다. 한국AI통신이 설정을 ElevenLabs 에이전트로 만들어 관리합니다.",
		llm: map[string]engineLeaf{
			"llm":           stringLeaf("llm", true, "응답을 만드는 LLM ID입니다. 예: deepseek-v41-flash, gemini-3.5-flash."),
			"voice":         stringLeaf("voice", true, "ElevenLabs 음성 ID(20자)입니다."),
			"first_message": stringLeaf("first_message", false, "연결 직후 에이전트가 먼저 하는 말입니다. 최대 400자이며 greeting = true일 때 사용합니다."),
		},
		mode: constMode("elevenlabs_agent"),
	},
	{
		name:     "pipeline",
		provider: "openai",
		desc:     "음성 인식(STT) → 텍스트 LLM → 음성 합성(TTS) 순서로 처리하는 구성입니다.",
		objects: map[string]engineObject{
			"stt": {
				key: "stt", required: true, consts: map[string]string{"provider": "openai"}, desc: "음성 인식 설정입니다.",
				leaves: map[string]engineLeaf{
					"model":    stringLeaf("model", true, "STT 모델 ID입니다. 예: gpt-4o-transcribe."),
					"language": stringLeaf("language", false, "인식 언어 코드입니다. 예: ko."),
				},
			},
			"llm": {
				key: "llm", required: true, consts: map[string]string{"provider": "openai"}, desc: "텍스트 LLM 설정입니다.",
				leaves: map[string]engineLeaf{
					"model": stringLeaf("model", true, "LLM 모델 ID입니다. 예: gpt-5.4-mini."),
				},
			},
			"tts":  ttsObject(true),
			"vad":  vadObject,
			"turn": turnObject,
		},
		mode: constMode("pipeline"),
	},
}

func agentEngineByName(name string) agentEngine {
	for _, engine := range agentEngines {
		if engine.name == name {
			return engine
		}
	}
	panic("unknown agent engine " + name)
}

func agentEngineNames() []string {
	names := make([]string, len(agentEngines))
	for i, engine := range agentEngines {
		names[i] = engine.name
	}
	return names
}

func (o engineObject) attrTypes() map[string]attr.Type {
	attrTypes := map[string]attr.Type{}
	for name, leaf := range o.leaves {
		attrTypes[name] = leaf.typ
	}
	return attrTypes
}

func (e agentEngine) attrTypes() map[string]attr.Type {
	attrTypes := map[string]attr.Type{}
	for name, leaf := range e.llm {
		attrTypes[name] = leaf.typ
	}
	for name, object := range e.objects {
		attrTypes[name] = types.ObjectType{AttrTypes: object.attrTypes()}
	}
	return attrTypes
}

func leafSchema(leaf engineLeaf) schema.Attribute {
	switch leaf.typ {
	case types.BoolType:
		return schema.BoolAttribute{Required: leaf.required, Optional: !leaf.required, Description: leaf.desc}
	case types.Float64Type:
		return schema.Float64Attribute{Required: leaf.required, Optional: !leaf.required, Description: leaf.desc}
	default:
		return schema.StringAttribute{Required: leaf.required, Optional: !leaf.required, Description: leaf.desc}
	}
}

func (e agentEngine) schema() schema.SingleNestedAttribute {
	attributes := map[string]schema.Attribute{}
	for name, leaf := range e.llm {
		attributes[name] = leafSchema(leaf)
	}
	for name, object := range e.objects {
		nested := map[string]schema.Attribute{}
		for leafName, leaf := range object.leaves {
			nested[leafName] = leafSchema(leaf)
		}
		attributes[name] = schema.SingleNestedAttribute{
			Required: object.required, Optional: !object.required, Description: object.desc, Attributes: nested,
		}
	}
	others := slices.DeleteFunc(agentEngineNames(), func(name string) bool { return name == e.name })
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: e.desc + " " + strings.Join(others, ", ") + "와 함께 쓸 수 없습니다.",
		Attributes:  attributes,
	}
}

// engines returns the engine blocks in agentEngines order.
func (m *agentModel) engines() []*types.Object {
	return []*types.Object{&m.OpenAIRealtime, &m.OpenAILive, &m.GeminiDuplex, &m.XAIRealtime, &m.ElevenLabsRealtime, &m.ElevenLabsAgent, &m.Pipeline}
}

func (m *agentModel) selectedEngine() (agentEngine, types.Object, bool) {
	for i, value := range m.engines() {
		if !value.IsNull() {
			return agentEngines[i], *value, true
		}
	}
	return agentEngine{}, types.Object{}, false
}

func (m *agentModel) setNullEngines() {
	for i, value := range m.engines() {
		*value = types.ObjectNull(agentEngines[i].attrTypes())
	}
	m.Knowledge = types.ObjectNull(agentKnowledgeTypes)
}

func (m *agentModel) managesRuntime() bool {
	_, _, selected := m.selectedEngine()
	return selected || !m.Language.IsNull() || !m.Knowledge.IsNull()
}

func agentRuntimeSchemas() map[string]schema.Attribute {
	attributes := map[string]schema.Attribute{
		"language": schema.StringAttribute{Optional: true, Description: "에이전트의 기본 언어 코드입니다. 예: ko, en."},
		"knowledge": schema.SingleNestedAttribute{
			Optional:    true,
			Description: "통화 중 등록한 지식 문서의 검색 설정입니다.",
			Attributes: map[string]schema.Attribute{
				"enabled": schema.BoolAttribute{Optional: true, Description: "통화 중 등록한 지식 문서를 검색합니다."},
				"top_k":   schema.Int64Attribute{Optional: true, Description: "검색할 문서 조각 수입니다. 1~10이며 API 기본값은 5입니다."},
			},
		},
	}
	for _, engine := range agentEngines {
		attributes[engine.name] = engine.schema()
	}
	return attributes
}

// validateAgentRuntime checks the engine blocks, language and knowledge against each other and the call settings.
func (m *agentModel) validateAgentRuntime(diags *diag.Diagnostics) {
	var selected []string
	for i, value := range m.engines() {
		if !value.IsNull() {
			selected = append(selected, agentEngines[i].name)
		}
	}
	if len(selected) > 1 {
		diags.AddError("에이전트 엔진은 하나만 지정할 수 있습니다.", fmt.Sprintf("%s 중 하나만 남기세요.", strings.Join(selected, ", ")))
	}
	if !m.Configuration.IsNull() && m.managesRuntime() {
		diags.AddAttributeError(path.Root("configuration"), "configuration은 새 엔진 설정과 함께 쓸 수 없습니다.",
			"configuration 대신 엔진 블록(예: openai_realtime)과 language, knowledge를 사용하세요.")
	}
	if !m.Language.IsNull() && !m.Language.IsUnknown() && strings.TrimSpace(m.Language.ValueString()) == "" {
		diags.AddAttributeError(path.Root("language"), "에이전트 언어가 비어 있습니다.", "ko 또는 en과 같은 언어 코드를 입력하세요.")
	}
	if !m.Knowledge.IsNull() && !m.Knowledge.IsUnknown() {
		kp := path.Root("knowledge")
		enabled, topK := agentKnowledgeOptions(m.Knowledge)
		if enabled.IsNull() && topK.IsNull() {
			diags.AddAttributeError(kp, "지식 검색 설정이 비어 있습니다.", "enabled 또는 top_k를 입력하세요.")
		}
		if !topK.IsNull() && !topK.IsUnknown() && (topK.ValueInt64() < 1 || topK.ValueInt64() > 10) {
			diags.AddAttributeError(kp.AtName("top_k"), "검색할 문서 조각 수가 올바르지 않습니다.", "1~10 사이의 정수를 입력하세요.")
		}
	}
	engine, value, ok := m.selectedEngine()
	if !ok || value.IsUnknown() {
		return
	}
	p := path.Root(engine.name)
	fields := value.Attributes()
	known := func(v attr.Value) bool { return !v.IsNull() && !v.IsUnknown() }
	text := func(v attr.Value) string { return v.(types.String).ValueString() }
	checkElevenLabsVoice := func(at path.Path, v attr.Value) {
		if known(v) && !elevenLabsVoicePattern.MatchString(text(v)) {
			diags.AddAttributeError(at, "ElevenLabs 음성 ID가 올바르지 않습니다.", "20자 영숫자 음성 ID를 입력하세요. koreaaitel_agent_voice 데이터 소스로 찾을 수 있습니다.")
		}
	}
	checkTTS := func(at path.Path, v attr.Value) {
		if !known(v) {
			return
		}
		tts := v.(types.Object).Attributes()
		if known(tts["provider"]) && text(tts["provider"]) == "elevenlabs" {
			checkElevenLabsVoice(at.AtName("voice"), tts["voice"])
		}
	}
	switch engine.name {
	case "openai_realtime":
		voice, tts := fields["voice"], fields["tts"]
		if !voice.IsUnknown() && !tts.IsUnknown() && voice.IsNull() == tts.IsNull() {
			diags.AddAttributeError(p, "목소리를 하나만 지정하세요.", "모델 내장 음성은 voice, 외부 TTS 목소리는 tts 중 하나만 입력하세요.")
		}
		modelVoices := agentVoiceModes["realtime_voice"].modelVoices
		if known(fields["model"]) {
			voices, supported := modelVoices[text(fields["model"])]
			if !supported {
				diags.AddAttributeError(p.AtName("model"), "지원하지 않는 Realtime 모델입니다.",
					"지원하는 모델은 "+strings.Join(slices.Sorted(maps.Keys(modelVoices)), ", ")+"입니다.")
			} else if known(voice) && !slices.Contains(voices, text(voice)) {
				diags.AddAttributeError(p.AtName("voice"), "모델에서 지원하지 않는 음성입니다.",
					fmt.Sprintf("%q 모델에서 %q를 사용할 수 없습니다. koreaaitel_agent 문서의 ‘내장 음성 ID’에서 확인하세요.", text(fields["model"]), text(voice)))
			}
		}
		checkTTS(p.AtName("tts"), tts)
	case "openai_live":
		modelVoices := agentVoiceModes["live"].modelVoices
		if known(fields["model"]) {
			voices, supported := modelVoices[text(fields["model"])]
			if !supported {
				diags.AddAttributeError(p.AtName("model"), "지원하지 않는 GPT-Live 모델입니다.",
					"지원하는 모델은 "+strings.Join(slices.Sorted(maps.Keys(modelVoices)), ", ")+"입니다.")
			} else if known(fields["voice"]) && !slices.Contains(voices, text(fields["voice"])) {
				diags.AddAttributeError(p.AtName("voice"), "모델에서 지원하지 않는 음성입니다.",
					fmt.Sprintf("%q 모델에서 %q를 사용할 수 없습니다. koreaaitel_agent 문서의 ‘내장 음성 ID’에서 확인하세요.", text(fields["model"]), text(fields["voice"])))
			}
		}
	case "gemini_duplex":
		check := func(key string, choices ...string) {
			if v := fields[key]; known(v) && !slices.Contains(choices, text(v)) {
				diags.AddAttributeError(p.AtName(key), "Gemini Duplex 설정 값이 올바르지 않습니다.",
					key+"에 "+strings.Join(choices, ", ")+" 중 하나를 입력하세요.")
			}
		}
		check("voice", "Fola", "Kore", "Puck")
		check("thinking_level", "low", "medium", "high")
		check("backchannel_frequency", "low", "default", "high")
		check("interruption_frequency", "low", "default", "high")
		if known(m.Idle) {
			idle := m.Idle.Attributes()
			enabled := idle["enabled"].(types.Bool)
			if enabled.ValueBool() || !idle["timeout"].IsNull() || !idle["prompt"].IsNull() || !idle["max_nudges"].IsNull() {
				diags.AddAttributeError(path.Root("idle"), "Gemini Duplex는 무응답 재안내를 지원하지 않습니다.",
					"idle을 생략하거나 기존 설정을 끄려면 idle = { enabled = false }를 사용하세요.")
			}
		}
	case "elevenlabs_realtime":
		checkElevenLabsVoice(p.AtName("voice"), fields["voice"])
	case "elevenlabs_agent":
		checkElevenLabsVoice(p.AtName("voice"), fields["voice"])
		if known(fields["first_message"]) && len(utf16.Encode([]rune(text(fields["first_message"])))) > 400 {
			diags.AddAttributeError(p.AtName("first_message"), "첫 인사 문장이 너무 깁니다.", "400자 이내로 입력하세요.")
		}
		// The ElevenLabs agent engine runs turn-taking and the opening line itself; these settings have no effect there.
		unused := "ElevenLabs 에이전트 엔진에서는 쓰이지 않는 설정입니다. 이 값을 지우세요."
		if !m.BeginMessageDelayMs.IsNull() {
			diags.AddAttributeError(path.Root("begin_message_delay_ms"), "elevenlabs_agent와 함께 쓸 수 없습니다.", unused)
		}
		if !m.OutboundPrewarm.IsNull() {
			diags.AddAttributeError(path.Root("outbound_prewarm"), "elevenlabs_agent와 함께 쓸 수 없습니다.", unused)
		}
		if !m.Idle.IsNull() && !m.Idle.IsUnknown() && !m.Idle.Attributes()["prompt"].IsNull() {
			diags.AddAttributeError(path.Root("idle").AtName("prompt"), "elevenlabs_agent와 함께 쓸 수 없습니다.",
				"ElevenLabs 에이전트는 다시 물을 문장을 직접 만듭니다. timeout과 max_nudges만 지정하세요.")
		}
	case "pipeline":
		checkTTS(p.AtName("tts"), fields["tts"])
	}
}

func leafJSON(value attr.Value) any {
	switch v := value.(type) {
	case types.String:
		return v.ValueString()
	case types.Float64:
		return v.ValueFloat64()
	case types.Bool:
		return v.ValueBool()
	case types.Int64:
		return v.ValueInt64()
	}
	return nil
}

func leafValue(raw any, typ attr.Type) attr.Value {
	switch typ {
	case types.BoolType:
		if b, ok := raw.(bool); ok {
			return types.BoolValue(b)
		}
		return types.BoolNull()
	case types.Float64Type:
		if f, ok := raw.(float64); ok {
			return types.Float64Value(f)
		}
		return types.Float64Null()
	default:
		if s, ok := raw.(string); ok {
			return types.StringValue(s)
		}
		return types.StringNull()
	}
}

func jsonObject(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}

func copyJSONObject(object map[string]any) map[string]any {
	copied := map[string]any{}
	for key, value := range object {
		if value != nil {
			copied[key] = value
		}
	}
	return copied
}

func parseConfigurationMap(raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var configuration map[string]any
	if err := json.Unmarshal(raw, &configuration); err != nil || configuration == nil {
		return nil, errors.New("API 응답에서 현재 실행 설정을 확인하지 못했습니다.")
	}
	// Unused slots are returned as null and must be omitted in a replacement request.
	return stripJSONNulls(configuration).(map[string]any), nil
}

func stripJSONNulls(value any) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	stripped := map[string]any{}
	for key, nested := range object {
		if nested != nil {
			stripped[key] = stripJSONNulls(nested)
		}
	}
	return stripped
}

func configurationProvider(configuration map[string]any) string {
	provider, _ := jsonObject(configuration["llm"])["provider"].(string)
	return provider
}

// desiredConfiguration builds the replacement configuration from the engine block, language and knowledge.
// current is the API's configuration, or nil when the agent does not exist yet. Settings the user leaves out
// keep their current values while the engine stays the same; switching engines starts from a clean slate and
// keeps only the language and knowledge settings. It returns nil when nothing needs to change.
func (m *agentModel) desiredConfiguration(current map[string]any) (map[string]any, error) {
	if m.Language.IsUnknown() || m.Knowledge.IsUnknown() {
		return nil, errors.New("언어와 지식 검색 설정 값을 확인하세요.")
	}
	engine, block, selected := m.selectedEngine()
	if !selected && current == nil {
		return nil, nil
	}
	configuration := copyJSONObject(current)
	if selected {
		if block.IsUnknown() {
			return nil, fmt.Errorf("%s 설정 값을 확인하세요.", engine.name)
		}
		fields := block.Attributes()
		for _, value := range fields {
			if value.IsUnknown() {
				return nil, fmt.Errorf("%s 설정 값을 확인하세요.", engine.name)
			}
		}
		sameEngine := configurationProvider(current) == engine.provider
		if !sameEngine {
			configuration = map[string]any{}
			for _, key := range []string{"language", "knowledge"} {
				if value, ok := current[key]; ok {
					configuration[key] = value
				}
			}
		}
		llm := map[string]any{}
		if sameEngine {
			llm = copyJSONObject(jsonObject(configuration["llm"]))
		}
		llm["provider"] = engine.provider
		if engine.model != "" {
			llm["model"] = engine.model
		}
		for name, leaf := range engine.llm {
			if value := fields[name]; !value.IsNull() {
				llm[leaf.key] = leafJSON(value)
			}
		}
		configuration["llm"] = llm
		for _, name := range slices.Sorted(maps.Keys(engine.objects)) {
			object := engine.objects[name]
			value := fields[name].(types.Object)
			if value.IsNull() {
				continue
			}
			nested := value.Attributes()
			existing := jsonObject(configuration[object.key])
			keep := object.key == "llm" || sameEngine
			if provider, ok := nested["provider"]; ok && keep {
				keep = existing["provider"] == leafJSON(provider)
			}
			target := map[string]any{}
			if keep {
				target = copyJSONObject(existing)
			}
			for key, constant := range object.consts {
				target[key] = constant
			}
			for leafName, leaf := range object.leaves {
				if v := nested[leafName]; !v.IsNull() {
					target[leaf.key] = leafJSON(v)
				}
			}
			configuration[object.key] = target
		}
		configuration["outputMode"] = engine.mode(fields)
		if engine.name == "openai_realtime" {
			// The external TTS mode has no model voice, and the model voice mode has no TTS slot.
			if configuration["outputMode"] == "external_tts" {
				delete(llm, "voice")
			} else {
				delete(configuration, "tts")
			}
		}
	}
	if !m.Language.IsNull() {
		configuration["language"] = m.Language.ValueString()
	}
	if !m.Knowledge.IsNull() {
		enabled, topK := agentKnowledgeOptions(m.Knowledge)
		knowledge := map[string]any{"enabled": false, "topK": float64(5)}
		maps.Copy(knowledge, copyJSONObject(jsonObject(configuration["knowledge"])))
		if !enabled.IsNull() {
			knowledge["enabled"] = enabled.ValueBool()
		}
		if !topK.IsNull() {
			knowledge["topK"] = float64(topK.ValueInt64())
		}
		configuration["knowledge"] = knowledge
	}
	if current != nil && sameJSON(configuration, current) {
		return nil, nil
	}
	return configuration, nil
}

func sameJSON(a, b any) bool {
	left, errLeft := json.Marshal(a)
	right, errRight := json.Marshal(b)
	return errLeft == nil && errRight == nil && string(left) == string(right)
}

// readRuntime refreshes the managed engine block, language and knowledge from the API configuration.
// Values the user leaves out stay unmanaged; a block whose engine is no longer in use becomes null so the
// next plan switches the agent back.
func (m *agentModel) readRuntime(configuration map[string]any) {
	provider := configurationProvider(configuration)
	llm := jsonObject(configuration["llm"])
	for i, value := range m.engines() {
		engine := agentEngines[i]
		if value.IsNull() || value.IsUnknown() {
			continue
		}
		if provider != engine.provider {
			*value = types.ObjectNull(engine.attrTypes())
			continue
		}
		managed := value.Attributes()
		fields := map[string]attr.Value{}
		for name, leaf := range engine.llm {
			fields[name] = managed[name]
			if leaf.required || !managed[name].IsNull() {
				fields[name] = leafValue(llm[leaf.key], leaf.typ)
			}
		}
		for name, object := range engine.objects {
			objectTypes := object.attrTypes()
			nestedManaged := managed[name].(types.Object)
			saved := jsonObject(configuration[object.key])
			if nestedManaged.IsNull() || saved == nil {
				fields[name] = types.ObjectNull(objectTypes)
				continue
			}
			nested := map[string]attr.Value{}
			for leafName, leaf := range object.leaves {
				nested[leafName] = nestedManaged.Attributes()[leafName]
				if leaf.required || !nested[leafName].IsNull() {
					nested[leafName] = leafValue(saved[leaf.key], leaf.typ)
				}
			}
			fields[name] = types.ObjectValueMust(objectTypes, nested)
		}
		*value = types.ObjectValueMust(engine.attrTypes(), fields)
	}
	if !m.Language.IsNull() {
		m.Language = leafValue(configuration["language"], types.StringType).(types.String)
	}
	if !m.Knowledge.IsNull() {
		saved := jsonObject(configuration["knowledge"])
		if saved == nil {
			m.Knowledge = types.ObjectNull(agentKnowledgeTypes)
			return
		}
		enabled, topK := agentKnowledgeOptions(m.Knowledge)
		if !enabled.IsNull() {
			enabled = leafValue(saved["enabled"], types.BoolType).(types.Bool)
		}
		if !topK.IsNull() {
			topK = types.Int64Null()
			if f, ok := saved["topK"].(float64); ok {
				topK = types.Int64Value(int64(f))
			}
		}
		m.Knowledge = types.ObjectValueMust(agentKnowledgeTypes, map[string]attr.Value{"enabled": enabled, "top_k": topK})
	}
}

// setRuntimeChanges puts the replacement configuration into changes when the engine, language or knowledge differ
// from the API. current is nil while creating the agent.
func (m *agentModel) setRuntimeChanges(current *agentRecord, changes *agentSettings) error {
	if !m.managesRuntime() {
		return nil
	}
	var configuration map[string]any
	if current != nil {
		var err error
		if configuration, err = parseConfigurationMap(current.Configuration); err != nil {
			return err
		}
		if configuration == nil {
			return errors.New("API 응답에서 현재 실행 설정을 확인하지 못했습니다.")
		}
	}
	desired, err := m.desiredConfiguration(configuration)
	if err != nil || desired == nil {
		return err
	}
	payload, err := json.Marshal(desired)
	if err != nil {
		return err
	}
	raw := json.RawMessage(payload)
	changes.Configuration = &raw
	return nil
}

func (m *agentModel) runtimeEqual(other agentModel) bool {
	theirs := other.engines()
	for i, value := range m.engines() {
		if !value.Equal(*theirs[i]) {
			return false
		}
	}
	return m.Language.Equal(other.Language) && m.Knowledge.Equal(other.Knowledge)
}
