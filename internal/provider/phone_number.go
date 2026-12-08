package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var numberPattern = regexp.MustCompile(`^070[0-9]{8}$`)
var forbiddenFriendlyNameCharacters = regexp.MustCompile(`[\p{Cc}\p{Zl}\p{Zp}\x{202A}-\x{202E}\x{2066}-\x{2069}]`)

const pendingNumberState = "pending_phone_number"

const (
	recordingEnabledAttribute         = "recording_enabled"
	rejectCallerIDRestrictedAttribute = "reject_caller_id_restricted"
)

type phoneNumberType string

const (
	didNumber            phoneNumberType = "DID"
	representativeNumber phoneNumberType = "REPRESENTATIVE"
	safetyNumber         phoneNumberType = "SAFETY"
	tollFreeNumber       phoneNumberType = "TOLL_FREE"

	phoneNumberTypeHelp = "DID, REPRESENTATIVE, SAFETY 또는 TOLL_FREE를 입력하세요."
)

type phoneNumberKind struct {
	label     string
	pattern   *regexp.Regexp
	apiType   string
	issuePath string
}

var phoneNumberKinds = map[phoneNumberType]phoneNumberKind{
	didNumber:            {label: "070 번호", pattern: numberPattern, apiType: "did"},
	representativeNumber: {label: "대표번호", pattern: regexp.MustCompile(`^1[568][0-9]{6}$`), apiType: "representative", issuePath: "/representative-numbers"},
	safetyNumber:         {label: "050 안심번호", pattern: regexp.MustCompile(`^050[0-9]{8,9}$`), apiType: "safety050", issuePath: "/safety-numbers"},
	tollFreeNumber:       {label: "080 수신자부담 번호", pattern: regexp.MustCompile(`^080[0-9]{7,8}$`), apiType: "tollfree080", issuePath: "/toll-free-numbers"},
}

type phoneNumberResource struct {
	client *client
}

type phoneNumberModel struct {
	AccountID                types.String `tfsdk:"account_id"`
	Number                   types.String `tfsdk:"number"`
	FriendlyName             types.String `tfsdk:"friendly_name"`
	Type                     types.String `tfsdk:"type"`
	Routing                  types.Object `tfsdk:"inbound_routing"`
	RecordingEnabled         types.Bool   `tfsdk:"recording_enabled"`
	RejectCallerIDRestricted types.Bool   `tfsdk:"reject_caller_id_restricted"`
}

func (*phoneNumberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_phone_number"
}

func (numberType phoneNumberType) label() string {
	return phoneNumberKinds[numberType].label
}

func (numberType phoneNumberType) matches(number string) bool {
	kind, supported := phoneNumberKinds[numberType]
	return supported && kind.pattern.MatchString(number)
}

func (*phoneNumberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version:     3,
		Description: "070 번호, 대표번호, 050 안심번호, 080 수신자부담 번호 중 한 개를 발급합니다. 리소스를 삭제하면 번호를 반납합니다.",
		Attributes: map[string]schema.Attribute{
			inboundRoutingAttribute: inboundRoutingSchema(),
			"type": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString(string(didNumber)),
				Description:   "번호 유형입니다. 070은 DID, 대표번호는 REPRESENTATIVE, 050은 SAFETY, 080은 TOLL_FREE입니다. 기본값은 DID이며, 변경하면 번호가 교체됩니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"account_id": schema.StringAttribute{
				Computed: true, Description: "번호를 보유한 한국AI통신 계정 ID입니다.",
			},
			"number": schema.StringAttribute{
				Computed: true, Description: "배정된 번호입니다. 발급 확인 대기 중에는 값이 비어 있습니다.",
			},
			"friendly_name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "번호의 별칭입니다. 최대 50자입니다. 생략하면 기존 별칭을 유지하고, 빈 문자열을 지정하면 지웁니다.",
			},
			recordingEnabledAttribute: schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "이 번호의 통화 녹음 설정입니다. 생략하면 현재 값을 유지합니다. 계정에서 통화 녹음을 끄면 번호 설정과 관계없이 녹음하지 않습니다.",
			},
			rejectCallerIDRestrictedAttribute: schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "발신번호가 표시제한된 수신 통화를 거절합니다. 생략하면 현재 값을 유지합니다.",
			},
		},
	}
}

