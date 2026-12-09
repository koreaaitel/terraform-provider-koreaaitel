package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var transferTargetType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"label": types.StringType, "number": types.StringType,
}}
var transferFailureType = types.ObjectType{AttrTypes: map[string]attr.Type{"action": types.StringType}}
var agentTransferTypes = map[string]attr.Type{
	"enabled": types.BoolType, "targets": types.ListType{ElemType: transferTargetType},
	"timeout": types.Int64Type, "on_failure": transferFailureType,
}
var tollFreeTransferNumber = regexp.MustCompile(`^080[0-9]{7,8}$`)

type agentTransferTarget struct {
	Label          string          `json:"label"`
	Number         string          `json:"number"`
	WeeklySchedule json.RawMessage `json:"weeklySchedule,omitempty"`
}

type agentTransferRecord struct {
	Enabled     *bool                 `json:"enabled"`
	Targets     []agentTransferTarget `json:"targets"`
	Timeout     int64                 `json:"timeout"`
	CallerID    string                `json:"callerId"`
	HoldMedia   string                `json:"holdMedia"`
	Whisper     json.RawMessage       `json:"whisper"`
	ActiveFrom  *string               `json:"activeFrom"`
	ActiveUntil *string               `json:"activeUntil"`
	OnFailure   struct {
		Enabled bool   `json:"enabled"`
		Message string `json:"message"`
		Action  string `json:"action"`
	} `json:"onFailure"`
}

func agentTransferSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: "상담원 전환 설정입니다. 생략하면 현재 설정을 유지합니다.",
		Attributes: map[string]schema.Attribute{
			"enabled": schema.BoolAttribute{Required: true, Description: "상담원 전환을 사용합니다."},
			"targets": schema.ListNestedAttribute{
				Optional:    true,
				Description: "전환 대상입니다. 활성화하려면 1~5개를 지정합니다.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"label":  schema.StringAttribute{Required: true, Description: "에이전트가 대상을 고를 때 사용하는 이름입니다. 최대 20자입니다."},
					"number": schema.StringAttribute{Required: true, Description: "전환할 국내 전화번호입니다."},
				}},
			},
			"timeout": schema.Int64Attribute{Optional: true, Description: "상담원 응답 대기 시간입니다. 초 단위로 10~60을 지정합니다."},
			"on_failure": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "상담원에게 연결되지 않았을 때의 설정입니다.",
				Attributes: map[string]schema.Attribute{
					"action": schema.StringAttribute{Required: true, Description: "return은 AI가 이어받고 hangup은 통화를 종료합니다."},
				},
			},
		},
	}
}

func validateAgentTransfer(value types.Object, diags *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	p := path.Root("transfer")
	fields := value.Attributes()
	enabled := fields["enabled"].(types.Bool)
	list := fields["targets"].(types.List)
	validateTransferTargets(p.AtName("targets"), enabled, list, diags)
	timeout := fields["timeout"].(types.Int64)
	if !timeout.IsUnknown() && !timeout.IsNull() && (timeout.ValueInt64() < 10 || timeout.ValueInt64() > 60) {
		diags.AddAttributeError(p.AtName("timeout"), "응답 대기 시간이 올바르지 않습니다.", "10~60초를 입력하세요.")
	}
	failure := fields["on_failure"].(types.Object)
	if !failure.IsNull() && !failure.IsUnknown() {
		action := failure.Attributes()["action"].(types.String)
		if !action.IsUnknown() && action.ValueString() != "return" && action.ValueString() != "hangup" {
			diags.AddAttributeError(p.AtName("on_failure").AtName("action"), "전환 실패 동작이 올바르지 않습니다.", "return 또는 hangup을 입력하세요.")
		}
	}
}

func validateTransferTargets(p path.Path, enabled types.Bool, list types.List, diags *diag.Diagnostics) {
	if list.IsUnknown() {
		return
	}
	items := list.Elements()
	if len(items) > 5 || (enabled.ValueBool() && len(items) == 0) {
		diags.AddAttributeError(p, "전환 대상 수가 올바르지 않습니다.", "전환을 켜려면 대상을 1~5개 입력하세요.")
		return
	}
	seen := make(map[string]bool, len(items))
	for i, item := range items {
		target := item.(types.Object)
		if target.IsUnknown() {
			continue
		}
		if target.IsNull() {
			diags.AddAttributeError(p.AtListIndex(i), "전환 대상이 비어 있습니다.", "이름과 국내 전화번호를 입력하세요.")
			continue
		}
		fields := target.Attributes()
		label := fields["label"].(types.String)
		if !label.IsUnknown() {
			name := trimAPIWhitespace(label.ValueString())
			if name == "" || len(utf16.Encode([]rune(name))) > 20 || seen[name] {
				diags.AddAttributeError(p.AtListIndex(i).AtName("label"), "전환 대상 이름이 올바르지 않습니다.", "중복되지 않는 1~20자 이름을 입력하세요.")
			}
			seen[name] = true
		}
		number := fields["number"].(types.String)
		if !number.IsUnknown() && (trimAPIWhitespace(number.ValueString()) == "" || (enabled.ValueBool() && normalizeTransferNumber(number.ValueString()) == "")) {
			diags.AddAttributeError(p.AtListIndex(i).AtName("number"), "전환 대상 번호가 올바르지 않습니다.", "전환 가능한 국내 전화번호를 입력하세요.")
		}
	}
}

