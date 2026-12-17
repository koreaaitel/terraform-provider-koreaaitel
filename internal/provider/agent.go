package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const pendingAgentHelp = "한국AI통신 콘솔에서 생성 결과를 확인한 뒤 대기 상태를 정리하세요. 생성된 에이전트는 Terraform으로 가져오세요."

type agentResource struct {
	client *client
}

type agentModel struct {
	AccountID           types.String `tfsdk:"account_id"`
	AgentID             types.String `tfsdk:"agent_id"`
	Name                types.String `tfsdk:"name"`
	Timezone            types.String `tfsdk:"timezone"`
	Instructions        types.String `tfsdk:"instructions"`
	Greeting            types.Bool   `tfsdk:"greeting"`
	Configuration       types.Object `tfsdk:"configuration"`
	Transfer            types.Object `tfsdk:"transfer"`
	Idle                types.Object `tfsdk:"idle"`
	LiveEvents          types.Object `tfsdk:"live_events"`
	MaxDurationSeconds  types.Int64  `tfsdk:"max_duration_seconds"`
	BeginMessageDelayMs types.Int64  `tfsdk:"begin_message_delay_ms"`
	OutboundPrewarm     types.Bool   `tfsdk:"outbound_prewarm"`
	Language            types.String `tfsdk:"language"`
	Knowledge           types.Object `tfsdk:"knowledge"`
	OpenAIRealtime      types.Object `tfsdk:"openai_realtime"`
	OpenAILive          types.Object `tfsdk:"openai_live"`
	GeminiDuplex        types.Object `tfsdk:"gemini_duplex"`
	XAIRealtime         types.Object `tfsdk:"xai_realtime"`
	ElevenLabsRealtime  types.Object `tfsdk:"elevenlabs_realtime"`
	ElevenLabsAgent     types.Object `tfsdk:"elevenlabs_agent"`
	Pipeline            types.Object `tfsdk:"pipeline"`
}

type agentFields struct {
	Name         *string `json:"name,omitempty"`
	Instructions *string `json:"instructions,omitempty"`
	Greeting     *bool   `json:"greeting,omitempty"`
}

// Terraform treats null as omitted. A configured empty string sends JSON null.
type agentTimezone string

func (z agentTimezone) MarshalJSON() ([]byte, error) {
	if z == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(z))
}

type agentSettings struct {
	Timezone *agentTimezone `json:"timezone,omitempty"`
	agentFields
	agentCallSettings
	Configuration *json.RawMessage   `json:"configuration,omitempty"`
	Idle          *agentIdleSettings `json:"idle,omitempty"`
	LiveEvents    *agentLiveEvents   `json:"liveEvents,omitempty"`
}

type agentRecord struct {
	Timezone string `json:"timezone"`
	AgentID  string `json:"agentId"`
	agentFields
	agentCallSettings
	Configuration json.RawMessage    `json:"configuration"`
	Idle          *agentIdleSettings `json:"idle"`
	LiveEvents    *agentLiveEvents   `json:"liveEvents"`
	settings      agentRuntimeConfiguration
}

func (*agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (*agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := agentRuntimeSchemas()
	maps.Copy(attributes, map[string]schema.Attribute{
		"account_id": schema.StringAttribute{
			Computed:      true,
			Description:   "에이전트를 보유한 계정 ID입니다.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"agent_id": schema.StringAttribute{
			Computed:      true,
			Description:   "에이전트 ID입니다. 번호의 착신 대상으로 지정할 수 있습니다.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"name": schema.StringAttribute{
			Required:    true,
			Description: "에이전트 이름입니다. 최대 80자입니다.",
		},
		"timezone": schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "현재 날짜와 시각을 시스템 지침에 추가할 IANA 시간대입니다. 생성 기본값은 Asia/Seoul이며 빈 문자열로 끕니다.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"instructions": schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "에이전트 지침입니다. 최대 16,000자입니다.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"greeting": schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "통화가 연결되면 에이전트가 먼저 인사할지 지정합니다.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"max_duration_seconds": schema.Int64Attribute{
			Optional:    true,
			Description: "통화 연결부터 종료까지의 최대 시간입니다. 10~7,200초를 지정합니다. 0은 제한을 해제합니다.",
		},
		"begin_message_delay_ms": schema.Int64Attribute{
			Optional:    true,
			Description: "발신 통화가 연결된 뒤 첫 인사 전 대기 시간입니다. 0~5,000밀리초를 지정합니다.",
		},
		"outbound_prewarm": schema.BoolAttribute{
			Optional:    true,
			Description: "발신 통화에 상대가 응답하기 전에 첫 인사를 준비합니다.",
		},
		"configuration": agentConfigurationSchema(),
		"transfer":      agentTransferSchema(),
		"idle":          agentIdleSchema(),
		"live_events":   agentLiveEventsSchema(),
	})
	resp.Schema = schema.Schema{
		Description: "한국AI통신 음성 에이전트를 관리합니다.",
		Attributes:  attributes,
	}
}

