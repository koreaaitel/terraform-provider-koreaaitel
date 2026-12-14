package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var agentLLMTypes = map[string]attr.Type{
	"provider": types.StringType,
	"model":    types.StringType,
	"voice":    types.StringType,
}

var agentKnowledgeTypes = map[string]attr.Type{
	"enabled": types.BoolType,
	"top_k":   types.Int64Type,
}

var agentConfigurationTypes = map[string]attr.Type{
	"output_mode": types.StringType,
	"llm":         types.ObjectType{AttrTypes: agentLLMTypes},
	"language":    types.StringType,
	"knowledge":   types.ObjectType{AttrTypes: agentKnowledgeTypes},
}

var realtimeVoices = []string{
	"marin", "cedar", "alloy", "ash", "ballad", "coral", "echo", "sage", "shimmer", "verse",
}

// The supported model and voice combinations follow the public AgentConfigurationInput API schema.
var agentVoiceModes = map[string]struct {
	provider    string
	modelVoices map[string][]string
}{
	"realtime_voice": {
		provider: "openai-realtime",
		modelVoices: map[string][]string{
			"gpt-realtime-2.1":      realtimeVoices,
			"gpt-realtime-2.1-mini": realtimeVoices,
		},
	},
	"live": {
		provider: "openai-live",
		modelVoices: map[string][]string{
			"gpt-live-1.1": slices.Concat(realtimeVoices, []string{
				"quartz", "ripple", "vesper", "willow", "stone", "gleam", "meridian", "bossa", "tempo", "beacon", "delta", "cinder", "noeul",
				"brise", "calandria", "compas", "destello", "flitz", "halo", "harema", "hornero",
				"juni", "luciernaga", "nira", "nuri", "pearl", "shida", "sillage",
			}),
		},
	},
}

type agentVoiceConfiguration struct {
	OutputMode string        `json:"outputMode"`
	LLM        agentVoiceLLM `json:"llm"`
}

type agentVoiceLLM struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Voice    string `json:"voice"`
}

type agentRuntimeConfiguration struct {
	agentVoiceConfiguration
	Language  string                       `json:"language"`
	Knowledge *agentKnowledgeConfiguration `json:"knowledge"`
}

type agentKnowledgeConfiguration struct {
	Enabled *bool `json:"enabled"`
	TopK    int64 `json:"topK"`
}

func agentConfigurationSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:           true,
		DeprecationMessage: "configuration은 다음 메이저 버전에서 제거됩니다. 엔진 블록(openai_realtime, openai_live 등)과 language, knowledge를 사용하세요.",
		Description:        "모델 내장 음성, 기본 언어와 지식 검색 설정입니다. 생략한 설정은 현재 값을 유지합니다. 엔진 블록으로 대체되었습니다.",
		Attributes: map[string]schema.Attribute{
			"output_mode": schema.StringAttribute{
				Optional:    true,
				Description: "GPT Realtime은 realtime_voice, GPT‑Live는 live를 지정합니다.",
			},
			"llm": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "음성 모델의 제공자, 모델 및 내장 음성입니다.",
				Attributes: map[string]schema.Attribute{
					"provider": schema.StringAttribute{Optional: true, Computed: true, Description: "생략하면 실행 모드에 따라 openai-realtime 또는 openai-live가 적용됩니다."},
					"model":    schema.StringAttribute{Required: true, Description: "음성 모델 ID입니다."},
					"voice":    schema.StringAttribute{Required: true, Description: "모델의 내장 음성 ID입니다."},
				},
			},
			"language": schema.StringAttribute{
				Optional: true, Description: "에이전트의 기본 언어 코드입니다. 예: ko, en.",
			},
			"knowledge": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "통화 중 등록한 지식 문서의 검색 설정입니다.",
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{Optional: true, Description: "통화 중 등록한 지식 문서를 검색합니다."},
					"top_k":   schema.Int64Attribute{Optional: true, Description: "검색할 문서 조각 수입니다. 1~10이며 API 기본값은 5입니다."},
				},
			},
		},
	}
}