func (*phoneNumberResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	upgraders := make(map[int64]resource.StateUpgrader, 3)
	for _, version := range []int64{0, 1, 2} {
		prior := &schema.Schema{Attributes: map[string]schema.Attribute{
			"account_id":    schema.StringAttribute{Computed: true},
			"number":        schema.StringAttribute{Computed: true},
			"friendly_name": schema.StringAttribute{Optional: true, Computed: true},
		}}
		if version >= 1 {
			prior.Attributes["type"] = schema.StringAttribute{Optional: true, Computed: true}
		}
		if version == 2 {
			prior.Attributes[inboundRoutingAttribute] = inboundRoutingSchema()
		}
		upgraders[version] = resource.StateUpgrader{
			PriorSchema: prior,
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				model := phoneNumberModel{Type: types.StringValue(string(didNumber)), Routing: types.ObjectNull(inboundRoutingTypes)}
				resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("account_id"), &model.AccountID)...)
				resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("number"), &model.Number)...)
				resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("friendly_name"), &model.FriendlyName)...)
				if version >= 1 {
					resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("type"), &model.Type)...)
				}
				if version == 2 {
					resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(inboundRoutingAttribute), &model.Routing)...)
				}
				if !resp.Diagnostics.HasError() {
					resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
				}
			},
		}
	}
	return upgraders
}

func trimAPIWhitespace(value string) string {
	// 공개 API의 ECMAScript String.trim()과 같은 공백 범위를 사용한다.
	return strings.TrimFunc(value, func(ch rune) bool {
		return ch == '\uFEFF' || (ch != '\u0085' && unicode.IsSpace(ch))
	})
}

func (*phoneNumberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	typePath := path.Root("type")
	var numberType types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, typePath, &numberType)...)
	if !numberType.IsNull() && !numberType.IsUnknown() {
		if _, supported := phoneNumberKinds[phoneNumberType(numberType.ValueString())]; !supported {
			resp.Diagnostics.AddAttributeError(typePath, "번호 유형이 올바르지 않습니다.", phoneNumberTypeHelp)
		}
	}

	validateInboundRouting(ctx, req, resp, numberType)

	namePath := path.Root("friendly_name")
	var name types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, namePath, &name)...)
	if name.IsNull() || name.IsUnknown() {
		return
	}
	value := trimAPIWhitespace(name.ValueString())
	if utf8.RuneCountInString(value) > 50 || forbiddenFriendlyNameCharacters.MatchString(value) {
		resp.Diagnostics.AddAttributeError(namePath, "번호 별칭이 올바르지 않습니다.", "별칭은 줄바꿈이나 제어문자 없이 최대 50자로 입력하세요.")
	}
}

func (r *phoneNumberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	var ok bool
	r.client, ok = req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("프로바이더 설정 오류", "한국AI통신 API 클라이언트를 초기화할 수 없습니다.")
	}
}

