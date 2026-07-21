package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*assetMetadataResource)(nil)
	_ resource.ResourceWithConfigure   = (*assetMetadataResource)(nil)
	_ resource.ResourceWithImportState = (*assetMetadataResource)(nil)
)

type assetMetadataResource struct {
	client *Client
}

type assetMetadataModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	AssetID   types.String `tfsdk:"asset_id"`
	Metadata  types.Map    `tfsdk:"metadata"`
}

func NewAssetMetadataResource() resource.Resource {
	return &assetMetadataResource{}
}

func (r *assetMetadataResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_asset_metadata"
}

func (r *assetMetadataResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Terraform-owned overlay of metadata keys on an existing Nucleus asset. This resource does not own the asset lifecycle.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Composite ID in the form `project_id:asset_id`.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nucleus project ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"asset_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Existing Nucleus asset ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"metadata": schema.MapAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Metadata keys and values to manage under the asset's `asset_info` payload.",
			},
		},
	}
}

func (r *assetMetadataResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *assetMetadataResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan assetMetadataModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.StringValue(plan.ProjectID.ValueString() + ":" + plan.AssetID.ValueString())
	if !r.writeMetadata(ctx, &plan, resp.Diagnostics.AddError) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *assetMetadataResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state assetMetadataModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var asset map[string]any
	err := r.client.Get(ctx, projectPath(state.ProjectID.ValueString(), "/assets/"+state.AssetID.ValueString()), &asset)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read asset", err.Error())
		return
	}

	remoteInfo, _ := asset["asset_info"].(map[string]any)
	var desired map[string]string
	resp.Diagnostics.Append(state.Metadata.ElementsAs(ctx, &desired, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	refreshed := make(map[string]string, len(desired))
	for key := range desired {
		if value, ok := remoteInfo[key]; ok {
			refreshed[key] = fmt.Sprint(value)
		} else {
			refreshed[key] = ""
		}
	}
	metadata, diags := types.MapValueFrom(ctx, types.StringType, refreshed)
	resp.Diagnostics.Append(diags...)
	state.Metadata = metadata
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *assetMetadataResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan assetMetadataModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.StringValue(plan.ProjectID.ValueString() + ":" + plan.AssetID.ValueString())
	if !r.writeMetadata(ctx, &plan, resp.Diagnostics.AddError) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *assetMetadataResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state assetMetadataModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var metadata map[string]string
	resp.Diagnostics.Append(state.Metadata.ElementsAs(ctx, &metadata, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cleared := make(map[string]string, len(metadata))
	for key := range metadata {
		cleared[key] = ""
	}
	state.Metadata, _ = types.MapValueFrom(ctx, types.StringType, cleared)
	r.writeMetadata(ctx, &state, resp.Diagnostics.AddError)
}

func (r *assetMetadataResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, assetID, ok := splitTwoPartID(req.ID)
	if !ok {
		resp.Diagnostics.AddError("Invalid import ID", "Use `project_id:asset_id`.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("asset_id"), assetID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *assetMetadataResource) writeMetadata(ctx context.Context, plan *assetMetadataModel, addError func(string, string)) bool {
	var metadata map[string]string
	diags := plan.Metadata.ElementsAs(ctx, &metadata, false)
	if diags.HasError() {
		addError("Invalid metadata", diags.Errors()[0].Detail())
		return false
	}

	payload := map[string]any{"asset_info": metadata}
	var result map[string]any
	err := r.client.Put(ctx, projectPath(plan.ProjectID.ValueString(), "/assets/"+url.PathEscape(plan.AssetID.ValueString())), payload, &result)
	if err != nil {
		addError("Unable to update asset metadata", err.Error())
		return false
	}
	return true
}
