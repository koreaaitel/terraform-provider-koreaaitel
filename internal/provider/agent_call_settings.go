package provider

import (
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type agentCallSettings struct {
	MaxDurationSeconds  *agentMaxDuration `json:"maxDurationSeconds,omitempty"`
	BeginMessageDelayMs *int64            `json:"beginMessageDelayMs,omitempty"`
	OutboundPrewarm     *bool             `json:"outboundPrewarm,omitempty"`
}

// A configured zero clears the API limit. An omitted Terraform value leaves the field out of the request.
type agentMaxDuration int64

func (d agentMaxDuration) MarshalJSON() ([]byte, error) {
	if d == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(int64(d))
}

func (m agentModel) validateCallSettings(diags *diag.Diagnostics) {
	if value := m.MaxDurationSeconds; !value.IsNull() && !value.IsUnknown() {
		seconds := value.ValueInt64()
		if seconds != 0 && (seconds < 10 || seconds > 7200) {
			diags.AddAttributeError(path.Root("max_duration_seconds"), "최대 통화 시간이 올바르지 않습니다.", "제한 해제는 0, 시간 제한은 10~7,200초를 입력하세요.")
		}
	}
	if value := m.BeginMessageDelayMs; !value.IsNull() && !value.IsUnknown() {
		milliseconds := value.ValueInt64()
		if milliseconds < 0 || milliseconds > 5000 {
			diags.AddAttributeError(path.Root("begin_message_delay_ms"), "첫 인사 대기 시간이 올바르지 않습니다.", "0~5,000밀리초를 입력하세요.")
		}
	}
}

func (m agentModel) changedCallSettings(previous agentModel) agentCallSettings {
	return agentCallSettings{
		MaxDurationSeconds:  (*agentMaxDuration)(changedAgentInt(m.MaxDurationSeconds, previous.MaxDurationSeconds)),
		BeginMessageDelayMs: changedAgentInt(m.BeginMessageDelayMs, previous.BeginMessageDelayMs),
		OutboundPrewarm:     changedBool(m.OutboundPrewarm, previous.OutboundPrewarm),
	}
}

func changedAgentInt(planned, current types.Int64) *int64 {
	if planned.IsUnknown() || planned.Equal(current) {
		return nil
	}
	return planned.ValueInt64Pointer()
}

func (m *agentModel) readCallSettings(saved agentCallSettings) {
	if !m.MaxDurationSeconds.IsNull() {
		m.MaxDurationSeconds = types.Int64Value(saved.maxDuration())
	}
	if !m.BeginMessageDelayMs.IsNull() {
		m.BeginMessageDelayMs = types.Int64PointerValue(saved.BeginMessageDelayMs)
	}
	if !m.OutboundPrewarm.IsNull() {
		m.OutboundPrewarm = types.BoolPointerValue(saved.OutboundPrewarm)
	}
}

func (s agentCallSettings) maxDuration() int64 {
	if s.MaxDurationSeconds == nil {
		return 0
	}
	return int64(*s.MaxDurationSeconds)
}

func (s agentCallSettings) matches(saved agentCallSettings) bool {
	return (s.MaxDurationSeconds == nil || s.maxDuration() == saved.maxDuration()) &&
		(s.BeginMessageDelayMs == nil || saved.BeginMessageDelayMs != nil && *s.BeginMessageDelayMs == *saved.BeginMessageDelayMs) &&
		matchesBoolOption(s.OutboundPrewarm, saved.OutboundPrewarm)
}
