package streaminboundvpcpeeringconnection

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

// NewTFModelDS maps an API connection to the data source result model.
func NewTFModelDS(projectID string, sdkResp *admin.VPCPeeringConnection) *TFModelDS {
	return &TFModelDS{
		ID:                 types.StringPointerValue(sdkResp.Name),
		ProjectID:          types.StringValue(projectID),
		RequesterAccountID: types.StringPointerValue(sdkResp.RequesterAccountId),
		RequesterVpcID:     types.StringPointerValue(sdkResp.RequesterVpcId),
		AccepterVpcID:      types.StringPointerValue(sdkResp.AccepterVpcId),
		AccepterAccountID:  types.StringPointerValue(sdkResp.AccepterAccountId),
		AccepterCidr:       types.StringPointerValue(sdkResp.AccepterCidr),
		RequesterCidr:      types.StringPointerValue(sdkResp.RequesterCidr),
		CloudStatus:        types.StringPointerValue(sdkResp.CloudStatus),
		LocalStatus:        types.StringPointerValue(sdkResp.LocalStatus),
		StatusMessage:      types.StringPointerValue(sdkResp.StatusMessage),
		ExpirationTime:     types.StringPointerValue(conversion.TimePtrToStringPtr(sdkResp.ExpirationTime)),
	}
}

// NewTFModel maps an API connection to the resource model. planTimeouts is optional and
// used to preserve user-configured timeouts across create/read operations. The
// aws_peering_connection_id is filled from the API (the connection's name is the AWS
// peering connection ID): it is a matching input at create time and derived afterwards.
func NewTFModel(projectID string, sdkResp *admin.VPCPeeringConnection, planTimeouts *timeouts.Value) *TFModel {
	model := &TFModel{TFModelDS: *NewTFModelDS(projectID, sdkResp)}
	if planTimeouts != nil {
		model.Timeouts = *planTimeouts
	}
	model.AWSPeeringConnectionID = types.StringPointerValue(sdkResp.Name)
	return model
}

// NewTFModelPluralDS maps a list of API connections to the plural data source model.
func NewTFModelPluralDS(projectID, requesterAccountID string, sdkResults []admin.VPCPeeringConnection) *TFModelDSP {
	results := make([]TFModelDS, len(sdkResults))
	for i := range sdkResults {
		results[i] = *NewTFModelDS(projectID, &sdkResults[i])
	}
	return &TFModelDSP{
		ProjectID:          types.StringValue(projectID),
		RequesterAccountID: types.StringValue(requesterAccountID),
		Results:            results,
	}
}
