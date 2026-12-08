package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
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

var agentConfigurationTypes = map[string]attr.Type{
	"output_mode": types.StringType,
	"llm":         types.ObjectType{AttrTypes: agentLLMTypes},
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

func agentConfigurationSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: "모델 내장 음성 실행 설정입니다. 생략하면 현재 설정을 유지합니다.",
		Attributes: map[string]schema.Attribute{
			"output_mode": schema.StringAttribute{
				Required:    true,
				Description: "GPT Realtime은 realtime_voice, GPT‑Live는 live를 지정합니다.",
			},
			"llm": schema.SingleNestedAttribute{
				Required:    true,
				Description: "음성 모델의 제공자, 모델 및 내장 음성입니다.",
				Attributes: map[string]schema.Attribute{
					"provider": schema.StringAttribute{Optional: true, Computed: true, Description: "생략하면 실행 모드에 따라 openai-realtime 또는 openai-live가 적용됩니다."},
					"model":    schema.StringAttribute{Required: true, Description: "음성 모델 ID입니다."},
					"voice":    schema.StringAttribute{Required: true, Description: "모델의 내장 음성 ID입니다."},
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
		resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, p, &planned)...)
	}
	if !resp.Diagnostics.HasError() {
		validateAgentConfiguration(planned, &resp.Diagnostics)
	}
}

func validateAgentConfiguration(value types.Object, diags *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	p := path.Root("configuration")
	fields := value.Attributes()
	mode := fields["output_mode"].(types.String)
	if mode.IsUnknown() {
		return
	}
	selected, supported := agentVoiceModes[mode.ValueString()]
	if !supported {
		diags.AddAttributeError(p.AtName("output_mode"), "에이전트 실행 모드가 올바르지 않습니다.", "realtime_voice 또는 live를 입력하세요.")
		return
	}
	llm := fields["llm"].(types.Object)
	if llm.IsNull() || llm.IsUnknown() {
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

func (c agentVoiceConfiguration) value() types.Object {
	if !c.valid() {
		return types.ObjectNull(agentConfigurationTypes)
	}
	return types.ObjectValueMust(agentConfigurationTypes, map[string]attr.Value{
		"output_mode": types.StringValue(c.OutputMode),
		"llm": types.ObjectValueMust(agentLLMTypes, map[string]attr.Value{
			"provider": types.StringValue(c.LLM.Provider),
			"model":    types.StringValue(c.LLM.Model),
			"voice":    types.StringValue(c.LLM.Voice),
		}),
	})
}

func (c *client) setAgentConfiguration(ctx context.Context, id string, value types.Object, changes *agentSettings) error {
	if value.IsNull() {
		return nil
	}
	desired := parseAgentVoiceConfiguration(value)
	if !desired.valid() {
		return errors.New("실행 모드, 제공자, 모델 및 내장 음성을 확인하세요.")
	}
	var previous json.RawMessage
	sameMode := false
	if id != "" {
		record, err := c.requestAgent(ctx, http.MethodGet, id, nil)
		if err != nil {
			return err
		}
		current := record.voiceConfiguration
		if current.OutputMode == "" || current.LLM.Provider == "" {
			return errors.New("API 응답에서 현재 실행 설정을 확인하지 못했습니다.")
		}
		if desired == current {
			return nil
		}
		previous = record.Configuration
		sameMode = desired.OutputMode == current.OutputMode && desired.LLM.Provider == current.LLM.Provider
	}
	payload, err := desired.payload(previous, sameMode)
	if err != nil {
		return err
	}
	changes.Configuration = &payload
	return nil
}

func (c agentVoiceConfiguration) payload(previous json.RawMessage, sameMode bool) (json.RawMessage, error) {
	if previous == nil {
		return json.Marshal(c)
	}
	// GET returns unused slots as null. PATCH accepts only slots configured for the selected mode.
	var configuration map[string]json.RawMessage
	if err := json.Unmarshal(previous, &configuration); err != nil {
		return nil, err
	}
	for key, value := range configuration {
		if string(value) == "null" {
			delete(configuration, key)
		}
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
