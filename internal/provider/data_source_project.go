package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*projectDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*projectDataSource)(nil)
)

type projectDataSource struct {
	client *Client
}

type projectDataSourceModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func NewProjectDataSource() datasource.DataSource {
	return &projectDataSource{}
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a Nucleus project by ID or exact name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Project ID.",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Exact project name.",
			},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config projectDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.ID.IsNull() && config.Name.IsNull() {
		resp.Diagnostics.AddError("Missing project lookup", "Set either `id` or `name`.")
		return
	}

	if !config.ID.IsNull() && config.ID.ValueString() != "" {
		var project map[string]any
		if err := d.client.Get(ctx, projectPath(config.ID.ValueString(), ""), &project); err != nil {
			resp.Diagnostics.AddError("Unable to read project", err.Error())
			return
		}
		config.Name = types.StringValue(firstString(project, "name", "project_name"))
		resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
		return
	}

	var projects []map[string]any
	if err := d.client.Get(ctx, "/projects", &projects); err != nil {
		resp.Diagnostics.AddError("Unable to list projects", err.Error())
		return
	}

	var matches []map[string]any
	for _, project := range projects {
		if firstString(project, "name", "project_name") == config.Name.ValueString() {
			matches = append(matches, project)
		}
	}
	if len(matches) != 1 {
		resp.Diagnostics.AddError("Project lookup failed", fmt.Sprintf("Expected exactly one project named %q, found %d.", config.Name.ValueString(), len(matches)))
		return
	}

	config.ID = types.StringValue(firstString(matches[0], "project_id", "id"))
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