func (r *phoneNumberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	state := phoneNumberModel{}
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.AccountID = types.StringValue(r.client.accountID)
	numberType := phoneNumberType(state.Type.ValueString())
	if _, supported := phoneNumberKinds[numberType]; !supported {
		resp.Diagnostics.AddError("번호 유형을 확인할 수 없습니다.", phoneNumberTypeHelp)
		return
	}
	var number phoneNumber
	var err error
	if numberType == didNumber {
		number, err = r.client.allocateNumber(ctx)
	} else {
		number, err = r.client.allocateAutomaticNumber(ctx, numberType)
	}
	var pending *unconfirmedIssue
	if errors.As(err, &pending) && !pending.VerifyOnly {
		number, err = r.client.retryNumber(ctx, pending.pendingIssue)
		var latest *unconfirmedIssue
		if errors.As(err, &latest) {
			pending = latest
		}
	}
	if err == nil {
		r.finishIssuing(ctx, &state, number, &resp.Diagnostics)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if pending == nil {
		resp.Diagnostics.AddError(numberType.label()+"를 발급하지 못했습니다.", err.Error())
		return
	}

	// 발급 확인 대기 상태를 저장해 다음 apply에서 추가 발급을 막는다.
	state.Number = types.StringNull()
	if state.Routing.IsUnknown() {
		state.Routing = types.ObjectNull(inboundRoutingTypes)
	}
	if state.FriendlyName.IsUnknown() {
		state.FriendlyName = types.StringNull()
	}
	if state.RecordingEnabled.IsUnknown() {
		state.RecordingEnabled = types.BoolNull()
	}
	if state.RejectCallerIDRestricted.IsUnknown() {
		state.RejectCallerIDRestricted = types.BoolNull()
	}
	encoded, encodeErr := json.Marshal(pending.pendingIssue)
	if encodeErr != nil {
		resp.Diagnostics.AddError("발급 확인 상태를 기록하지 못했습니다.", "한국AI통신 콘솔에서 최근 발급 내역을 확인하세요.")
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, pendingNumberState, encoded)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if !resp.Diagnostics.HasError() {
		detail := fmt.Sprintf("%s 번호의 발급 결과가 불분명합니다. %s", pending.Number, err.Error())
		if numberType != didNumber {
			detail = err.Error() + "\n\n콘솔에서 " + numberType.label() + " 발급 내역을 확인한 뒤 발급된 번호를 가져오세요."
		}
		resp.Diagnostics.AddWarning(numberType.label()+" 발급 확인 대기", detail)
	}
}

func (r *phoneNumberResource) finishIssuing(ctx context.Context, state *phoneNumberModel, record phoneNumber, diagnostics *diag.Diagnostics) {
	state.Number = types.StringValue(record.Number)
	r.finishNumberOptions(ctx, state, record, diagnostics)
	r.finishRouting(ctx, state, record, diagnostics)
	if state.FriendlyName.IsNull() || state.FriendlyName.IsUnknown() {
		state.FriendlyName = types.StringValue(record.FriendlyName)
		return
	}
	name := trimAPIWhitespace(state.FriendlyName.ValueString())
	if name == record.FriendlyName {
		return
	}
	if err := r.client.updateFriendlyName(ctx, record.Number, name); err != nil {
		// 발급은 완료됐다. 오류로 번호를 교체하지 않도록 상태를 기록하고 다음 새로 고침에서 별칭을 읽는다.
		diagnostics.AddWarning("번호 별칭 적용을 확인하지 못했습니다.", "번호는 발급됐습니다. 다음 terraform apply에서 별칭을 다시 확인하세요.\n\n"+err.Error())
	}
}

func (*phoneNumberResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, plan, config phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || !state.Type.Equal(plan.Type) {
		return
	}

	// 같은 번호의 설정을 수정하면 번호와 계정은 그대로다. 번호 유형을 바꾸면 새 번호를 발급한다.
	plan.AccountID = state.AccountID
	if state.Number.IsNull() {
		plan.Number = types.StringUnknown()
		if config.FriendlyName.IsNull() {
			plan.FriendlyName = types.StringUnknown()
		}
		if config.RecordingEnabled.IsNull() {
			plan.RecordingEnabled = types.BoolUnknown()
		}
		if config.RejectCallerIDRestricted.IsNull() {
			plan.RejectCallerIDRestricted = types.BoolUnknown()
		}
	} else {
		plan.Number = state.Number
		if config.FriendlyName.IsNull() {
			plan.FriendlyName = state.FriendlyName
		}
		if config.Routing.IsNull() {
			plan.Routing = state.Routing
		}
		if config.RecordingEnabled.IsNull() {
			plan.RecordingEnabled = state.RecordingEnabled
		}
		if config.RejectCallerIDRestricted.IsNull() {
			plan.RejectCallerIDRestricted = state.RejectCallerIDRestricted
		}
	}
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	}
}

