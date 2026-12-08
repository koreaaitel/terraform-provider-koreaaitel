package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var numberPattern = regexp.MustCompile(`^070[0-9]{8}$`)

const pendingNumberState = "pending_phone_number"

type phoneNumberResource struct {
	client *client
}

type phoneNumberModel struct {
	AccountID types.String `tfsdk:"account_id"`
	Number    types.String `tfsdk:"number"`
}

func (*phoneNumberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_phone_number"
}

func (*phoneNumberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "발급 가능한 070 후보 중 번호 한 개를 발급합니다. 발급을 확인할 때까지 번호는 미확정 상태입니다.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{Computed: true, Description: "번호를 보유한 한국AI통신 계정 ID입니다."},
			"number":     schema.StringAttribute{Computed: true, Description: "배정된 070 번호입니다. 발급 확인 대기 중에는 값이 비어 있습니다."},
		},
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

func (r *phoneNumberResource) Create(ctx context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	state := phoneNumberModel{AccountID: types.StringValue(r.client.accountID)}
	number, err := r.client.allocateNumber(ctx)
	var pending *unconfirmedIssue
	if errors.As(err, &pending) && !pending.VerifyOnly {
		number, err = r.client.retryNumber(ctx, pending.pendingIssue)
		var latest *unconfirmedIssue
		if errors.As(err, &latest) {
			pending = latest
		}
	}
	if err == nil {
		state.Number = types.StringValue(number.Number)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if pending == nil {
		resp.Diagnostics.AddError("070 번호를 발급하지 못했습니다.", err.Error())
		return
	}

	// 확인 대기를 상태에 남겨 다음 apply에서도 이미 선택한 번호만 조회한다.
	encoded, encodeErr := json.Marshal(pending.pendingIssue)
	if encodeErr != nil {
		resp.Diagnostics.AddError("발급 확인 상태를 기록하지 못했습니다.", "한국AI통신 콘솔에서 최근 발급 내역을 확인하세요.")
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, pendingNumberState, encoded)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddWarning(
			"070 번호 발급 확인 대기",
			fmt.Sprintf("%s 번호의 발급 결과가 불분명합니다. %s", pending.Number, err.Error()),
		)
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

	err := r.client.checkNumber(ctx, state.Number.ValueString())
	if hasAPICode(err, http.StatusNotFound, "number_not_found") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("070 번호를 조회하지 못했습니다.", err.Error())
	}
}

func (r *phoneNumberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state phoneNumberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !state.Number.IsNull() || state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("발급 요청을 재개할 수 없습니다.", "번호가 미확정 상태이고 최초 발급과 같은 계정인지 확인하세요.")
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
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			if !resp.Diagnostics.HasError() {
				resp.Diagnostics.AddWarning("070 번호 발급 내역 확인 필요", err.Error())
			}
			return
		}
		resp.Diagnostics.AddError("070 번호 발급 결과를 확인하지 못했습니다.", err.Error())
		return
	}
	state.Number = types.StringValue(number.Number)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, pendingNumberState, nil)...)
	}
}

func (*phoneNumberResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("이 프로바이더는 번호 반납을 지원하지 않습니다.", "번호를 보유한 채 Terraform 관리에서 제거하려면 removed 블록에 destroy = false를 설정하세요. 번호 반납은 한국AI통신 콘솔에서 할 수 있습니다.")
}

func (r *phoneNumberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, number, ok := strings.Cut(req.ID, "/")
	if !ok || accountID != r.client.accountID || !numberPattern.MatchString(number) {
		resp.Diagnostics.AddError("번호 가져오기 ID의 형식이 잘못되었습니다.", "<계정 ID>/<070 번호> 형식을 사용하세요. 프로바이더에 설정된 계정 ID와 일치해야 합니다.")
		return
	}
	if err := r.client.checkNumber(ctx, number); err != nil {
		resp.Diagnostics.AddError("070 번호를 가져오지 못했습니다.", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &phoneNumberModel{
		AccountID: types.StringValue(accountID),
		Number:    types.StringValue(number),
	})...)
}
