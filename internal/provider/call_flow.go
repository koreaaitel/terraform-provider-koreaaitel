package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const callFlowGraphDigestKey = "call_flow_graph_digest"
const pendingCallFlowHelp = "한국AI통신 콘솔에서 생성 결과를 확인한 뒤 대기 상태를 정리하세요. 생성된 콜 플로우는 Terraform으로 가져오세요."

type callFlowResource struct {
	client *client
}

type callFlowModel struct {
	AccountID  types.String `tfsdk:"account_id"`
	CallFlowID types.String `tfsdk:"call_flow_id"`
	Name       types.String `tfsdk:"name"`
	Graph      types.String `tfsdk:"graph"`
}

type callFlowChanges struct {
	Name  *string         `json:"name,omitempty"`
	Graph json.RawMessage `json:"graph,omitempty"`
}

type callFlowRecord struct {
	CallFlowID string          `json:"callFlowId"`
	Name       string          `json:"name"`
	Graph      json.RawMessage `json:"graph"`
	graphJSON  string
}

func (*callFlowResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_call_flow"
}

func (*callFlowResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "한국AI통신 콜 플로우를 관리합니다.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{
				Computed:      true,
				Description:   "콜 플로우를 보유한 계정 ID입니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"call_flow_id": schema.StringAttribute{
				Computed:      true,
				Description:   "콜 플로우 ID입니다. 번호의 착신 대상으로 지정할 수 있습니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{Required: true, Description: "콜 플로우 이름입니다. 최대 80자입니다."},
			"graph": schema.StringAttribute{
				Required:    true,
				Description: "콜 플로우 API의 graph 형식에 맞춘 JSON 문자열입니다.",
			},
		},
	}
}

func (r *callFlowResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	var ok bool
	r.client, ok = req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("프로바이더 설정 오류", "한국AI통신 API 클라이언트를 초기화할 수 없습니다.")
	}
}

func (*callFlowResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config callFlowModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Name.IsUnknown() {
		name := trimAPIWhitespace(config.Name.ValueString())
		if name == "" || len(utf16.Encode([]rune(name))) > 80 {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "콜 플로우 이름이 올바르지 않습니다.", "이름은 앞뒤 공백을 제외하고 1~80자로 입력하세요.")
		}
	}
	if !config.Graph.IsUnknown() {
		if _, err := callFlowInput(config.Graph); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("graph"), "콜 플로우 그래프가 올바르지 않습니다.", err.Error())
		}
	}
}

func (*callFlowResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() {
		return
	}
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("call_flow_id"), &id)...)
	if !resp.Diagnostics.HasError() && id.IsNull() {
		resp.Diagnostics.AddError("콜 플로우 생성 결과를 확인해야 합니다.", pendingCallFlowHelp)
	}
}

func (r *callFlowResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan callFlowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	graph, err := callFlowInput(plan.Graph)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("graph"), "콜 플로우 그래프가 올바르지 않습니다.", err.Error())
		return
	}
	name := trimAPIWhitespace(plan.Name.ValueString())
	record, err := r.client.requestCallFlow(ctx, http.MethodPost, "", &callFlowChanges{Name: &name, Graph: graph})
	if isDefinitiveCreateRejection(err) {
		resp.Diagnostics.AddError("콜 플로우를 생성하지 못했습니다.", err.Error())
		return
	}
	plan.AccountID = types.StringValue(r.client.accountID)
	if err != nil {
		plan.CallFlowID = types.StringNull()
		resp.Diagnostics.AddWarning("콜 플로우 생성 확인 대기", pendingCallFlowHelp+"\n\n"+err.Error())
	} else {
		plan.CallFlowID = types.StringValue(record.CallFlowID)
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, callFlowGraphDigestKey, record.graphDigest())...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *callFlowResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state callFlowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 콜 플로우를 보유한 계정 ID로 프로바이더를 설정하세요.")
		return
	}
	if state.CallFlowID.IsNull() {
		return
	}
	record, err := r.client.requestCallFlow(ctx, http.MethodGet, state.CallFlowID.ValueString(), nil)
	if hasAPICode(err, http.StatusNotFound, "call_flow_not_found") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("콜 플로우를 조회하지 못했습니다.", err.Error())
		return
	}
	if trimAPIWhitespace(state.Name.ValueString()) != record.Name {
		state.Name = types.StringValue(record.Name)
	}
	previous, diags := req.Private.GetKey(ctx, callFlowGraphDigestKey)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The API fills in graph defaults. Keep the configured JSON until the saved graph changes.
	digest := record.graphDigest()
	if !bytes.Equal(previous, digest) {
		state.Graph = record.graphValue()
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, callFlowGraphDigestKey, digest)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *callFlowResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan callFlowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := r.ownedCallFlowID(state)
	if err != nil {
		resp.Diagnostics.AddError("콜 플로우를 수정하지 못했습니다.", err.Error())
		return
	}
	var changes callFlowChanges
	if name := trimAPIWhitespace(plan.Name.ValueString()); name != trimAPIWhitespace(state.Name.ValueString()) {
		changes.Name = &name
	}
	if !plan.Graph.Equal(state.Graph) {
		graph, err := callFlowInput(plan.Graph)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("graph"), "콜 플로우 그래프가 올바르지 않습니다.", err.Error())
			return
		}
		current, _ := canonicalCallFlowJSON([]byte(state.Graph.ValueString()))
		desired, _ := canonicalCallFlowJSON(graph)
		if current != desired {
			changes.Graph = graph
		}
	}
	if changes.Name != nil || changes.Graph != nil {
		record, err := r.client.requestCallFlow(ctx, http.MethodPatch, id, &changes)
		if err != nil {
			resp.Diagnostics.AddError("콜 플로우를 수정하지 못했습니다.", err.Error())
			return
		}
		if changes.Graph != nil {
			resp.Diagnostics.Append(resp.Private.SetKey(ctx, callFlowGraphDigestKey, record.graphDigest())...)
		}
	}
	plan.CallFlowID = state.CallFlowID
	plan.AccountID = state.AccountID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *callFlowResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state callFlowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := r.ownedCallFlowID(state)
	if err == nil {
		err = r.client.apiRequest(ctx, http.MethodDelete, callFlowPath(id), nil, nil)
	}
	if err != nil && !hasAPICode(err, http.StatusNotFound, "call_flow_not_found") {
		resp.Diagnostics.AddError("콜 플로우를 삭제하지 못했습니다.", err.Error())
	}
}

