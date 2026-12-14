package provider

import (
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var agentLiveEventNames = []string{"transcript.final", "transcript.partial", "dtmf.received", "dtmf.sent"}
var agentLiveEventsTypes = map[string]attr.Type{"events": types.SetType{ElemType: types.StringType}}

type agentLiveEvents struct {
	Events []string `json:"events"`
}

func agentLiveEventsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: "통화 중 수집할 전사와 키패드 이벤트입니다. 생략하면 현재 설정을 유지합니다.",
		Attributes: map[string]schema.Attribute{
			"events": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "수집할 이벤트입니다. 빈 목록을 지정하면 수집을 중지합니다.",
			},
		},
	}
}

func agentLiveEventsFromConfig(config types.Object, diags *diag.Diagnostics) *agentLiveEvents {
	if config.IsNull() || config.IsUnknown() {
		return nil
	}
	events := config.Attributes()["events"].(types.Set)
	if events.IsNull() || events.IsUnknown() {
		return nil
	}
	result := &agentLiveEvents{Events: make([]string, 0, len(events.Elements()))}
	for _, value := range events.Elements() {
		event := value.(types.String)
		if event.IsUnknown() {
			return nil
		}
		if !slices.Contains(agentLiveEventNames, event.ValueString()) {
			diags.AddAttributeError(path.Root("live_events").AtName("events"), "지원하지 않는 통화 중 이벤트입니다.", strings.Join(agentLiveEventNames, ", ")+" 중에서 선택하세요.")
			return nil
		}
		result.Events = append(result.Events, event.ValueString())
	}
	return result
}

func (s agentLiveEvents) matches(saved *agentLiveEvents) bool {
	return saved != nil && slices.Equal(
		slices.Sorted(slices.Values(s.Events)), slices.Sorted(slices.Values(saved.Events)),
	)
}

func (s agentLiveEvents) stateValue() types.Object {
	elements := make([]attr.Value, 0, len(s.Events))
	for _, event := range s.Events {
		elements = append(elements, types.StringValue(event))
	}
	return types.ObjectValueMust(agentLiveEventsTypes, map[string]attr.Value{
		"events": types.SetValueMust(types.StringType, elements),
	})
}
