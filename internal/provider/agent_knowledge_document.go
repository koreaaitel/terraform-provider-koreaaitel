package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const pendingKnowledgeDocumentHelp = "콘솔에서 에이전트의 지식 문서 목록을 확인하세요. 이번 요청으로 문서가 등록됐다면 삭제를 확인한 뒤 Terraform 대기 상태를 정리하고 다시 적용하세요."

type agentKnowledgeDocumentResource struct {
	client *client
}

type knowledgeDocumentModel struct {
	AccountID  types.String `tfsdk:"account_id"`
	AgentID    types.String `tfsdk:"agent_id"`
	DocumentID types.String `tfsdk:"document_id"`
	Title      types.String `tfsdk:"title"`
	Text       types.String `tfsdk:"text"`
	Status     types.String `tfsdk:"status"`
}

type knowledgeDocumentRecord struct {
	DocumentID string `json:"documentId"`
	Title      string `json:"title"`
	Status     string `json:"status"`
}

func (*agentKnowledgeDocumentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_knowledge_document"
}

func (*agentKnowledgeDocumentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "한국AI통신 에이전트의 지식 문서를 관리합니다.",
		Attributes: map[string]schema.Attribute{
			"account_id":  schema.StringAttribute{Computed: true, Description: "에이전트를 보유한 계정 ID입니다."},
			"document_id": schema.StringAttribute{Computed: true, Description: "지식 문서 ID입니다."},
			"status":      schema.StringAttribute{Computed: true, Description: "검색 색인 상태입니다."},
			"agent_id": schema.StringAttribute{
				Required: true, Description: "지식 문서를 등록할 에이전트 ID입니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"title": schema.StringAttribute{
				Required: true, Description: "문서 제목입니다. 최대 200자입니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"text": schema.StringAttribute{
				Required: true, Sensitive: true, Description: "문서 본문입니다. 최대 200,000자입니다.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *agentKnowledgeDocumentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	var ok bool
	r.client, ok = req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("프로바이더 설정 오류", "한국AI통신 API 클라이언트를 초기화할 수 없습니다.")
	}
}

func (*agentKnowledgeDocumentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config knowledgeDocumentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() {
		config.validate(&resp.Diagnostics)
	}
}

func (m knowledgeDocumentModel) validate(diags *diag.Diagnostics) {
	if !m.AgentID.IsUnknown() && !apiResourceIDPattern.MatchString(m.AgentID.ValueString()) {
		diags.AddAttributeError(path.Root("agent_id"), "에이전트 ID가 올바르지 않습니다.", "지식 문서를 등록할 에이전트 ID를 지정하세요.")
	}
	if !m.Title.IsUnknown() {
		title := trimAPIWhitespace(m.Title.ValueString())
		if title == "" || len(utf16.Encode([]rune(title))) > 200 {
			diags.AddAttributeError(path.Root("title"), "지식 문서 제목이 올바르지 않습니다.", "제목은 앞뒤 공백을 제외하고 1~200자로 입력하세요.")
		}
	}
	if !m.Text.IsUnknown() {
		text := trimAPIWhitespace(m.Text.ValueString())
		if text == "" || len(utf16.Encode([]rune(text))) > 200000 {
			diags.AddAttributeError(path.Root("text"), "지식 문서 본문이 올바르지 않습니다.", "본문은 앞뒤 공백을 제외하고 1~200,000자로 입력하세요.")
		}
	}
}

func (*agentKnowledgeDocumentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() {
		return
	}
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("document_id"), &id)...)
	if !resp.Diagnostics.HasError() && id.IsNull() {
		resp.Diagnostics.AddError("지식 문서 등록 결과를 확인해야 합니다.", pendingKnowledgeDocumentHelp)
	}
}