func (r *callFlowResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, id, ok := strings.Cut(req.ID, "/")
	if !ok || accountID != r.client.accountID || !apiResourceIDPattern.MatchString(id) {
		resp.Diagnostics.AddError("콜 플로우 가져오기 ID가 올바르지 않습니다.", "프로바이더에 설정한 계정의 <계정 ID>/<콜 플로우 ID>를 입력하세요.")
		return
	}
	record, err := r.client.requestCallFlow(ctx, http.MethodGet, id, nil)
	if err != nil {
		resp.Diagnostics.AddError("콜 플로우를 가져오지 못했습니다.", err.Error())
		return
	}
	state := callFlowModel{
		AccountID:  types.StringValue(accountID),
		CallFlowID: types.StringValue(id),
		Name:       types.StringValue(record.Name),
		Graph:      record.graphValue(),
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, callFlowGraphDigestKey, record.graphDigest())...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *callFlowResource) ownedCallFlowID(state callFlowModel) (string, error) {
	if state.AccountID.ValueString() != r.client.accountID {
		return "", errors.New("이 콜 플로우를 보유한 계정 ID로 프로바이더를 설정하세요.")
	}
	id := state.CallFlowID.ValueString()
	if !apiResourceIDPattern.MatchString(id) {
		return "", errors.New(pendingCallFlowHelp)
	}
	return id, nil
}

func callFlowInput(value types.String) (json.RawMessage, error) {
	graph := json.RawMessage(value.ValueString())
	var header struct {
		Version float64                    `json:"version"`
		Start   string                     `json:"start"`
		Nodes   map[string]json.RawMessage `json:"nodes"`
	}
	if json.Unmarshal(graph, &header) != nil || header.Version != 1 || header.Start == "" || len(header.Nodes) == 0 {
		return nil, errors.New("version이 1이고 start와 nodes가 있는 JSON 객체를 입력하세요.")
	}
	if _, ok := header.Nodes[header.Start]; !ok {
		return nil, errors.New("start가 가리키는 블록 ID를 nodes에 선언하세요.")
	}
	return graph, nil
}

func canonicalCallFlowJSON(graph json.RawMessage) (string, error) {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(graph))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	payload, err := json.Marshal(value)
	return string(payload), err
}

func (r callFlowRecord) graphValue() types.String {
	if r.graphJSON == "null" {
		return types.StringNull()
	}
	return types.StringValue(r.graphJSON)
}

func (r callFlowRecord) graphDigest() []byte {
	return fmt.Appendf(nil, `"%x"`, sha256.Sum256([]byte(r.graphJSON)))
}

func callFlowPath(id string) string {
	return "/call-flows/" + url.PathEscape(id)
}

func (c *client) requestCallFlow(ctx context.Context, method, id string, changes *callFlowChanges) (callFlowRecord, error) {
	endpoint := "/call-flows"
	if id != "" {
		if !apiResourceIDPattern.MatchString(id) {
			return callFlowRecord{}, errors.New("콜 플로우 ID가 올바르지 않습니다.")
		}
		endpoint = callFlowPath(id)
	}
	var body io.Reader
	if changes != nil {
		payload, err := json.Marshal(changes)
		if err != nil {
			return callFlowRecord{}, err
		}
		body = bytes.NewReader(payload)
	}
	var record callFlowRecord
	if err := c.apiRequest(ctx, method, endpoint, body, &record); err != nil {
		return callFlowRecord{}, err
	}
	if !apiResourceIDPattern.MatchString(record.CallFlowID) || (id != "" && record.CallFlowID != id) || record.Name == "" {
		return callFlowRecord{}, errors.New("API 응답에서 콜 플로우의 ID와 이름을 확인하지 못했습니다.")
	}
	graphJSON, err := canonicalCallFlowJSON(record.Graph)
	if err != nil || (graphJSON != "null" && !strings.HasPrefix(graphJSON, "{")) {
		return callFlowRecord{}, errors.New("API 응답에서 콜 플로우 그래프를 확인하지 못했습니다.")
	}
	if changes != nil && ((changes.Name != nil && *changes.Name != record.Name) || (changes.Graph != nil && graphJSON == "null")) {
		return callFlowRecord{}, errors.New("API 응답의 콜 플로우 설정이 요청과 다릅니다.")
	}
	record.graphJSON = graphJSON
	return record, nil
}
