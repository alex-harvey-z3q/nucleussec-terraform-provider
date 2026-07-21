package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*assetDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*assetDataSource)(nil)
)

type assetDataSource struct {
	client *Client
}

type assetDataSourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	AssetInfo types.Map    `tfsdk:"asset_info"`
}

func NewAssetDataSource() datasource.DataSource {
	return &assetDataSource{}
}

func (d *assetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_asset"
}

func (d *assetDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a Nucleus asset by ID. This is read-only because most Nucleus assets are discovered and updated by ingestion workflows.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Asset ID.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project ID.",
			},
			"name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Asset name from Nucleus.",
			},
			"asset_info": schema.MapAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Additional asset metadata, coerced to string values.",
			},
		},
	}
}

func (d *assetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *Client, got %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *assetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config assetDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var asset map[string]any
	err := d.client.Get(ctx, projectPath(config.ProjectID.ValueString(), "/assets/"+url.PathEscape(config.ID.ValueString())), &asset)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read asset", err.Error())
		return
	}

	config.Name = types.StringValue(firstString(asset, "name", "asset_name", "host_name", "fqdn"))
	info := map[string]string{}
	if remoteInfo, ok := asset["asset_info"].(map[string]any); ok {
		for key, value := range remoteInfo {
			info[key] = fmt.Sprint(value)
		}
	}
	assetInfo, diags := types.MapValueFrom(ctx, types.StringType, info)
	resp.Diagnostics.Append(diags...)
	config.AssetInfo = assetInfo
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
