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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var numberPattern = regexp.MustCompile(`^070[0-9]{8}$`)
var representativeNumberPattern = regexp.MustCompile(`^1[568][0-9]{6}$`)
var forbiddenFriendlyNameCharacters = regexp.MustCompile(`[\p{Cc}\p{Zl}\p{Zp}\x{202A}-\x{202E}\x{2066}-\x{2069}]`)

const pendingNumberState = "pending_phone_number"

type phoneNumberResource struct {
	client         *client
	representative bool
}

type phoneNumberModel struct {
	AccountID    types.String `tfsdk:"account_id"`
	Number       types.String `tfsdk:"number"`
	FriendlyName types.String `tfsdk:"friendly_name"`
}

func (r *phoneNumberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_phone_number"
	if r.representative {
		resp.TypeName = req.ProviderTypeName + "_representative_number"
	}
}

func (r *phoneNumberResource) numberLabel() string {
	if r.representative {
		return "대표번호"
	}
	return "070 번호"
}

func (r *phoneNumberResource) validNumber(number string) bool {
	if r.representative {
		return representativeNumberPattern.MatchString(number)
	}
	return numberPattern.MatchString(number)
}

func (r *phoneNumberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	label := r.numberLabel()
	resp.Schema = schema.Schema{
		Description: label + " 한 개를 발급합니다. 리소스를 삭제하면 번호를 반납합니다.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{
				Computed: true, Description: "번호를 보유한 한국AI통신 계정 ID입니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"number": schema.StringAttribute{
				Computed: true, Description: "배정된 " + label + "입니다. 발급 확인 대기 중에는 값이 비어 있습니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"friendly_name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "번호의 별칭입니다. 최대 50자입니다. 생략하면 기존 별칭을 유지하고, 빈 문자열을 지정하면 지웁니다.",
			},
		},
	}
}

func trimFriendlyName(value string) string {
	// 공개 번호 API의 ECMAScript String.trim()과 같은 공백 범위를 사용한다.
	return strings.TrimFunc(value, func(ch rune) bool {
		return ch == '\uFEFF' || (ch != '\u0085' && unicode.IsSpace(ch))
	})
}

func (*phoneNumberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	namePath := path.Root("friendly_name")
	var name types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, namePath, &name)...)
	if resp.Diagnostics.HasError() || name.IsNull() || name.IsUnknown() {
		return
	}
	value := trimFriendlyName(name.ValueString())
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
	allocate := r.client.allocateNumber
	if r.representative {
		allocate = r.client.allocateRepresentativeNumber
	}
	number, err := allocate(ctx)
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
		resp.Diagnostics.AddError(r.numberLabel()+"를 발급하지 못했습니다.", err.Error())
		return
	}

	// 확인 대기를 상태에 남겨 다음 apply에서도 이미 선택한 번호만 조회한다.
	state.Number = types.StringNull()
	if state.FriendlyName.IsUnknown() {
		state.FriendlyName = types.StringNull()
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
		if r.representative {
			detail = err.Error() + "\n\n콘솔에서 대표번호 발급 내역을 확인한 뒤 기존 번호를 가져오세요."
		}
		resp.Diagnostics.AddWarning(r.numberLabel()+" 발급 확인 대기", detail)
	}
}

func (r *phoneNumberResource) finishIssuing(ctx context.Context, state *phoneNumberModel, record phoneNumber, diagnostics *diag.Diagnostics) {
	state.Number = types.StringValue(record.Number)
	if state.FriendlyName.IsNull() || state.FriendlyName.IsUnknown() {
		state.FriendlyName = types.StringValue(record.FriendlyName)
		return
	}
	name := trimFriendlyName(state.FriendlyName.ValueString())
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
	var state phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if !resp.Diagnostics.HasError() && state.Number.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("number"), types.StringUnknown())...)
		var configuredName types.String
		namePath := path.Root("friendly_name")
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, namePath, &configuredName)...)
		if !resp.Diagnostics.HasError() && configuredName.IsNull() {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, namePath, types.StringUnknown())...)
		}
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

	current, err := r.getNumber(ctx, state.Number.ValueString())
	if hasAPICode(err, http.StatusNotFound, "number_not_found") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(r.numberLabel()+"를 조회하지 못했습니다.", err.Error())
		return
	}
	if state.FriendlyName.IsNull() || trimFriendlyName(state.FriendlyName.ValueString()) != current.FriendlyName {
		state.FriendlyName = types.StringValue(current.FriendlyName)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *phoneNumberResource) getNumber(ctx context.Context, number string) (phoneNumber, error) {
	record, err := r.client.getNumber(ctx, number)
	if err == nil && r.representative && record.NumberType != "representative" {
		return phoneNumber{}, errors.New("조회한 번호의 유형이 대표번호와 일치하지 않습니다.")
	}
	return record, err
}

func (r *phoneNumberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	var plannedName types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("friendly_name"), &plannedName)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 번호를 보유한 계정 ID로 프로바이더를 설정한 뒤 다시 시도하세요.")
		return
	}
	if !state.Number.IsNull() {
		if !plannedName.IsNull() && !plannedName.IsUnknown() {
			name := trimFriendlyName(plannedName.ValueString())
			if name != trimFriendlyName(state.FriendlyName.ValueString()) {
				if err := r.client.updateFriendlyName(ctx, state.Number.ValueString(), name); err != nil {
					resp.Diagnostics.AddError("번호 별칭을 수정하지 못했습니다.", err.Error())
					return
				}
			}
			state.FriendlyName = plannedName
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if r.representative {
		resp.Diagnostics.AddError("대표번호 발급 결과를 확인해야 합니다.", "중복 발급을 막기 위해 새 번호를 요청하지 않았습니다. 콘솔에서 발급 내역을 확인한 뒤 기존 대표번호를 가져오세요.")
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
	if !r.validNumber(number) {
		resp.Diagnostics.AddError("반납할 "+r.numberLabel()+"가 올바르지 않습니다.", "Terraform 상태에 저장된 번호를 확인하세요.")
		return
	}
	if err := r.client.releaseNumber(ctx, number); err != nil {
		resp.Diagnostics.AddError(r.numberLabel()+"를 반납하지 못했습니다.", err.Error())
	}
}

func (r *phoneNumberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, number, ok := strings.Cut(req.ID, "/")
	if !ok || accountID != r.client.accountID || !r.validNumber(number) {
		resp.Diagnostics.AddError("번호 가져오기 ID의 형식이 잘못되었습니다.", "<계정 ID>/<"+r.numberLabel()+"> 형식을 사용하세요. 프로바이더에 설정된 계정 ID와 일치해야 합니다.")
		return
	}
	record, err := r.getNumber(ctx, number)
	if err != nil {
		resp.Diagnostics.AddError(r.numberLabel()+"를 가져오지 못했습니다.", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &phoneNumberModel{
		AccountID:    types.StringValue(accountID),
		Number:       types.StringValue(number),
		FriendlyName: types.StringValue(record.FriendlyName),
	})...)
}
