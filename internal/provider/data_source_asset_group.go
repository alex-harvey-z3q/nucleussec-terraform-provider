package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*assetGroupDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*assetGroupDataSource)(nil)
)

type assetGroupDataSource struct {
	client *Client
}

type assetGroupDataSourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	ParentID  types.String `tfsdk:"parent_id"`
}

func NewAssetGroupDataSource() datasource.DataSource {
	return &assetGroupDataSource{}
}

func (d *assetGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_asset_group"
}

func (d *assetGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a Nucleus asset group by ID or exact name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Asset group ID.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project ID.",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Exact asset group name.",
			},
			"parent_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Parent asset group ID when present.",
			},
		},
	}
}

func (d *assetGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *assetGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config assetGroupDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.ID.IsNull() && config.Name.IsNull() {
		resp.Diagnostics.AddError("Missing asset group lookup", "Set either `id` or `name`.")
		return
	}

	var group map[string]any
	if !config.ID.IsNull() && config.ID.ValueString() != "" {
		found, diags := readAssetGroupByID(ctx, d.client, config.ProjectID.ValueString(), config.ID.ValueString())
		resp.Diagnostics.Append(diags...)
		group = found
	} else {
		var groups []map[string]any
		if err := d.client.Get(ctx, projectPath(config.ProjectID.ValueString(), "/assets/groups"), &groups); err != nil {
			resp.Diagnostics.AddError("Unable to read asset groups", err.Error())
			return
		}
		for _, candidate := range groups {
			if firstString(candidate, "name", "asset_group_name", "group_name") == config.Name.ValueString() {
				if group != nil {
					resp.Diagnostics.AddError("Asset group lookup failed", fmt.Sprintf("More than one asset group named %q exists.", config.Name.ValueString()))
					return
				}
				group = candidate
			}
		}
	}

	if group == nil {
		resp.Diagnostics.AddError("Asset group not found", "No matching asset group was returned by the Nucleus API.")
		return
	}
	config.ID = types.StringValue(firstString(group, "asset_group_id", "group_id", "id"))
	config.Name = types.StringValue(firstString(group, "name", "asset_group_name", "group_name"))
	config.ParentID = types.StringValue(firstString(group, "parent_id", "parent_asset_group_id"))
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
