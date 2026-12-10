package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type agentDataSource struct {
	client *client
}

type agentDataSourceModel struct {
	AccountID types.String `tfsdk:"account_id"`
	AgentID   types.String `tfsdk:"agent_id"`
	Name      types.String `tfsdk:"name"`
}

func (*agentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (*agentDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "한국AI통신 계정에 등록된 에이전트를 조회합니다.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{Computed: true, Description: "에이전트를 보유한 계정 ID입니다."},
			"agent_id":   schema.StringAttribute{Optional: true, Computed: true, Description: "조회할 에이전트 ID입니다. 이름으로 조회하면 일치한 에이전트 ID를 반환합니다."},
			"name":       schema.StringAttribute{Optional: true, Computed: true, Description: "조회할 에이전트의 정확한 이름입니다. ID로 조회하면 에이전트 이름을 반환합니다."},
		},
	}
}

func (d *agentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	apiClient, ok := req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("프로바이더 설정 오류", "한국AI통신 API 클라이언트를 초기화할 수 없습니다.")
		return
	}
	d.client = apiClient
}

func (*agentDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var config agentDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() {
		config.validate(&resp.Diagnostics)
	}
}

func (m agentDataSourceModel) validate(diags *diag.Diagnostics) {
	if m.Name.IsUnknown() || m.AgentID.IsUnknown() {
		return
	}
	if m.Name.IsNull() == m.AgentID.IsNull() {
		diags.AddError("에이전트 조회 조건이 올바르지 않습니다.", "name 또는 agent_id 중 하나만 지정하세요.")
		return
	}
	if !m.Name.IsNull() && trimAPIWhitespace(m.Name.ValueString()) == "" {
		diags.AddAttributeError(path.Root("name"), "에이전트 이름이 비어 있습니다.", "콘솔에 등록된 정확한 에이전트 이름을 지정하세요.")
	}
	if !m.AgentID.IsNull() && !apiResourceIDPattern.MatchString(m.AgentID.ValueString()) {
		diags.AddAttributeError(path.Root("agent_id"), "에이전트 ID가 올바르지 않습니다.", "콘솔에 등록된 에이전트 ID를 지정하세요.")
	}
}

func (d *agentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config agentDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.validate(&resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Name.IsUnknown() || config.AgentID.IsUnknown() {
		resp.Diagnostics.AddError("에이전트 조회 조건을 확인할 수 없습니다.", "조회할 에이전트의 이름 또는 ID가 정해졌는지 확인하세요.")
		return
	}

	if !config.AgentID.IsNull() {
		record, err := d.client.requestAgent(ctx, http.MethodGet, config.AgentID.ValueString(), nil)
		if hasAPICode(err, http.StatusNotFound, "AGENT_NOT_FOUND") {
			resp.Diagnostics.AddAttributeError(path.Root("agent_id"), "에이전트를 찾을 수 없습니다.", "프로바이더에 설정한 계정과 에이전트 ID를 확인하세요.")
			return
		}
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("agent_id"), "에이전트를 조회하지 못했습니다.", err.Error())
			return
		}
		config.Name = types.StringPointerValue(record.Name)
	} else {
		id, err := d.client.findAgentIDByName(ctx, config.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "에이전트를 조회하지 못했습니다.", err.Error())
			return
		}
		config.AgentID = types.StringValue(id)
	}
	config.AccountID = types.StringValue(d.client.accountID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func (c *client) findAgentIDByName(ctx context.Context, name string) (string, error) {
	var agents struct {
		Data []struct {
			AgentID string `json:"agentId"`
			Name    string `json:"name"`
		} `json:"data"`
	}
	if err := c.apiRequest(ctx, http.MethodGet, "/agents", nil, &agents); err != nil {
		return "", err
	}
	if agents.Data == nil {
		return "", errors.New("API 응답에서 에이전트 목록을 확인하지 못했습니다.")
	}

	var matchID string
	for _, agent := range agents.Data {
		if agent.Name != name {
			continue
		}
		if matchID != "" {
			return "", fmt.Errorf("%q 이름의 에이전트가 여러 개 있습니다. agent_id를 지정하세요.", name)
		}
		if !apiResourceIDPattern.MatchString(agent.AgentID) {
			return "", errors.New("API 응답에서 일치하는 에이전트의 ID를 확인하지 못했습니다.")
		}
		matchID = agent.AgentID
	}
	if matchID == "" {
		return "", fmt.Errorf("%q 이름의 에이전트를 찾을 수 없습니다. 콘솔에서 정확한 이름을 확인하세요.", name)
	}
	return matchID, nil
}