func (r *agentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	var ok bool
	r.client, ok = req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("프로바이더 설정 오류", "한국AI통신 API 클라이언트를 초기화할 수 없습니다.")
	}
}

func (*agentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Name.IsUnknown() {
		name := trimAPIWhitespace(config.Name.ValueString())
		if name == "" || len(utf16.Encode([]rune(name))) > 80 {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "에이전트 이름이 올바르지 않습니다.", "이름은 앞뒤 공백을 제외하고 1~80자로 입력하세요.")
		}
	}
	if !config.Timezone.IsUnknown() && !config.Timezone.IsNull() {
		zone := config.Timezone.ValueString()
		if zone != "" && zone != "UTC" {
			if _, err := time.LoadLocation(zone); err != nil || !strings.Contains(zone, "/") {
				resp.Diagnostics.AddAttributeError(path.Root("timezone"), "시간대가 올바르지 않습니다.", "Asia/Seoul 같은 IANA 시간대, UTC 또는 빈 문자열을 사용하세요.")
			}
		}
	}
	if !config.Instructions.IsUnknown() && len(utf16.Encode([]rune(config.Instructions.ValueString()))) > 16000 {
		resp.Diagnostics.AddAttributeError(path.Root("instructions"), "에이전트 지침이 너무 깁니다.", "지침은 최대 16,000자로 입력하세요.")
	}
	validateAgentConfiguration(config.Configuration, &resp.Diagnostics)
	config.validateAgentRuntime(&resp.Diagnostics)
	validateAgentTransfer(config.Transfer, &resp.Diagnostics)
	validateAgentIdle(config.Idle, &resp.Diagnostics)
	agentLiveEventsFromConfig(config.LiveEvents, &resp.Diagnostics)
	config.validateCallSettings(&resp.Diagnostics)
}

func (*agentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !req.State.Raw.IsNull() {
		var id types.String
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("agent_id"), &id)...)
		if !resp.Diagnostics.HasError() && id.IsNull() {
			resp.Diagnostics.AddError("에이전트 생성 결과를 확인해야 합니다.", pendingAgentHelp)
		}
	}
	if !resp.Diagnostics.HasError() && !req.Plan.Raw.IsNull() {
		planAgentConfiguration(ctx, req, resp)
		if resp.Diagnostics.HasError() {
			return
		}
		var plan agentModel
		resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
		validateAgentTransfer(plan.Transfer, &resp.Diagnostics)
		validateAgentIdle(plan.Idle, &resp.Diagnostics)
		validateAgentConfiguration(plan.Configuration, &resp.Diagnostics)
		plan.validateAgentRuntime(&resp.Diagnostics)
		agentLiveEventsFromConfig(plan.LiveEvents, &resp.Diagnostics)
		plan.validateCallSettings(&resp.Diagnostics)
	}
}

