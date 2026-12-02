package searchdeployment_test

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/searchdeployment"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

type sdkToTFModelTestCase struct {
	SDKResp         *admin.ApiSearchDeploymentResponse
	expectedTFModel *searchdeployment.TFSearchDeploymentRSModel
	name            string
	clusterName     string
}

const (
	dummyDeploymentID = "111111111111111111111111"
	dummyProjectID    = "222222222222222222222222"
	stateName         = "IDLE"
	clusterName       = "Cluster0"
	instanceSize      = "S20_HIGHCPU_NVME"
	nodeCount         = 2
	earProvider       = "AWS"
)

func TestSearchDeploymentSDKToTFModel(t *testing.T) {
	testCases := []sdkToTFModelTestCase{
		{
			name:        "Complete SDK response",
			clusterName: clusterName,
			SDKResp: &admin.ApiSearchDeploymentResponse{
				Id:        new(dummyDeploymentID),
				GroupId:   new(dummyProjectID),
				StateName: new(stateName),
				Specs: &[]admin.ApiSearchDeploymentSpec{
					{
						InstanceSize: instanceSize,
						NodeCount:    nodeCount,
					},
				},
				EncryptionAtRestProvider: new(earProvider),
			},
			expectedTFModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:                       types.StringValue(dummyDeploymentID),
				ClusterName:              types.StringValue(clusterName),
				ProjectID:                types.StringValue(dummyProjectID),
				StateName:                types.StringValue(stateName),
				Specs:                    tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling:              types.ObjectNull(searchdeployment.AutoScalingObjectType.AttrTypes),
				EffectiveSpecs:           tfEffectiveSpecsList(t, []searchdeployment.TFEffectiveSpecModel{}),
				EncryptionAtRestProvider: types.StringValue(earProvider),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resultModel, diags := searchdeployment.NewTFSearchDeployment(t.Context(), tc.clusterName, tc.SDKResp, nil, false)
			if diags.HasError() {
				t.Errorf("unexpected errors found: %s", diags.Errors()[0].Summary())
			}
			if !reflect.DeepEqual(resultModel, tc.expectedTFModel) {
				t.Errorf("created terraform model did not match expected output")
			}
		})
	}
}

func TestSearchDeploymentTFModelToSDK(t *testing.T) {
	testCases := []struct {
		name           string
		tfModel        *searchdeployment.TFSearchDeploymentRSModel
		expectedSDKReq admin.ApiSearchDeploymentRequest
	}{
		{
			name: "Complete TF state",
			tfModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:          types.StringValue(dummyDeploymentID),
				ClusterName: types.StringValue(clusterName),
				ProjectID:   types.StringValue(dummyProjectID),
				StateName:   types.StringValue(stateName),
				Specs:       tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling: types.ObjectNull(searchdeployment.AutoScalingObjectType.AttrTypes),
			},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs: []admin.ApiSearchDeploymentRequestSpec{
					{
						InstanceSize: instanceSize,
						NodeCount:    new(nodeCount),
					},
				},
			},
		},
		{
			name: "Auto scaling with unknown leaves omits them",
			tfModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:          types.StringValue(dummyDeploymentID),
				ClusterName: types.StringValue(clusterName),
				ProjectID:   types.StringValue(dummyProjectID),
				StateName:   types.StringValue(stateName),
				Specs:       tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling: types.ObjectValueMust(searchdeployment.AutoScalingObjectType.AttrTypes, map[string]attr.Value{
					"compute": types.ObjectValueMust(searchdeployment.ComputeAutoScalingObjectType.AttrTypes, map[string]attr.Value{
						"enabled":            types.BoolValue(true),
						"max_instance_tier":  types.StringValue("S40"),
						"min_instance_tier":  types.StringUnknown(),
						"scale_down_enabled": types.BoolUnknown(),
					}),
				}),
			},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs: []admin.ApiSearchDeploymentRequestSpec{
					{InstanceSize: instanceSize, NodeCount: new(nodeCount)},
				},
				AutoScaling: &admin.ApiSearchAutoScaling{
					Compute: &admin.ApiSearchComputeAutoScaling{
						Enabled:         new(true),
						MaxInstanceTier: new("S40"),
					},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			apiReqResult := searchdeployment.NewSearchDeploymentReq(t.Context(), tc.tfModel)
			if !reflect.DeepEqual(apiReqResult, tc.expectedSDKReq) {
				t.Errorf("created sdk model did not match expected output")
			}
		})
	}
}

func tfSpecsList(t *testing.T, instanceSize string, nodeCount int64) basetypes.ListValue {
	t.Helper()
	tfSpecsList, diags := types.ListValueFrom(t.Context(), searchdeployment.SpecObjectType, []searchdeployment.TFSearchNodeSpecModel{
		{
			InstanceSize: types.StringValue(instanceSize),
			NodeCount:    types.Int64Value(nodeCount),
		},
	})
	if diags.HasError() {
		t.Errorf("failed to create terraform spec lists model: %s", diags.Errors()[0].Summary())
	}
	return tfSpecsList
}

func tfEffectiveSpecsList(t *testing.T, effectiveSpecs []searchdeployment.TFEffectiveSpecModel) basetypes.ListValue {
	t.Helper()
	tfEffectiveSpecsList, diags := types.ListValueFrom(t.Context(), searchdeployment.EffectiveSpecObjectType, effectiveSpecs)
	if diags.HasError() {
		t.Errorf("failed to create terraform effective specs list model: %s", diags.Errors()[0].Summary())
	}
	return tfEffectiveSpecsList
}
