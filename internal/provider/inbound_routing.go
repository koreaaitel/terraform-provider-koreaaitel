package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const inboundRoutingAttribute = "inbound_routing"
const inboundRoutingChoices = "AGENT, CALLFLOW, FORWARD, SIP, SOFTPHONE, WEBHOOK"

var inboundRoutingTypes = map[string]attr.Type{"type": types.StringType, "target": types.StringType}
var inboundRoutingFields = map[string]string{
	"agent": "agentId", "callflow": "callFlowId", "forward": "forwardTo",
	"sip": "sipEndpointId", "softphone": "sipCredentialId", "webhook": "webhookUrl",
}
var domesticForwardNumber = regexp.MustCompile(`^(0(10[0-9]{8}|50[0-9]{7,9}|[2-7][0-9]{7,9})|1[5-9][0-9]{6})$`)

type inboundRoute struct {
	mode   string
	target string
}

func inboundRoutingSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Computed:    true,
		Description: "인바운드 착신 방식과 대상입니다. 생략하면 서비스의 현재 설정을 유지합니다.",
		Attributes: map[string]schema.Attribute{
			"type":   schema.StringAttribute{Required: true, Description: "착신 방식입니다. " + inboundRoutingChoices + " 중 하나를 선택하세요."},
			"target": schema.StringAttribute{Required: true, Description: "착신 방식에 해당하는 ID, 전화번호 또는 웹훅 URL입니다."},
		},
	}
}

func (r inboundRoute) value() types.Object {
	if r.mode == "" || r.target == "" {
		return types.ObjectNull(inboundRoutingTypes)
	}
	return types.ObjectValueMust(inboundRoutingTypes, map[string]attr.Value{
		"type": types.StringValue(strings.ToUpper(r.mode)), "target": types.StringValue(r.target),
	})
}

func parseInboundRoute(value types.Object) inboundRoute {
	if value.IsNull() || value.IsUnknown() {
		return inboundRoute{}
	}
	fields := value.Attributes()
	return inboundRoute{
		mode:   strings.ToLower(fields["type"].(types.String).ValueString()),
		target: fields["target"].(types.String).ValueString(),
	}
}

func validateInboundRouting(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse, numberType types.String) {
	p := path.Root(inboundRoutingAttribute)
	var route types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, p, &route)...)
	if resp.Diagnostics.HasError() || route.IsNull() || route.IsUnknown() {
		return
	}
	fields := route.Attributes()
	mode, target := fields["type"].(types.String), fields["target"].(types.String)
	if mode.IsUnknown() {
		return
	}
	apiMode := strings.ToLower(mode.ValueString())
	if _, supported := inboundRoutingFields[apiMode]; !supported || mode.ValueString() != strings.ToUpper(apiMode) {
		resp.Diagnostics.AddAttributeError(p.AtName("type"), "착신 방식이 올바르지 않습니다.", inboundRoutingChoices+" 중 하나를 입력하세요.")
		return
	}
	kind := phoneNumberType(numberType.ValueString())
	if (kind == representativeNumber || kind == safetyNumber) && apiMode != "forward" {
		resp.Diagnostics.AddAttributeError(p.AtName("type"), "이 번호 유형은 FORWARD 착신을 사용합니다.", "전환할 전화번호를 target에 입력하세요.")
	}
	if target.IsUnknown() {
		return
	}
	if target.IsNull() {
		resp.Diagnostics.AddAttributeError(p.AtName("target"), "착신 대상을 확인할 수 없습니다.", "착신 대상이 생성되었는지 확인한 뒤 다시 적용하세요.")
		return
	}
	value := target.ValueString()
	if value == "" || value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(p.AtName("target"), "착신 대상이 올바르지 않습니다.", "공백 없이 착신 대상을 입력하세요.")
		return
	}
	switch apiMode {
	case "forward":
		if !domesticForwardNumber.MatchString(value) {
			resp.Diagnostics.AddAttributeError(p.AtName("target"), "착신 번호 형식이 올바르지 않습니다.", "하이픈을 제외한 국내 전화번호를 입력하세요.")
		}
	case "webhook":
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			resp.Diagnostics.AddAttributeError(p.AtName("target"), "착신 웹훅 URL이 올바르지 않습니다.", "http 또는 https URL을 입력하세요.")
		}
	}
}