func (r *agentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.AccountID = types.StringValue(r.client.accountID)
	changes := plan.changesFrom(agentModel{}, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := setAgentConfiguration(plan.Configuration, nil, &changes); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("configuration"), "에이전트 실행 설정을 적용하지 못했습니다.", err.Error())
		return
	}
	if err := plan.setRuntimeChanges(nil, &changes); err != nil {
		resp.Diagnostics.AddError("에이전트 실행 설정을 적용하지 못했습니다.", err.Error())
		return
	}
	record, err := r.client.requestAgent(ctx, http.MethodPost, "", &changes)
	if isDefinitiveCreateRejection(err) {
		resp.Diagnostics.AddError("에이전트를 생성하지 못했습니다.", err.Error())
		return
	}
	if err == nil {
		if changes.Configuration == nil && (!plan.Configuration.IsNull() || plan.managesRuntime()) {
			configured, err := r.configureCreatedAgent(ctx, record, plan)
			if err != nil {
				resp.Diagnostics.AddAttributeError(path.Root("configuration"), "에이전트 실행 설정을 적용하지 못했습니다.", err.Error())
				if r.rollbackAgentCreate(ctx, record.AgentID, resp) {
					return
				}
				plan.readAgent(record)
				plan.Transfer = types.ObjectNull(agentTransferTypes)
				resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
				return
			}
			record = configured
		}
		plan.readAgent(record)
		if !plan.Transfer.IsNull() {
			if err := r.client.applyAgentTransfer(ctx, record.AgentID, plan.Transfer); err != nil {
				resp.Diagnostics.AddAttributeError(path.Root("transfer"), "상담원 전환을 적용하지 못했습니다.", err.Error())
				if r.rollbackAgentCreate(ctx, record.AgentID, resp) {
					return
				}
				plan.Transfer = types.ObjectNull(agentTransferTypes)
			}
		}
	} else {
		// 서버가 생성했을 수 있으므로 ID 없이 상태를 남겨 다음 적용에서 중복 생성을 막는다.
		plan.AgentID = types.StringNull()
		if plan.Timezone.IsUnknown() {
			plan.Timezone = types.StringNull()
		}
		if plan.Instructions.IsUnknown() {
			plan.Instructions = types.StringNull()
		}
		if plan.Greeting.IsUnknown() {
			plan.Greeting = types.BoolNull()
		}
		resp.Diagnostics.AddWarning("에이전트 생성 확인 대기", pendingAgentHelp+"\n\n"+err.Error())
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentResource) configureCreatedAgent(ctx context.Context, record agentRecord, plan agentModel) (agentRecord, error) {
	var changes agentSettings
	err := setAgentConfiguration(plan.Configuration, &record, &changes)
	if err == nil && plan.managesRuntime() {
		err = plan.setRuntimeChanges(&record, &changes)
	}
	if err != nil || changes.Configuration == nil {
		return record, err
	}
	return r.client.requestAgent(ctx, http.MethodPatch, record.AgentID, &changes)
}

func (r *agentResource) rollbackAgentCreate(ctx context.Context, id string, resp *resource.CreateResponse) bool {
	// No dependent resource receives the new agent ID until Create finishes.
	err := r.client.apiRequest(ctx, http.MethodDelete, agentPath(id), nil, nil)
	if err == nil || hasAPICode(err, http.StatusNotFound, "AGENT_NOT_FOUND") {
		return true
	}
	resp.Diagnostics.AddWarning("생성한 에이전트가 남아 있습니다.", "에이전트 ID는 Terraform 상태에 저장했습니다. "+err.Error())
	return false
}

