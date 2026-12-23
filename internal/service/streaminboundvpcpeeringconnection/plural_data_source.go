package streaminboundvpcpeeringconnection

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

var _ datasource.DataSource = &pluralDS{}
var _ datasource.DataSourceWithConfigure = &pluralDS{}

func PluralDataSource() datasource.DataSource {
	return &pluralDS{
		DataSourceName: fmt.Sprintf("%ss", resourceName),
	}
}

type pluralDS struct {
	config.DSCommon
}

func (d *pluralDS) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = conversion.PluralDataSourceSchemaFromResource(ResourceSchema(ctx), &conversion.PluralDataSourceSchemaRequest{
		RequiredFields: []string{"project_id", "requester_account_id"},
		// aws_peering_connection_id is a user-managed matching input of the resource, not
		// API data, so the plural data source does not expose it.
		OverridenFields:    map[string]dsschema.Attribute{"aws_peering_connection_id": nil},
		OverrideResultsDoc: "List of inbound VPC peering connections that the requester account sent toward the project's Atlas VPC.",
	})
}

func (d *pluralDS) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var tfModel TFModelDSP
	resp.Diagnostics.Append(req.Config.Get(ctx, &tfModel)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := tfModel.ProjectID.ValueString()
	requesterAccountID := tfModel.RequesterAccountID.ValueString()
	api := d.Client.AtlasV2.StreamsAPI

	connections, _, err := listConnections(ctx, api, projectID, requesterAccountID)
	if err != nil {
		resp.Diagnostics.AddError("error fetching results", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, NewTFModelPluralDS(projectID, requesterAccountID, connections))...)
}
