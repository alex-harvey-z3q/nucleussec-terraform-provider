package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*assetGroupResource)(nil)
	_ resource.ResourceWithConfigure   = (*assetGroupResource)(nil)
	_ resource.ResourceWithImportState = (*assetGroupResource)(nil)
)

type assetGroupResource struct {
	client *Client
}

type assetGroupModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	ParentID  types.String `tfsdk:"parent_id"`
}

func NewAssetGroupResource() resource.Resource {
	return &assetGroupResource{}
}

func (r *assetGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_asset_group"
}

func (r *assetGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Nucleus asset group. Asset groups are a good Terraform fit because they are durable project configuration used for organization, access control, automation, and reporting.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Nucleus asset group ID.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nucleus project ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Asset group name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"parent_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Optional parent asset group ID for nested group structures. The Nucleus API may name this field differently in some tenants; verify against your tenant Swagger before relying on nested groups.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *assetGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *Client, got %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *assetGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan assetGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]any{"name": plan.Name.ValueString()}
	if !plan.ParentID.IsNull() && !plan.ParentID.IsUnknown() && plan.ParentID.ValueString() != "" {
		payload["parent_id"] = plan.ParentID.ValueString()
	}

	var result map[string]any
	err := r.client.Post(ctx, projectPath(plan.ProjectID.ValueString(), "/assets/groups"), payload, &result)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create asset group", err.Error())
		return
	}

	id := firstString(result, "asset_group_id", "group_id", "id")
	if id == "" {
		resp.Diagnostics.AddError("Unable to determine asset group ID", "The create response did not include `asset_group_id`, `group_id`, or `id`.")
		return
	}
	plan.ID = types.StringValue(id)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *assetGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state assetGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	group, diags := readAssetGroupByID(ctx, r.client, state.ProjectID.ValueString(), state.ID.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if group == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	if name := firstString(group, "name", "asset_group_name", "group_name"); name != "" {
		state.Name = types.StringValue(name)
	}
	if parent := firstString(group, "parent_id", "parent_asset_group_id"); parent != "" {
		state.ParentID = types.StringValue(parent)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *assetGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan assetGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Public API docs list create/read/delete for asset groups, but no update
	// endpoint. Keep identity stable only when the remote API already allows
	// update in a tenant-specific Swagger.
	payload := map[string]any{
		"asset_group_id": plan.ID.ValueString(),
		"name":           plan.Name.ValueString(),
	}
	if !plan.ParentID.IsNull() && !plan.ParentID.IsUnknown() && plan.ParentID.ValueString() != "" {
		payload["parent_id"] = plan.ParentID.ValueString()
	}

	var result map[string]any
	err := r.client.Put(ctx, projectPath(plan.ProjectID.ValueString(), "/assets/groups"), payload, &result)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update asset group",
			"The public Nucleus API docs do not advertise an asset-group update endpoint. If your tenant does not support PUT /projects/{project_id}/assets/groups, change this resource by replacing it instead. API error: "+err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *assetGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state assetGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]any{"asset_group_id": state.ID.ValueString()}
	var result map[string]any
	err := r.client.Delete(ctx, projectPath(state.ProjectID.ValueString(), "/assets/groups"), payload, &result)
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete asset group", err.Error())
	}
}

func (r *assetGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, groupID, ok := splitTwoPartID(req.ID)
	if !ok {
		resp.Diagnostics.AddError("Invalid import ID", "Use `project_id:asset_group_id`.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), groupID)...)
}

func readAssetGroupByID(ctx context.Context, client *Client, projectID, groupID string) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	var groups []map[string]any
	if err := client.Get(ctx, projectPath(projectID, "/assets/groups"), &groups); err != nil {
		diags.AddError("Unable to read asset groups", err.Error())
		return nil, diags
	}
	for _, group := range groups {
		if firstString(group, "asset_group_id", "group_id", "id") == groupID {
			return group, diags
		}
	}
	return nil, diags
}
