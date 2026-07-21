package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = (*nucleusProvider)(nil)

type nucleusProvider struct {
	version string
}

type nucleusProviderModel struct {
	BaseURL types.String `tfsdk:"base_url"`
	APIKey  types.String `tfsdk:"api_key"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &nucleusProvider{version: version}
	}
}

func (p *nucleusProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "nucleussec"
	resp.Version = p.version
}

func (p *nucleusProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Terraform provider for the declarative subset of the Nucleus Security API.",
		Attributes: map[string]schema.Attribute{
			"base_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Nucleus API base URL, for example `https://nucleus-us1.nucleussec.com/nucleus/api`. Can also be set with `NUCLEUS_BASE_URL`.",
			},
			"api_key": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Nucleus API key. Can also be set with `NUCLEUS_API_KEY`.",
			},
		},
	}
}

func (p *nucleusProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config nucleusProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	baseURL := os.Getenv("NUCLEUS_BASE_URL")
	apiKey := os.Getenv("NUCLEUS_API_KEY")

	if !config.BaseURL.IsNull() && !config.BaseURL.IsUnknown() {
		baseURL = config.BaseURL.ValueString()
	}
	if !config.APIKey.IsNull() && !config.APIKey.IsUnknown() {
		apiKey = config.APIKey.ValueString()
	}

	client, err := NewClient(baseURL, apiKey)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("base_url"), "Unable to configure Nucleus client", err.Error())
		return
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *nucleusProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewAssetGroupResource,
		NewAssetMetadataResource,
	}
}

func (p *nucleusProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewProjectDataSource,
		NewAssetDataSource,
		NewAssetGroupDataSource,
	}
}
