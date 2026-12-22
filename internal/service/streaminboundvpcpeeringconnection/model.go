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

// NewTFModel maps an API connection to the resource model. planTimeouts and
// awsPeeringConnectionID are optional: the timeout value is preserved across create/read
// operations, and the connection ID is a user-managed matching input (not API data).
func NewTFModel(projectID string, sdkResp *admin.VPCPeeringConnection, planTimeouts *timeouts.Value, awsPeeringConnectionID string) *TFModel {
	model := &TFModel{TFModelDS: *NewTFModelDS(projectID, sdkResp)}
	if planTimeouts != nil {
		model.Timeouts = *planTimeouts
	}
	model.AWSPeeringConnectionID = types.StringPointerValue(nilIfEmpty(awsPeeringConnectionID))
	return model
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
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