func planAgentConfiguration(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	p := path.Root("configuration")
	var planned types.Object
	resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, p, &planned)...)
	if resp.Diagnostics.HasError() || planned.IsNull() || planned.IsUnknown() {
		return
	}
	llm := planned.Attributes()["llm"].(types.Object)
	if llm.IsNull() || llm.IsUnknown() {
		return
	}
	providerPath := p.AtName("llm").AtName("provider")
	var configuredProvider types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, providerPath, &configuredProvider)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if configuredProvider.IsNull() {
		mode := planned.Attributes()["output_mode"].(types.String)
		provider := types.StringUnknown()
		if selected, supported := agentVoiceModes[mode.ValueString()]; supported {
			provider = types.StringValue(selected.provider)
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, providerPath, provider)...)
	}
}

func validateAgentConfiguration(value types.Object, diags *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	p := path.Root("configuration")
	fields := value.Attributes()
	mode := fields["output_mode"].(types.String)
	llm := fields["llm"].(types.Object)
	language := fields["language"].(types.String)
	knowledge := fields["knowledge"].(types.Object)
	if !language.IsNull() && !language.IsUnknown() && strings.TrimSpace(language.ValueString()) == "" {
		diags.AddAttributeError(p.AtName("language"), "에이전트 언어가 비어 있습니다.", "ko 또는 en과 같은 언어 코드를 입력하세요.")
	}
	if !knowledge.IsNull() && !knowledge.IsUnknown() {
		kp := p.AtName("knowledge")
		enabled, topK := agentKnowledgeOptions(knowledge)
		if enabled.IsNull() && topK.IsNull() {
			diags.AddAttributeError(kp, "지식 검색 설정이 비어 있습니다.", "enabled 또는 top_k를 입력하세요.")
		}
		if !topK.IsNull() && !topK.IsUnknown() && (topK.ValueInt64() < 1 || topK.ValueInt64() > 10) {
			diags.AddAttributeError(kp.AtName("top_k"), "검색할 문서 조각 수가 올바르지 않습니다.", "1~10 사이의 정수를 입력하세요.")
		}
	}
	if mode.IsNull() && llm.IsNull() {
		if knowledge.IsNull() && language.IsNull() {
			diags.AddAttributeError(p, "에이전트 실행 설정이 비어 있습니다.", "output_mode와 llm을 함께 지정하거나 language 또는 knowledge를 지정하세요.")
		}
		return
	}
	if mode.IsNull() || llm.IsNull() {
		diags.AddAttributeError(p, "음성 설정을 모두 지정하세요.", "output_mode와 llm을 함께 입력하세요.")
		return
	}
	if mode.IsUnknown() {
		return
	}
	selected, supported := agentVoiceModes[mode.ValueString()]
	if !supported {
		diags.AddAttributeError(p.AtName("output_mode"), "에이전트 실행 모드가 올바르지 않습니다.", "realtime_voice 또는 live를 입력하세요.")
		return
	}
	if llm.IsUnknown() {
		return
	}
	p = p.AtName("llm")
	llmFields := llm.Attributes()
	provider := llmFields["provider"].(types.String)
	if !provider.IsNull() && !provider.IsUnknown() && provider.ValueString() != selected.provider {
		diags.AddAttributeError(p.AtName("provider"), "실행 모드와 모델 제공자가 일치하지 않습니다.", selected.provider+"를 입력하세요.")
	}
	model := llmFields["model"].(types.String)
	if model.IsUnknown() {
		return
	}
	voices, supported := selected.modelVoices[model.ValueString()]
	if !supported {
		models := strings.Join(slices.Sorted(maps.Keys(selected.modelVoices)), ", ")
		diags.AddAttributeError(p.AtName("model"), "실행 모드에서 지원하지 않는 모델입니다.", fmt.Sprintf("%q에서 지원하는 모델은 %s입니다.", mode.ValueString(), models))
		return
	}
	voice := llmFields["voice"].(types.String)
	if !voice.IsUnknown() && !slices.Contains(voices, voice.ValueString()) {
		diags.AddAttributeError(p.AtName("voice"), "모델에서 지원하지 않는 음성입니다.", fmt.Sprintf("%q 모델에서 %q를 사용할 수 없습니다. 지원하는 음성 ID는 koreaaitel_agent 문서의 ‘내장 음성 ID’에서 확인하세요.", model.ValueString(), voice.ValueString()))
	}
}

