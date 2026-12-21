package searchdeployment

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

var _ datasource.DataSource = &searchDeploymentDS{}
var _ datasource.DataSourceWithConfigure = &searchDeploymentDS{}

func DataSource() datasource.DataSource {
	return &searchDeploymentDS{
		DataSourceName: resourceName,
	}
}

type searchDeploymentDS struct {
	config.DSCommon
}

func (d *searchDeploymentDS) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = conversion.DataSourceSchemaFromResource(ResourceSchema(ctx), &conversion.DataSourceSchemaRequest{
		RequiredFields: []string{"project_id", "cluster_name"},
		OverridenFields: map[string]schema.Attribute{
			"skip_wait_on_update":      nil,
			"delete_on_create_timeout": nil,
			"effective_specs": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Current sizes that the search deployment is actually running. When `auto_scaling` is enabled, Atlas scales each region and shard independently, so these values can differ from the baseline configured in `specs`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"cloud_provider": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Cloud service provider on which the Search Nodes are provisioned.",
						},
						"instance_size": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Hardware specification (instance size) that the Search Nodes currently run.",
						},
						"node_count": schema.Int64Attribute{
							Computed:            true,
							MarkdownDescription: "Number of Search Nodes currently running for this configuration.",
						},
						"region_name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Cloud provider region where the Search Nodes are provisioned.",
						},
						"shard_id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Shard that owns this Search Node configuration.",
						},
					},
				},
			},
		},
	})
}

func (d *searchDeploymentDS) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var searchDeploymentConfig TFSearchDeploymentDSModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &searchDeploymentConfig)...)
	if resp.Diagnostics.HasError() {
		return
	}

	connV2 := d.Client.AtlasV220261209
	projectID := searchDeploymentConfig.ProjectID.ValueString()
	clusterName := searchDeploymentConfig.ClusterName.ValueString()
	apiResp, _, err := connV2.AtlasSearchAPI.GetClusterSearchDeployment(ctx, projectID, clusterName).Execute()
	if err != nil {
		resp.Diagnostics.AddError("error getting search node information", err.Error())
		return
	}

	if IsNotFoundDeploymentResponse(apiResp) {
		resp.Diagnostics.AddError("search deployment not found",
			fmt.Sprintf("no search deployment exists for cluster %s in project %s", clusterName, projectID))
		return
	}

	newSearchDeploymentModel, diagnostics := NewTFSearchDeployment(ctx, clusterName, apiResp, nil, true)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	effectiveSpecs, effectiveDiags := newTFEffectiveSpecsList(ctx, apiResp.GetEffectiveSpecs())
	resp.Diagnostics.Append(effectiveDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	dsModel := convertToDSModel(newSearchDeploymentModel, effectiveSpecs)
	resp.Diagnostics.Append(resp.State.Set(ctx, dsModel)...)
}

func convertToDSModel(inputModel *TFSearchDeploymentRSModel, effectiveSpecs types.List) TFSearchDeploymentDSModel {
	return TFSearchDeploymentDSModel{
		ID:                       inputModel.ID,
		ClusterName:              inputModel.ClusterName,
		ProjectID:                inputModel.ProjectID,
		Specs:                    inputModel.Specs,
		AutoScaling:              inputModel.AutoScaling,
		EffectiveSpecs:           effectiveSpecs,
		StateName:                inputModel.StateName,
		EncryptionAtRestProvider: inputModel.EncryptionAtRestProvider,
	}
}