func (n phoneNumber) inboundRoute() inboundRoute {
	var target string
	switch n.RoutingType {
	case "agent":
		target = n.AgentID
	case "callflow":
		target = n.CallFlowID
	case "forward":
		// 다중 착신은 단일 대상 구성으로 표현할 수 없다.
		if len(n.ForwardTargets) <= 1 {
			target = n.ForwardTo
		}
	case "sip":
		target = n.SIPEndpointID
	case "softphone":
		target = n.SIPCredentialID
	case "webhook":
		target = n.WebhookURL
	}
	return inboundRoute{mode: n.RoutingType, target: target}
}

type safetyForwarding struct {
	Number         string   `json:"number"`
	ForwardMode    string   `json:"forwardMode"`
	ForwardTargets []string `json:"forwardTargets"`
}

func (n safetyForwarding) inboundRoute() inboundRoute {
	if n.ForwardMode == "platform" && len(n.ForwardTargets) == 1 {
		return inboundRoute{mode: "forward", target: n.ForwardTargets[0]}
	}
	return inboundRoute{}
}

func (c *client) readInboundRouting(ctx context.Context, kind phoneNumberType, number phoneNumber) (inboundRoute, error) {
	if kind != safetyNumber || number.RoutingType != "forward" {
		return number.inboundRoute(), nil
	}
	var result safetyForwarding
	err := c.apiRequest(ctx, http.MethodGet, "/safety-numbers/"+url.PathEscape(number.Number), nil, &result)
	if err != nil {
		return inboundRoute{}, err
	}
	if result.Number != number.Number {
		return inboundRoute{}, errors.New("API 응답의 번호가 조회한 050 번호와 다릅니다.")
	}
	return result.inboundRoute(), nil
}

func (c *client) updateInboundRouting(ctx context.Context, kind phoneNumberType, number string, route inboundRoute) error {
	endpoint := "/numbers/" + url.PathEscape(number)
	var result phoneNumber
	var safety safetyForwarding
	var response any = &result
	payload := make(map[string]string, 2)
	if kind == safetyNumber {
		if route.mode != "forward" {
			return errors.New("050 안심번호는 FORWARD 착신을 사용합니다.")
		}
		endpoint = "/safety-numbers/" + url.PathEscape(number) + "/forwarding"
		payload["forwardMode"] = "platform"
		payload["forwardTo"] = route.target
		response = &safety
	} else {
		field, supported := inboundRoutingFields[route.mode]
		if !supported || route.target == "" {
			return errors.New("착신 방식과 대상이 필요합니다.")
		}
		payload["routingType"] = route.mode
		payload[field] = route.target
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := c.apiRequest(ctx, http.MethodPut, endpoint, bytes.NewReader(body), response); err != nil {
		return err
	}
	savedNumber, savedRoute := result.Number, result.inboundRoute()
	if kind == safetyNumber {
		savedNumber, savedRoute = safety.Number, safety.inboundRoute()
	}
	if savedNumber != number || savedRoute != route {
		return errors.New("API 응답에서 요청한 번호의 착신 설정을 확인하지 못했습니다.")
	}
	return nil
}

func (r *phoneNumberResource) finishRouting(ctx context.Context, state *phoneNumberModel, record phoneNumber, diagnostics *diag.Diagnostics) {
	if state.Routing.IsNull() || state.Routing.IsUnknown() {
		state.Routing = record.inboundRoute().value()
		return
	}
	configured := parseInboundRoute(state.Routing)
	if err := r.client.updateInboundRouting(ctx, phoneNumberType(state.Type.ValueString()), record.Number, configured); err != nil {
		diagnostics.AddWarning("인바운드 착신 설정을 확인하지 못했습니다.", "번호는 발급됐습니다. 다음 terraform apply에서 착신을 다시 확인하세요.\n\n"+err.Error())
	}
}
