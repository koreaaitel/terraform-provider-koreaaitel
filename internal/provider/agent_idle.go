package provider

import (
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var agentIdleTypes = map[string]attr.Type{
	"enabled":    types.BoolType,
	"timeout":    types.Float64Type,
	"prompt":     types.StringType,
	"max_nudges": types.Int64Type,
}

type agentIdleSettings struct {
	Enabled   *bool    `json:"enabled,omitempty"`
	Timeout   *float64 `json:"timeout,omitempty"`
	Prompt    *string  `json:"prompt,omitempty"`
	MaxNudges *int64   `json:"maxNudges,omitempty"`
}

func agentIdleSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: "통화 중 무응답 처리 설정입니다. 생략한 값은 현재 설정을 유지합니다.",
		Attributes: map[string]schema.Attribute{
			"enabled":    schema.BoolAttribute{Optional: true, Description: "무응답 처리를 사용합니다."},
			"timeout":    schema.Float64Attribute{Optional: true, Description: "양쪽이 조용해진 뒤 기다리는 시간입니다. 3~120초입니다."},
			"prompt":     schema.StringAttribute{Optional: true, Description: "다시 물을 때 에이전트가 참고할 문구입니다. 최대 100자입니다."},
			"max_nudges": schema.Int64Attribute{Optional: true, Description: "다시 묻는 최대 횟수입니다. 0~5회입니다."},
		},
	}
}

func validateAgentIdle(value types.Object, diags *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	parentPath := path.Root("idle")
	fields := value.Attributes()
	enabled := fields["enabled"].(types.Bool)
	timeout := fields["timeout"].(types.Float64)
	prompt := fields["prompt"].(types.String)
	maxNudges := fields["max_nudges"].(types.Int64)
	if enabled.IsNull() && timeout.IsNull() && prompt.IsNull() && maxNudges.IsNull() {
		diags.AddAttributeError(parentPath, "무응답 처리 설정이 비어 있습니다.", "enabled, timeout, prompt, max_nudges 중 하나 이상을 지정하세요.")
	}
	if !timeout.IsNull() && !timeout.IsUnknown() && (timeout.ValueFloat64() < 3 || timeout.ValueFloat64() > 120) {
		diags.AddAttributeError(parentPath.AtName("timeout"), "무응답 대기 시간이 올바르지 않습니다.", "3~120초를 입력하세요.")
	}
	if !prompt.IsNull() && !prompt.IsUnknown() && len(utf16.Encode([]rune(prompt.ValueString()))) > 100 {
		diags.AddAttributeError(parentPath.AtName("prompt"), "무응답 안내 문구가 너무 깁니다.", "100자 이내로 입력하세요.")
	}
	if !maxNudges.IsNull() && !maxNudges.IsUnknown() && (maxNudges.ValueInt64() < 0 || maxNudges.ValueInt64() > 5) {
		diags.AddAttributeError(parentPath.AtName("max_nudges"), "최대 되묻기 횟수가 올바르지 않습니다.", "0~5 사이의 정수를 입력하세요.")
	}
}

func idleSettingsFromConfig(value types.Object) *agentIdleSettings {
	fields := value.Attributes()
	return &agentIdleSettings{
		Enabled:   fields["enabled"].(types.Bool).ValueBoolPointer(),
		Timeout:   fields["timeout"].(types.Float64).ValueFloat64Pointer(),
		Prompt:    fields["prompt"].(types.String).ValueStringPointer(),
		MaxNudges: fields["max_nudges"].(types.Int64).ValueInt64Pointer(),
	}
}

func (r agentIdleSettings) stateValue(managed types.Object) types.Object {
	fields := managed.Attributes()
	if !fields["enabled"].IsNull() {
		fields["enabled"] = types.BoolPointerValue(r.Enabled)
	}
	if !fields["timeout"].IsNull() {
		fields["timeout"] = types.Float64PointerValue(r.Timeout)
	}
	if !fields["prompt"].IsNull() {
		fields["prompt"] = types.StringPointerValue(r.Prompt)
	}
	if !fields["max_nudges"].IsNull() {
		fields["max_nudges"] = types.Int64PointerValue(r.MaxNudges)
	}
	return types.ObjectValueMust(agentIdleTypes, fields)
}

func (r agentIdleSettings) matches(saved *agentIdleSettings) bool {
	return saved != nil &&
		matchesBoolOption(r.Enabled, saved.Enabled) &&
		(r.Timeout == nil || saved.Timeout != nil && *r.Timeout == *saved.Timeout) &&
		(r.Prompt == nil || saved.Prompt != nil && *r.Prompt == *saved.Prompt) &&
		(r.MaxNudges == nil || saved.MaxNudges != nil && *r.MaxNudges == *saved.MaxNudges)
}
