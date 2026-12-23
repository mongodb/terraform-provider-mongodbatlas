package streaminboundvpcpeeringconnection_test

import (
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streaminboundvpcpeeringconnection"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	dummyProjectID          = "111111111111111111111111"
	dummyRequesterAccountID = "123456789012"
	dummyRequesterVpcID     = "vpc-0abc123def4567890"
	dummyConnectionID       = "pcx-0abc123def4567890"
)

func TestNewTFModelDS(t *testing.T) {
	expirationTime := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	testCases := map[string]struct {
		sdkResp         *admin.VPCPeeringConnection
		expectedTFModel *streaminboundvpcpeeringconnection.TFModelDS
	}{
		"complete SDK response": {
			sdkResp: &admin.VPCPeeringConnection{
				Name:               new(dummyConnectionID),
				RequesterAccountId: new(dummyRequesterAccountID),
				RequesterVpcId:     new(dummyRequesterVpcID),
				RequesterCidr:      new("10.0.0.0/16"),
				AccepterAccountId:  new("598128905495"),
				AccepterVpcId:      new("vpc-1a2b3c4d5e6f7g8h9"),
				AccepterCidr:       new("192.168.208.0/21"),
				CloudStatus:        new("active"),
				LocalStatus:        new("ACTIVE"),
				StatusMessage:      new(""),
				ExpirationTime:     new(expirationTime),
			},
			expectedTFModel: &streaminboundvpcpeeringconnection.TFModelDS{
				ID:                 types.StringValue(dummyConnectionID),
				ProjectID:          types.StringValue(dummyProjectID),
				RequesterAccountID: types.StringValue(dummyRequesterAccountID),
				RequesterVpcID:     types.StringValue(dummyRequesterVpcID),
				AccepterVpcID:      types.StringValue("vpc-1a2b3c4d5e6f7g8h9"),
				AccepterAccountID:  types.StringValue("598128905495"),
				AccepterCidr:       types.StringValue("192.168.208.0/21"),
				RequesterCidr:      types.StringValue("10.0.0.0/16"),
				CloudStatus:        types.StringValue("active"),
				LocalStatus:        types.StringValue("ACTIVE"),
				StatusMessage:      types.StringValue(""),
				ExpirationTime:     types.StringValue("2027-01-02T03:04:05Z"),
			},
		},
		"minimal SDK response with nil fields": {
			sdkResp: &admin.VPCPeeringConnection{},
			expectedTFModel: &streaminboundvpcpeeringconnection.TFModelDS{
				ID:                 types.StringNull(),
				ProjectID:          types.StringValue(dummyProjectID),
				RequesterAccountID: types.StringNull(),
				RequesterVpcID:     types.StringNull(),
				AccepterVpcID:      types.StringNull(),
				AccepterAccountID:  types.StringNull(),
				AccepterCidr:       types.StringNull(),
				RequesterCidr:      types.StringNull(),
				CloudStatus:        types.StringNull(),
				LocalStatus:        types.StringNull(),
				StatusMessage:      types.StringNull(),
				ExpirationTime:     types.StringNull(),
			},
		},
	}

	for testName, tc := range testCases {
		t.Run(testName, func(t *testing.T) {
			resultModel := streaminboundvpcpeeringconnection.NewTFModelDS(dummyProjectID, tc.sdkResp)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestNewTFModelPluralDS(t *testing.T) {
	sdkResults := []admin.VPCPeeringConnection{
		{Name: new("pcx-first"), CloudStatus: new("active")},
		{Name: new("pcx-second"), CloudStatus: new("pending-acceptance")},
	}
	resultModel := streaminboundvpcpeeringconnection.NewTFModelPluralDS(dummyProjectID, dummyRequesterAccountID, sdkResults)

	require.NotNil(t, resultModel)
	assert.Equal(t, types.StringValue(dummyProjectID), resultModel.ProjectID)
	assert.Equal(t, types.StringValue(dummyRequesterAccountID), resultModel.RequesterAccountID)
	require.Len(t, resultModel.Results, 2)
	assert.Equal(t, types.StringValue("pcx-first"), resultModel.Results[0].ID)
	assert.Equal(t, types.StringValue("active"), resultModel.Results[0].CloudStatus)
	assert.Equal(t, types.StringValue("pcx-second"), resultModel.Results[1].ID)
	assert.Equal(t, types.StringValue(dummyProjectID), resultModel.Results[1].ProjectID)

	emptyModel := streaminboundvpcpeeringconnection.NewTFModelPluralDS(dummyProjectID, dummyRequesterAccountID, nil)
	require.NotNil(t, emptyModel)
	assert.Empty(t, emptyModel.Results)
}

// TestNewTFModelCustomTimeoutsOverrideDefault verifies that user-configured timeouts are
// preserved in state and override the defaults when waiting for discovery and activation.
func TestNewTFModelCustomTimeoutsOverrideDefault(t *testing.T) {
	customCreateTimeout := 2 * time.Hour
	customDeleteTimeout := 15 * time.Minute

	userConfiguredTimeouts := timeouts.Value{
		Object: types.ObjectValueMust(
			map[string]attr.Type{
				"create": types.StringType,
				"delete": types.StringType,
			},
			map[string]attr.Value{
				"create": types.StringValue("2h"),
				"delete": types.StringValue("15m"),
			},
		),
	}

	sdkResp := &admin.VPCPeeringConnection{
		Name:        new(dummyConnectionID),
		CloudStatus: new(streaminboundvpcpeeringconnection.CloudStatusActive),
	}

	resultModel := streaminboundvpcpeeringconnection.NewTFModel(dummyProjectID, sdkResp, &userConfiguredTimeouts)
	require.NotNil(t, resultModel)
	assert.Equal(t, userConfiguredTimeouts, resultModel.Timeouts)
	assert.Equal(t, dummyConnectionID, resultModel.AWSPeeringConnectionID.ValueString(), "the aws_peering_connection_id must be filled from the API connection name")

	createTimeout, diags := resultModel.Timeouts.Create(t.Context(), streaminboundvpcpeeringconnection.DefaultCreateTimeout)
	require.False(t, diags.HasError())
	assert.Equal(t, customCreateTimeout, createTimeout, "user-configured create timeout (2h) should override default (1h)")

	deleteTimeout, diags := resultModel.Timeouts.Delete(t.Context(), streaminboundvpcpeeringconnection.DefaultDeleteTimeout)
	require.False(t, diags.HasError())
	assert.Equal(t, customDeleteTimeout, deleteTimeout, "user-configured delete timeout (15m) should override default (30m)")
}

// TestTimeoutDefaults verifies the create and delete timeout defaults used when the
// configuration does not customize them.
func TestTimeoutDefaults(t *testing.T) {
	assert.Equal(t, 1*time.Hour, streaminboundvpcpeeringconnection.DefaultCreateTimeout)
	assert.Equal(t, 30*time.Minute, streaminboundvpcpeeringconnection.DefaultDeleteTimeout)

	defaultTimeouts := timeouts.Value{
		Object: types.ObjectValueMust(
			map[string]attr.Type{
				"create": types.StringType,
				"delete": types.StringType,
			},
			map[string]attr.Value{
				"create": types.StringNull(),
				"delete": types.StringNull(),
			},
		),
	}
	createTimeout, diags := defaultTimeouts.Create(t.Context(), streaminboundvpcpeeringconnection.DefaultCreateTimeout)
	require.False(t, diags.HasError())
	assert.Equal(t, streaminboundvpcpeeringconnection.DefaultCreateTimeout, createTimeout)

	deleteTimeout, diags := defaultTimeouts.Delete(t.Context(), streaminboundvpcpeeringconnection.DefaultDeleteTimeout)
	require.False(t, diags.HasError())
	assert.Equal(t, streaminboundvpcpeeringconnection.DefaultDeleteTimeout, deleteTimeout)
}