func (r *phoneNumberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 번호를 보유한 계정 ID로 프로바이더를 설정한 뒤 다시 조회하세요.")
		return
	}
	if state.Number.IsNull() {
		return
	}

	numberType := phoneNumberType(state.Type.ValueString())
	current, err := r.getNumber(ctx, numberType, state.Number.ValueString())
	if hasAPICode(err, http.StatusNotFound, "number_not_found") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(numberType.label()+"를 조회하지 못했습니다.", err.Error())
		return
	}
	route, err := r.client.readInboundRouting(ctx, numberType, current)
	if err != nil {
		resp.Diagnostics.AddError("인바운드 착신을 조회하지 못했습니다.", err.Error())
		return
	}
	state.Routing = route.value()
	state.readNumberOptions(current.phoneNumberOptions)
	if state.FriendlyName.IsNull() || trimAPIWhitespace(state.FriendlyName.ValueString()) != current.FriendlyName {
		state.FriendlyName = types.StringValue(current.FriendlyName)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *phoneNumberResource) getNumber(ctx context.Context, numberType phoneNumberType, number string) (phoneNumber, error) {
	record, err := r.client.getNumber(ctx, number)
	if err != nil {
		return phoneNumber{}, err
	}
	// 이전 070 번호 응답은 유형 필드가 비어 있을 수 있다.
	apiType := phoneNumberKinds[numberType].apiType
	if !numberType.matches(record.Number) ||
		(!strings.EqualFold(apiType, record.NumberType) && !(numberType == didNumber && record.NumberType == "")) {
		return phoneNumber{}, fmt.Errorf("조회한 번호의 유형이 %s와 일치하지 않습니다.", numberType)
	}
	return record, nil
}

func (r *phoneNumberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 번호를 보유한 계정 ID로 프로바이더를 설정한 뒤 다시 시도하세요.")
		return
	}
	numberType := phoneNumberType(state.Type.ValueString())
	plannedName, plannedRouting := plan.FriendlyName, plan.Routing
	if !state.Number.IsNull() {
		// 개별 설정 요청 중 하나가 실패해도 앞서 완료된 변경을 기록한다.
		defer func() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		}()
		if !plannedRouting.IsNull() && !plannedRouting.IsUnknown() && !plannedRouting.Equal(state.Routing) {
			if err := r.client.updateInboundRouting(ctx, numberType, state.Number.ValueString(), parseInboundRoute(plannedRouting)); err != nil {
				resp.Diagnostics.AddError("인바운드 착신을 수정하지 못했습니다.", err.Error())
				return
			}
			state.Routing = plannedRouting
		}
		if !plannedName.IsNull() && !plannedName.IsUnknown() {
			name := trimAPIWhitespace(plannedName.ValueString())
			if name != trimAPIWhitespace(state.FriendlyName.ValueString()) {
				if err := r.client.updateFriendlyName(ctx, state.Number.ValueString(), name); err != nil {
					resp.Diagnostics.AddError("번호 별칭을 수정하지 못했습니다.", err.Error())
					return
				}
			}
			state.FriendlyName = plannedName
		}
		options := plan.changedNumberOptions(state)
		if !options.empty() {
			if _, err := r.client.updateNumberOptions(ctx, state.Number.ValueString(), options); err != nil {
				resp.Diagnostics.AddError("번호의 통화 설정을 수정하지 못했습니다.", err.Error())
				return
			}
			state.RecordingEnabled = plan.RecordingEnabled
			state.RejectCallerIDRestricted = plan.RejectCallerIDRestricted
		}
		return
	}
	if numberType != didNumber {
		resp.Diagnostics.AddError(numberType.label()+" 발급 결과를 확인해야 합니다.", "중복 발급을 막기 위해 새 번호를 요청하지 않았습니다. 콘솔에서 발급 내역을 확인한 뒤 발급된 번호를 가져오세요.")
		return
	}
	encodedNumber, diags := req.Private.GetKey(ctx, pendingNumberState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	var pending pendingIssue
	var decodeErr error
	if len(encodedNumber) > 0 && encodedNumber[0] == '"' {
		// 이전 개발판이 저장한 단일 후보 번호도 이어서 확인한다.
		decodeErr = json.Unmarshal(encodedNumber, &pending.Number)
	} else {
		decodeErr = json.Unmarshal(encodedNumber, &pending)
	}
	if decodeErr != nil || !numberPattern.MatchString(pending.Number) {
		resp.Diagnostics.AddError("저장된 070 발급 요청을 찾을 수 없습니다.", "한국AI통신 콘솔에서 기존 발급 내역을 확인한 뒤 해당 번호를 가져오세요.")
		return
	}

	number, err := r.client.retryNumber(ctx, pending)
	if err != nil {
		var latest *unconfirmedIssue
		if errors.As(err, &latest) && latest.VerifyOnly {
			encoded, encodeErr := json.Marshal(latest.pendingIssue)
			if encodeErr != nil {
				resp.Diagnostics.AddError("발급 확인 상태를 기록하지 못했습니다.", err.Error())
				return
			}
			resp.Diagnostics.Append(resp.Private.SetKey(ctx, pendingNumberState, encoded)...)
			if !plannedName.IsUnknown() {
				state.FriendlyName = plannedName
			}
			if !plannedRouting.IsUnknown() {
				state.Routing = plannedRouting
			}
			if !plan.RecordingEnabled.IsUnknown() {
				state.RecordingEnabled = plan.RecordingEnabled
			}
			if !plan.RejectCallerIDRestricted.IsUnknown() {
				state.RejectCallerIDRestricted = plan.RejectCallerIDRestricted
			}
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			if !resp.Diagnostics.HasError() {
				resp.Diagnostics.AddWarning("070 번호 발급 내역 확인 필요", err.Error())
			}
			return
		}
		resp.Diagnostics.AddError("070 번호 발급 결과를 확인하지 못했습니다.", err.Error())
		return
	}
	state.FriendlyName = plannedName
	state.Routing = plannedRouting
	state.RecordingEnabled = plan.RecordingEnabled
	state.RejectCallerIDRestricted = plan.RejectCallerIDRestricted
	r.finishIssuing(ctx, &state, number, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, pendingNumberState, nil)...)
	}
}

