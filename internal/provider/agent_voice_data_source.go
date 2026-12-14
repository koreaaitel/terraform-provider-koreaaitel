package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var agentVoiceProviders = []string{"elevenlabs", "cartesia", "google", "typecast"}

type agentVoiceDataSource struct {
	client *client
}

type agentVoiceDataSourceModel struct {
	Provider    types.String `tfsdk:"voice_provider"`
	Name        types.String `tfsdk:"name"`
	ID          types.String `tfsdk:"id"`
	Model       types.String `tfsdk:"model"`
	Description types.String `tfsdk:"description"`
	IsCustom    types.Bool   `tfsdk:"is_custom"`
}

type agentVoice struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsCustom    bool   `json:"isCustom"`
}

func (*agentVoiceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_voice"
}

func (*agentVoiceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "에이전트에 쓸 수 있는 음성을 이름으로 찾아 음성 ID를 돌려줍니다. 기본 제공 음성과 계정에서 복제한 음성을 찾습니다.",
		Attributes: map[string]schema.Attribute{
			"voice_provider": schema.StringAttribute{Required: true, Description: "음성 제공자입니다. elevenlabs, cartesia, google, typecast 중 하나입니다."},
			"name":           schema.StringAttribute{Required: true, Description: "찾을 음성의 정확한 이름입니다."},
			"id":             schema.StringAttribute{Computed: true, Description: "음성 ID입니다. 엔진 블록의 voice 또는 tts.voice에 지정합니다."},
			"model":          schema.StringAttribute{Computed: true, Description: "이 음성의 기본 TTS 모델입니다."},
			"description":    schema.StringAttribute{Computed: true, Description: "음성 설명입니다."},
			"is_custom":      schema.BoolAttribute{Computed: true, Description: "계정에서 복제한 음성이면 true입니다."},
		},
	}
}

func (d *agentVoiceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (*agentVoiceDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var config agentVoiceDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Provider.IsNull() && !config.Provider.IsUnknown() && !slices.Contains(agentVoiceProviders, config.Provider.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("voice_provider"), "지원하지 않는 음성 제공자입니다.", "elevenlabs, cartesia, google, typecast 중 하나를 입력하세요.")
	}
	if !config.Name.IsNull() && !config.Name.IsUnknown() && trimAPIWhitespace(config.Name.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "음성 이름이 비어 있습니다.", "찾을 음성의 정확한 이름을 입력하세요.")
	}
}

func (d *agentVoiceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config agentVoiceDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	voice, err := d.client.findAgentVoice(ctx, config.Provider.ValueString(), config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "음성을 찾지 못했습니다.", err.Error())
		return
	}
	config.ID = types.StringValue(voice.ID)
	config.Model = types.StringValue(voice.Model)
	config.Description = types.StringValue(voice.Description)
	config.IsCustom = types.BoolValue(voice.IsCustom)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func (c *client) findAgentVoice(ctx context.Context, provider, name string) (agentVoice, error) {
	endpoint := "/agents/voices"
	if provider == "typecast" {
		// Typecast has a large catalog that the API only returns through search.
		endpoint += "?" + url.Values{"provider": {provider}, "q": {name}, "pageSize": {"100"}}.Encode()
	}
	var voices struct {
		Data []agentVoice `json:"data"`
	}
	if err := c.apiRequest(ctx, http.MethodGet, endpoint, nil, &voices); err != nil {
		return agentVoice{}, err
	}
	if voices.Data == nil {
		return agentVoice{}, errors.New("API 응답에서 음성 목록을 확인하지 못했습니다.")
	}
	var match *agentVoice
	for i, voice := range voices.Data {
		if voice.Provider != provider || voice.Name != name {
			continue
		}
		if match != nil {
			return agentVoice{}, fmt.Errorf("%s 음성 중 %q 이름이 여러 개 있습니다. 음성 ID를 직접 지정하세요.", provider, name)
		}
		match = &voices.Data[i]
	}
	if match == nil || match.ID == "" {
		return agentVoice{}, fmt.Errorf("%s 음성 중 %q 이름을 찾을 수 없습니다. 콘솔의 목소리 목록에서 정확한 이름을 확인하세요.", provider, name)
	}
	return *match, nil
}