func parseAgentVoiceConfiguration(value types.Object) agentVoiceConfiguration {
	if value.IsNull() || value.IsUnknown() {
		return agentVoiceConfiguration{}
	}
	fields := value.Attributes()
	llm := fields["llm"].(types.Object)
	if llm.IsNull() || llm.IsUnknown() {
		return agentVoiceConfiguration{}
	}
	llmFields := llm.Attributes()
	return agentVoiceConfiguration{
		OutputMode: fields["output_mode"].(types.String).ValueString(),
		LLM: agentVoiceLLM{
			Provider: llmFields["provider"].(types.String).ValueString(),
			Model:    llmFields["model"].(types.String).ValueString(),
			Voice:    llmFields["voice"].(types.String).ValueString(),
		},
	}
}

func (c agentVoiceConfiguration) valid() bool {
	selected, ok := agentVoiceModes[c.OutputMode]
	return ok && c.LLM.Provider == selected.provider && strings.TrimSpace(c.LLM.Model) != "" && strings.TrimSpace(c.LLM.Voice) != ""
}

func agentKnowledgeOptions(knowledge types.Object) (types.Bool, types.Int64) {
	if knowledge.IsNull() {
		return types.BoolNull(), types.Int64Null()
	}
	if knowledge.IsUnknown() {
		return types.BoolUnknown(), types.Int64Unknown()
	}
	fields := knowledge.Attributes()
	return fields["enabled"].(types.Bool), fields["top_k"].(types.Int64)
}

func (c agentRuntimeConfiguration) stateValue(managed types.Object) types.Object {
	fields := managed.Attributes()
	if !fields["llm"].IsNull() {
		fields["output_mode"] = types.StringNull()
		fields["llm"] = types.ObjectNull(agentLLMTypes)
		if c.valid() {
			fields["output_mode"] = types.StringValue(c.OutputMode)
			fields["llm"] = types.ObjectValueMust(agentLLMTypes, map[string]attr.Value{
				"provider": types.StringValue(c.LLM.Provider),
				"model":    types.StringValue(c.LLM.Model),
				"voice":    types.StringValue(c.LLM.Voice),
			})
		}
	}
	if !fields["language"].IsNull() {
		fields["language"] = types.StringNull()
		if c.Language != "" {
			fields["language"] = types.StringValue(c.Language)
		}
	}
	knowledge := fields["knowledge"].(types.Object)
	if !knowledge.IsNull() {
		enabled, topK := agentKnowledgeOptions(knowledge)
		fields["knowledge"] = types.ObjectNull(agentKnowledgeTypes)
		if c.Knowledge != nil {
			if !enabled.IsNull() {
				enabled = types.BoolPointerValue(c.Knowledge.Enabled)
			}
			if !topK.IsNull() {
				topK = types.Int64Value(c.Knowledge.TopK)
			}
			fields["knowledge"] = types.ObjectValueMust(agentKnowledgeTypes, map[string]attr.Value{
				"enabled": enabled,
				"top_k":   topK,
			})
		}
	}
	if fields["llm"].IsNull() && fields["language"].IsNull() && fields["knowledge"].IsNull() {
		return types.ObjectNull(agentConfigurationTypes)
	}
	return types.ObjectValueMust(agentConfigurationTypes, fields)
}