func (r *agentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 에이전트를 보유한 계정 ID로 프로바이더를 설정하세요.")
		return
	}
	if state.AgentID.IsNull() {
		return
	}
	record, err := r.client.requestAgent(ctx, http.MethodGet, state.AgentID.ValueString(), nil)
	if hasAPICode(err, http.StatusNotFound, "AGENT_NOT_FOUND") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("에이전트를 조회하지 못했습니다.", err.Error())
		return
	}
	if !state.Idle.IsNull() && record.Idle == nil {
		resp.Diagnostics.AddAttributeError(path.Root("idle"), "무응답 처리 설정을 조회하지 못했습니다.", "API 응답에서 무응답 처리 설정을 확인하지 못했습니다.")
		return
	}
	if !state.LiveEvents.IsNull() && record.LiveEvents == nil {
		resp.Diagnostics.AddAttributeError(path.Root("live_events"), "통화 중 이벤트 설정을 조회하지 못했습니다.", "API 응답에서 통화 중 이벤트 설정을 확인하지 못했습니다.")
		return
	}
	state.readAgent(record)
	if !state.Transfer.IsNull() {
		transfer, err := r.client.requestAgentTransfer(ctx, http.MethodGet, record.AgentID, nil)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("transfer"), "상담원 전환 설정을 조회하지 못했습니다.", err.Error())
			return
		}
		state.Transfer = transfer.stateValue(state.Transfer)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *agentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 에이전트를 보유한 계정 ID로 프로바이더를 설정하세요.")
		return
	}
	if state.AgentID.IsNull() {
		resp.Diagnostics.AddError("에이전트 생성 결과를 확인해야 합니다.", pendingAgentHelp)
		return
	}
	changes := plan.changesFrom(state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.Configuration.IsNull() && !plan.Configuration.Equal(state.Configuration) {
		current, err := r.client.requestAgent(ctx, http.MethodGet, state.AgentID.ValueString(), nil)
		if err == nil {
			err = setAgentConfiguration(plan.Configuration, &current, &changes)
		}
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("configuration"), "에이전트 실행 설정을 적용하지 못했습니다.", err.Error())
			return
		}
	}
	if plan.managesRuntime() && !plan.runtimeEqual(state) {
		current, err := r.client.requestAgent(ctx, http.MethodGet, state.AgentID.ValueString(), nil)
		if err == nil {
			err = plan.setRuntimeChanges(&current, &changes)
		}
		if err != nil {
			resp.Diagnostics.AddError("에이전트 실행 설정을 적용하지 못했습니다.", err.Error())
			return
		}
	}
	if (changes != agentSettings{}) {
		if _, err := r.client.requestAgent(ctx, http.MethodPatch, state.AgentID.ValueString(), &changes); err != nil {
			resp.Diagnostics.AddError("에이전트를 수정하지 못했습니다.", err.Error())
			return
		}
	}
	if plan.Timezone.IsUnknown() {
		plan.Timezone = state.Timezone
	}
	if plan.Instructions.IsUnknown() {
		plan.Instructions = state.Instructions
	}
	if plan.Greeting.IsUnknown() {
		plan.Greeting = state.Greeting
	}
	plan.AgentID = state.AgentID
	plan.AccountID = state.AccountID
	if !plan.Transfer.IsNull() && !plan.Transfer.Equal(state.Transfer) {
		if err := r.client.applyAgentTransfer(ctx, state.AgentID.ValueString(), plan.Transfer); err != nil {
			// Keep successful agent changes and retry only the failed transfer change on the next apply.
			plan.Transfer = state.Transfer
			resp.Diagnostics.AddAttributeError(path.Root("transfer"), "상담원 전환을 적용하지 못했습니다.", err.Error())
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.AccountID.ValueString() != r.client.accountID {
		resp.Diagnostics.AddError("한국AI통신 계정이 변경되었습니다.", "이 에이전트를 보유한 계정 ID로 프로바이더를 설정하세요.")
		return
	}
	id := state.AgentID.ValueString()
	if !apiResourceIDPattern.MatchString(id) {
		resp.Diagnostics.AddError("삭제할 에이전트를 확인할 수 없습니다.", pendingAgentHelp)
		return
	}
	err := r.client.apiRequest(ctx, http.MethodDelete, agentPath(id), nil, nil)
	if err != nil && !hasAPICode(err, http.StatusNotFound, "AGENT_NOT_FOUND") {
		resp.Diagnostics.AddError("에이전트를 삭제하지 못했습니다.", err.Error())
	}
}

func (r *agentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID, id, ok := strings.Cut(req.ID, "/")
	if !ok || accountID != r.client.accountID || !apiResourceIDPattern.MatchString(id) {
		resp.Diagnostics.AddError("에이전트 가져오기 ID가 올바르지 않습니다.", "프로바이더에 설정한 계정의 <계정 ID>/<에이전트 ID>를 입력하세요.")
		return
	}
	record, err := r.client.requestAgent(ctx, http.MethodGet, id, nil)
	if err != nil {
		resp.Diagnostics.AddError("에이전트를 가져오지 못했습니다.", err.Error())
		return
	}
	state := agentModel{
		AccountID:     types.StringValue(accountID),
		Configuration: types.ObjectNull(agentConfigurationTypes),
		Transfer:      types.ObjectNull(agentTransferTypes),
		Idle:          types.ObjectNull(agentIdleTypes),
		LiveEvents:    types.ObjectNull(agentLiveEventsTypes),
	}
	state.setNullEngines()
	state.readAgent(record)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (m *agentModel) readAgent(record agentRecord) {
	m.AgentID = types.StringValue(record.AgentID)
	if trimAPIWhitespace(m.Name.ValueString()) != *record.Name {
		m.Name = types.StringValue(*record.Name)
	}
	m.Timezone = types.StringValue(record.Timezone)
	m.Instructions = types.StringPointerValue(record.Instructions)
	m.Greeting = types.BoolPointerValue(record.Greeting)
	m.readCallSettings(record.agentCallSettings)
	if !m.Configuration.IsNull() {
		m.Configuration = record.settings.stateValue(m.Configuration)
	}
	if m.managesRuntime() {
		configuration, _ := parseConfigurationMap(record.Configuration)
		m.readRuntime(configuration)
	}
	if !m.Idle.IsNull() && record.Idle != nil {
		m.Idle = record.Idle.stateValue(m.Idle)
	}
	if !m.LiveEvents.IsNull() && record.LiveEvents != nil {
		m.LiveEvents = record.LiveEvents.stateValue()
	}
}

func (m agentModel) changesFrom(previous agentModel, diags *diag.Diagnostics) agentSettings {
	var changes agentSettings
	if name := trimAPIWhitespace(m.Name.ValueString()); name != trimAPIWhitespace(previous.Name.ValueString()) {
		changes.Name = &name
	}
	if !m.Instructions.IsUnknown() && !m.Instructions.Equal(previous.Instructions) {
		changes.Instructions = m.Instructions.ValueStringPointer()
	}
	if !m.Timezone.IsUnknown() && !m.Timezone.Equal(previous.Timezone) {
		changes.Timezone = (*agentTimezone)(m.Timezone.ValueStringPointer())
	}
	changes.Greeting = changedBool(m.Greeting, previous.Greeting)
	changes.agentCallSettings = m.changedCallSettings(previous)
	if !m.Idle.IsNull() && !m.Idle.Equal(previous.Idle) {
		changes.Idle = idleSettingsFromConfig(m.Idle)
	}
	if !m.LiveEvents.IsNull() && !m.LiveEvents.Equal(previous.LiveEvents) {
		changes.LiveEvents = agentLiveEventsFromConfig(m.LiveEvents, diags)
		if changes.LiveEvents == nil && !diags.HasError() {
			diags.AddAttributeError(path.Root("live_events"), "통화 중 이벤트 설정을 적용하지 못했습니다.", "수집할 이벤트 값을 확인하세요.")
		}
	}
	return changes
}

func agentPath(id string) string {
	return "/agents/" + url.PathEscape(id)
}

func (c *client) requestAgent(ctx context.Context, method, id string, changes *agentSettings) (agentRecord, error) {
	endpoint := "/agents"
	if id != "" {
		if !apiResourceIDPattern.MatchString(id) {
			return agentRecord{}, errors.New("에이전트 ID가 올바르지 않습니다.")
		}
		endpoint = agentPath(id)
	}
	var body io.Reader
	if changes != nil {
		payload, err := json.Marshal(changes)
		if err != nil {
			return agentRecord{}, err
		}
		body = bytes.NewReader(payload)
	}
	var record agentRecord
	if err := c.apiRequest(ctx, method, endpoint, body, &record); err != nil {
		return agentRecord{}, err
	}
	if !apiResourceIDPattern.MatchString(record.AgentID) || (id != "" && record.AgentID != id) ||
		record.Name == nil || record.Instructions == nil || record.Greeting == nil {
		return agentRecord{}, errors.New("API 응답에서 에이전트의 ID와 설정을 확인하지 못했습니다.")
	}
	if len(record.Configuration) != 0 {
		if err := json.Unmarshal(record.Configuration, &record.settings); err != nil {
			return agentRecord{}, errors.New("API 응답에서 에이전트의 실행 설정을 확인하지 못했습니다.")
		}
	}
	if changes != nil && ((changes.Name != nil && *changes.Name != *record.Name) ||
		(changes.Instructions != nil && *changes.Instructions != *record.Instructions) ||
		(changes.Timezone != nil && string(*changes.Timezone) != record.Timezone) ||
		!matchesBoolOption(changes.Greeting, record.Greeting)) {
		return agentRecord{}, errors.New("API 응답의 에이전트 설정이 요청과 다릅니다.")
	}
	if changes != nil && changes.Configuration != nil {
		var requested agentRuntimeConfiguration
		if err := json.Unmarshal(*changes.Configuration, &requested); err != nil ||
			requested.agentVoiceConfiguration != record.settings.agentVoiceConfiguration ||
			(requested.Language != "" && requested.Language != record.settings.Language) {
			return agentRecord{}, errors.New("API 응답의 에이전트 실행 설정이 요청과 다릅니다.")
		}
		if requested.Knowledge != nil {
			saved := record.settings.Knowledge
			if saved == nil || !matchesBoolOption(requested.Knowledge.Enabled, saved.Enabled) || requested.Knowledge.TopK != saved.TopK {
				return agentRecord{}, errors.New("API 응답의 지식 검색 설정이 요청과 다릅니다.")
			}
		}
	}
	if changes != nil && changes.Idle != nil && !changes.Idle.matches(record.Idle) {
		return agentRecord{}, errors.New("API 응답의 무응답 처리 설정이 요청과 다릅니다.")
	}
	if changes != nil && changes.LiveEvents != nil && !changes.LiveEvents.matches(record.LiveEvents) {
		return agentRecord{}, errors.New("API 응답의 통화 중 이벤트 설정이 요청과 다릅니다.")
	}
	if changes != nil && !changes.agentCallSettings.matches(record.agentCallSettings) {
		return agentRecord{}, errors.New("API 응답의 에이전트 통화 설정이 요청과 다릅니다.")
	}
	return record, nil
}