func (r *agentKnowledgeDocumentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan knowledgeDocumentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.validate(&resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	title := trimAPIWhitespace(plan.Title.ValueString())
	payload, err := json.Marshal(map[string]string{"title": title, "text": trimAPIWhitespace(plan.Text.ValueString())})
	if err != nil {
		resp.Diagnostics.AddError("지식 문서를 등록하지 못했습니다.", err.Error())
		return
	}
	var record knowledgeDocumentRecord
	err = r.client.apiRequest(ctx, http.MethodPost, knowledgeDocumentsPath(plan.AgentID.ValueString()), bytes.NewReader(payload), &record)
	if isDefinitiveCreateRejection(err) || hasAPICode(err, http.StatusBadGateway, "KNOWLEDGE_EMBEDDING_FAILED") {
		resp.Diagnostics.AddError("지식 문서를 등록하지 못했습니다.", err.Error())
		return
	}
	if err == nil && (!apiResourceIDPattern.MatchString(record.DocumentID) || record.Title != title || record.Status != "ready") {
		err = errors.New("API 응답에서 등록된 지식 문서와 검색 색인을 확인하지 못했습니다.")
	}
	plan.AccountID = types.StringValue(r.client.accountID)
	if err != nil {
		plan.DocumentID = types.StringNull()
		plan.Status = types.StringNull()
		resp.Diagnostics.AddWarning("지식 문서 등록 확인 대기", pendingKnowledgeDocumentHelp+"\n\n"+err.Error())
	} else {
		plan.DocumentID = types.StringValue(record.DocumentID)
		plan.Status = types.StringValue(record.Status)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentKnowledgeDocumentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state knowledgeDocumentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.validateOwner(state, &resp.Diagnostics) || state.DocumentID.IsNull() {
		return
	}
	var records struct {
		Data []knowledgeDocumentRecord `json:"data"`
	}
	err := r.client.apiRequest(ctx, http.MethodGet, knowledgeDocumentsPath(state.AgentID.ValueString()), nil, &records)
	if hasAPICode(err, http.StatusNotFound, "AGENT_NOT_FOUND") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("지식 문서를 조회하지 못했습니다.", err.Error())
		return
	}
	if records.Data == nil {
		resp.Diagnostics.AddError("지식 문서를 조회하지 못했습니다.", "API 응답에서 지식 문서 목록을 확인하지 못했습니다.")
		return
	}
	for _, record := range records.Data {
		if record.DocumentID != state.DocumentID.ValueString() {
			continue
		}
		if record.Title == "" || (record.Status != "ready" && record.Status != "failed") {
			resp.Diagnostics.AddError("지식 문서를 조회하지 못했습니다.", "API 응답에서 지식 문서의 제목과 검색 색인 상태를 확인하지 못했습니다.")
			return
		}
		if trimAPIWhitespace(state.Title.ValueString()) != record.Title {
			state.Title = types.StringValue(record.Title)
		}
		state.Status = types.StringValue(record.Status)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.State.RemoveResource(ctx)
}

func (*agentKnowledgeDocumentResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("지식 문서는 교체해야 합니다.", "에이전트, 제목 또는 본문을 변경하면 Terraform에서 문서를 교체합니다.")
}

func (r *agentKnowledgeDocumentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state knowledgeDocumentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.validateOwner(state, &resp.Diagnostics) {
		return
	}
	id := state.DocumentID.ValueString()
	if !apiResourceIDPattern.MatchString(id) {
		resp.Diagnostics.AddError("삭제할 지식 문서를 확인할 수 없습니다.", pendingKnowledgeDocumentHelp)
		return
	}
	endpoint := knowledgeDocumentsPath(state.AgentID.ValueString()) + "/" + url.PathEscape(id)
	err := r.client.apiRequest(ctx, http.MethodDelete, endpoint, nil, nil)
	if err != nil && !hasAPICode(err, http.StatusNotFound, "KNOWLEDGE_DOCUMENT_NOT_FOUND") {
		resp.Diagnostics.AddError("지식 문서를 삭제하지 못했습니다.", err.Error())
	}
}

func (r *agentKnowledgeDocumentResource) validateOwner(state knowledgeDocumentModel, diags *diag.Diagnostics) bool {
	if state.AccountID.ValueString() != r.client.accountID {
		diags.AddError("한국AI통신 계정이 변경되었습니다.", "이 지식 문서를 보유한 계정 ID로 프로바이더를 설정하세요.")
		return false
	}
	if !apiResourceIDPattern.MatchString(state.AgentID.ValueString()) {
		diags.AddError("에이전트 ID가 올바르지 않습니다.", "지식 문서가 등록된 에이전트 ID를 확인하세요.")
		return false
	}
	return true
}

func knowledgeDocumentsPath(agentID string) string {
	return agentPath(agentID) + "/knowledge"
}