func setAgentConfiguration(value types.Object, current *agentRecord, changes *agentSettings) error {
	if value.IsNull() {
		return nil
	}
	if value.IsUnknown() {
		return errors.New("에이전트 실행 설정 값을 확인하세요.")
	}
	fields := value.Attributes()
	language := fields["language"].(types.String)
	enabled, topK := agentKnowledgeOptions(fields["knowledge"].(types.Object))
	if language.IsUnknown() || enabled.IsUnknown() || topK.IsUnknown() {
		return errors.New("언어와 지식 검색 설정 값을 확인하세요.")
	}
	voice := parseAgentVoiceConfiguration(value)
	if !fields["llm"].IsNull() && !voice.valid() {
		return errors.New("실행 모드, 제공자, 모델 및 내장 음성을 확인하세요.")
	}
	if current == nil && !voice.valid() {
		// With no managed voice, use the API's default voice and configure the agent after creation.
		return nil
	}
	var previous json.RawMessage
	var previousSettings agentRuntimeConfiguration
	if current != nil {
		previous = current.Configuration
		previousSettings = current.settings
		if previousSettings.OutputMode == "" || previousSettings.LLM.Provider == "" {
			return errors.New("API 응답에서 현재 실행 설정을 확인하지 못했습니다.")
		}
	}
	voiceChanged := voice.valid() && voice != previousSettings.agentVoiceConfiguration
	languageChanged := !language.IsNull() && language.ValueString() != previousSettings.Language
	currentKnowledge := previousSettings.Knowledge
	knowledgeChanged := (!enabled.IsNull() || !topK.IsNull()) && (currentKnowledge == nil ||
		!matchesBoolOption(enabled.ValueBoolPointer(), currentKnowledge.Enabled) ||
		(!topK.IsNull() && topK.ValueInt64() != currentKnowledge.TopK))
	if !voiceChanged && !languageChanged && !knowledgeChanged {
		return nil
	}

	payload := previous
	if voiceChanged {
		sameMode := voice.OutputMode == previousSettings.OutputMode && voice.LLM.Provider == previousSettings.LLM.Provider
		var err error
		payload, err = voice.payload(previous, sameMode)
		if err != nil {
			return err
		}
	}
	if languageChanged || knowledgeChanged {
		configuration, err := editableAgentConfiguration(payload)
		if err != nil {
			return err
		}
		if languageChanged {
			configuration["language"], err = json.Marshal(language.ValueString())
			if err != nil {
				return err
			}
		}
		if knowledgeChanged {
			disabled := false
			knowledge := agentKnowledgeConfiguration{Enabled: &disabled, TopK: 5}
			if currentKnowledge != nil {
				knowledge = *currentKnowledge
			}
			if !enabled.IsNull() {
				knowledge.Enabled = enabled.ValueBoolPointer()
			}
			if !topK.IsNull() {
				knowledge.TopK = topK.ValueInt64()
			}
			configuration["knowledge"], err = json.Marshal(knowledge)
			if err != nil {
				return err
			}
		}
		payload, err = json.Marshal(configuration)
		if err != nil {
			return err
		}
	}
	changes.Configuration = &payload
	return nil
}

func editableAgentConfiguration(payload json.RawMessage) (map[string]json.RawMessage, error) {
	var configuration map[string]json.RawMessage
	if err := json.Unmarshal(payload, &configuration); err != nil {
		return nil, err
	}
	if configuration == nil {
		return nil, errors.New("API 응답에서 현재 실행 설정을 확인하지 못했습니다.")
	}
	// Unused slots are returned as null and must be omitted in a replacement request.
	for key, value := range configuration {
		if string(value) == "null" {
			delete(configuration, key)
		}
	}
	return configuration, nil
}

func (c agentVoiceConfiguration) payload(previous json.RawMessage, sameMode bool) (json.RawMessage, error) {
	if previous == nil {
		return json.Marshal(c)
	}
	configuration, err := editableAgentConfiguration(previous)
	if err != nil {
		return nil, err
	}
	if !sameMode {
		return json.Marshal(struct {
			agentVoiceConfiguration
			Language  json.RawMessage `json:"language,omitempty"`
			Knowledge json.RawMessage `json:"knowledge,omitempty"`
		}{c, configuration["language"], configuration["knowledge"]})
	}
	var llm map[string]json.RawMessage
	if err := json.Unmarshal(configuration["llm"], &llm); err != nil {
		return nil, err
	}
	model, err := json.Marshal(c.LLM.Model)
	if err != nil {
		return nil, err
	}
	voice, err := json.Marshal(c.LLM.Voice)
	if err != nil {
		return nil, err
	}
	llm["model"] = model
	llm["voice"] = voice
	payload, err := json.Marshal(llm)
	if err != nil {
		return nil, err
	}
	configuration["llm"] = payload
	return json.Marshal(configuration)
}
