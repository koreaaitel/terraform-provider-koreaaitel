package provider

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type koreaaitelProvider struct {
	version    string
	apiBaseURL string
}

type providerModel struct {
	AccountID types.String `tfsdk:"account_id"`
	APIKey    types.String `tfsdk:"api_key"`
}

func New(version, apiBaseURL string) func() provider.Provider {
	return func() provider.Provider {
		return &koreaaitelProvider{version: version, apiBaseURL: apiBaseURL}
	}
}

func (p *koreaaitelProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "koreaaitel"
	resp.Version = p.version
}

func (p *koreaaitelProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "한국AI통신 계정의 전화번호, 에이전트, 콜 플로우를 관리합니다.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{
				Optional:    true,
				Description: "한국AI통신 계정 ID입니다. 생략하면 KOREAAITEL_ACCOUNT_ID 환경변수를 사용합니다.",
			},
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "한국AI통신 API 키입니다. 생략하면 KOREAAITEL_API_KEY 환경변수를 사용합니다. 설정에서 직접 전달할 때는 일회성(ephemeral) 입력 변수를 사용하세요.",
			},
		},
	}
}

func (p *koreaaitelProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.AccountID.IsUnknown() || config.APIKey.IsUnknown() {
		resp.Diagnostics.AddError("한국AI통신 계정 ID 또는 API 키가 아직 정해지지 않았습니다.", "terraform plan을 실행하기 전에 계정 ID와 API 키를 전달하세요.")
		return
	}

	accountID := configValue(config.AccountID, "KOREAAITEL_ACCOUNT_ID")
	apiKey := configValue(config.APIKey, "KOREAAITEL_API_KEY")
	if accountID == "" {
		resp.Diagnostics.AddError("한국AI통신 계정 ID가 없습니다.", "account_id 또는 KOREAAITEL_ACCOUNT_ID 환경변수에 계정 ID를 지정하세요.")
	}
	if apiKey == "" {
		resp.Diagnostics.AddError("한국AI통신 API 키가 없습니다.", "일회성 입력 변수로 api_key를 지정하거나 KOREAAITEL_API_KEY 환경변수를 설정하세요.")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	apiClient := &client{
		baseURL:   p.apiBaseURL,
		accountID: accountID,
		apiKey:    apiKey,
		http: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	resp.ResourceData = apiClient
	resp.DataSourceData = apiClient
}

func configValue(value types.String, environment string) string {
	if value.IsNull() {
		return strings.TrimSpace(os.Getenv(environment))
	}
	return strings.TrimSpace(value.ValueString())
}

func (*koreaaitelProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &phoneNumberResource{} },
		func() resource.Resource { return &agentResource{} },
		func() resource.Resource { return &agentKnowledgeDocumentResource{} },
		func() resource.Resource { return &callFlowResource{} },
	}
}

func (*koreaaitelProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &agentDataSource{} },
		func() datasource.DataSource { return &agentVoiceDataSource{} },
	}
}