// The API accepts domestic and +82 formats and returns domestic digits when enabled.
func normalizeTransferNumber(number string) string {
	if len(utf16.Encode([]rune(number))) > 20 {
		return ""
	}
	digits := strings.Map(func(ch rune) rune {
		if strings.ContainsRune("-().", ch) || trimAPIWhitespace(string(ch)) == "" {
			return -1
		}
		return ch
	}, number)
	if international, ok := strings.CutPrefix(digits, "+82"); ok {
		digits = "0" + international
	}
	if strings.HasPrefix(digits, "060") || (!domesticForwardNumber.MatchString(digits) && !tollFreeTransferNumber.MatchString(digits)) {
		return ""
	}
	return digits
}

func (c *client) requestAgentTransfer(ctx context.Context, method, id string, value *agentTransferRecord) (agentTransferRecord, error) {
	var result agentTransferRecord
	endpoint := agentPath(id) + "/transfer"
	var body io.Reader
	if value != nil {
		payload, err := json.Marshal(value)
		if err != nil {
			return result, err
		}
		body = bytes.NewReader(payload)
	}
	if err := c.apiRequest(ctx, method, endpoint, body, &result); err != nil {
		return result, err
	}
	if result.Enabled == nil || result.Targets == nil || result.Timeout == 0 || result.CallerID == "" ||
		result.HoldMedia == "" || len(result.Whisper) == 0 || result.OnFailure.Action == "" {
		return result, errors.New("API 응답에서 현재 전환 설정을 확인하지 못했습니다.")
	}
	return result, nil
}

func (c *client) applyAgentTransfer(ctx context.Context, id string, value types.Object) error {
	encoded, err := value.ToTerraformValue(ctx)
	if err != nil || !encoded.IsFullyKnown() {
		return errors.New("상담원 전환 값이 정해졌는지 확인하세요.")
	}
	current, err := c.requestAgentTransfer(ctx, http.MethodGet, id, nil)
	if err != nil {
		return err
	}
	desired := current.withConfig(value)
	if reflect.DeepEqual(current, desired) {
		return nil
	}
	saved, err := c.requestAgentTransfer(ctx, http.MethodPut, id, &desired)
	if err != nil {
		return err
	}
	if !sameTransferConfig(saved, value) {
		return errors.New("API 응답의 상담원 전환 설정이 요청과 다릅니다.")
	}
	return nil
}

func (r agentTransferRecord) withConfig(value types.Object) agentTransferRecord {
	fields := value.Attributes()
	enabled := fields["enabled"].(types.Bool)
	r.Enabled = enabled.ValueBoolPointer()
	if timeout := fields["timeout"].(types.Int64); !timeout.IsNull() {
		r.Timeout = timeout.ValueInt64()
	}
	if failure := fields["on_failure"].(types.Object); !failure.IsNull() {
		r.OnFailure.Action = failure.Attributes()["action"].(types.String).ValueString()
	}
	if list := fields["targets"].(types.List); !list.IsNull() {
		priorSchedules := make(map[[2]string]json.RawMessage, len(r.Targets))
		for _, target := range r.Targets {
			priorSchedules[transferTargetKey(target)] = target.WeeklySchedule
		}
		r.Targets = make([]agentTransferTarget, 0, len(list.Elements()))
		for _, item := range list.Elements() {
			values := item.(types.Object).Attributes()
			target := agentTransferTarget{
				Label:  trimAPIWhitespace(values["label"].(types.String).ValueString()),
				Number: trimAPIWhitespace(values["number"].(types.String).ValueString()),
			}
			if enabled.ValueBool() {
				target.Number = normalizeTransferNumber(target.Number)
			}
			target.WeeklySchedule = priorSchedules[transferTargetKey(target)]
			r.Targets = append(r.Targets, target)
		}
	}
	return r
}

func transferTargetKey(target agentTransferTarget) [2]string {
	number := normalizeTransferNumber(target.Number)
	if number == "" {
		number = target.Number
	}
	return [2]string{target.Label, number}
}

func sameTransferConfig(saved agentTransferRecord, configured types.Object) bool {
	return configured.Equal(saved.stateValue(configured))
}

func (r agentTransferRecord) stateValue(managed types.Object) types.Object {
	fields := managed.Attributes()
	fields["enabled"] = types.BoolPointerValue(r.Enabled)
	if timeout := fields["timeout"].(types.Int64); !timeout.IsNull() {
		fields["timeout"] = types.Int64Value(r.Timeout)
	}
	if failure := fields["on_failure"].(types.Object); !failure.IsNull() {
		fields["on_failure"] = types.ObjectValueMust(transferFailureType.AttrTypes, map[string]attr.Value{
			"action": types.StringValue(r.OnFailure.Action),
		})
	}
	if targets := fields["targets"].(types.List); !targets.IsNull() {
		items := targets.Elements()
		remote := make([]attr.Value, 0, len(r.Targets))
		for i, target := range r.Targets {
			values := map[string]attr.Value{"label": types.StringValue(target.Label), "number": types.StringValue(target.Number)}
			if i < len(items) {
				configured := items[i].(types.Object).Attributes()
				label := configured["label"].(types.String).ValueString()
				number := configured["number"].(types.String).ValueString()
				if trimAPIWhitespace(label) == target.Label && ((trimAPIWhitespace(number) == target.Number) || (*r.Enabled && normalizeTransferNumber(number) == target.Number)) {
					values = configured
				}
			}
			remote = append(remote, types.ObjectValueMust(transferTargetType.AttrTypes, values))
		}
		fields["targets"] = types.ListValueMust(transferTargetType, remote)
	}
	return types.ObjectValueMust(agentTransferTypes, fields)
}