func (r *phoneNumberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 번호를 보유한 계정 ID로 프로바이더를 설정한 뒤 다시 시도하세요.")
		return
	}
	if state.Number.IsNull() {
		resp.Diagnostics.AddError("발급 확인 대기 중에는 번호를 반납할 수 없습니다.", "콘솔에서 발급 결과를 확인하세요. 발급된 번호는 Terraform에 가져온 뒤 반납할 수 있습니다.")
		return
	}
	number := state.Number.ValueString()
	numberType := phoneNumberType(state.Type.ValueString())
	if !numberType.matches(number) {
		resp.Diagnostics.AddError("반납할 "+numberType.label()+"가 올바르지 않습니다.", "Terraform 상태에 저장된 번호를 확인하세요.")
		return
	}
	if err := r.client.releaseNumber(ctx, number); err != nil {
		resp.Diagnostics.AddError(numberType.label()+"를 반납하지 못했습니다.", err.Error())
	}
}

func (r *phoneNumberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, number, ok := strings.Cut(req.ID, "/")
	var numberType phoneNumberType
	for candidate := range phoneNumberKinds {
		if candidate.matches(number) {
			numberType = candidate
			break
		}
	}
	if !ok || accountID != r.client.accountID || !numberType.matches(number) {
		resp.Diagnostics.AddError("번호 가져오기 ID의 형식이 잘못되었습니다.", "<계정 ID>/<번호> 형식을 사용하세요. 프로바이더에 설정한 계정에서 보유한 번호를 입력하세요.")
		return
	}
	record, err := r.getNumber(ctx, numberType, number)
	if err != nil {
		resp.Diagnostics.AddError(numberType.label()+"를 가져오지 못했습니다.", err.Error())
		return
	}
	route, err := r.client.readInboundRouting(ctx, numberType, record)
	if err != nil {
		resp.Diagnostics.AddError("인바운드 착신을 조회하지 못했습니다.", err.Error())
		return
	}
	model := phoneNumberModel{
		Routing:      route.value(),
		AccountID:    types.StringValue(accountID),
		Number:       types.StringValue(record.Number),
		FriendlyName: types.StringValue(record.FriendlyName),
		Type:         types.StringValue(string(numberType)),
	}
	model.readNumberOptions(record.phoneNumberOptions)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
