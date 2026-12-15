package searchdeployment_test

import (
	"encoding/json"
	"reflect"
	"strings"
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
				EncryptionAtRestProvider: types.StringValue(earProvider),
			},
		},
		{
			name:        "Auto scaling enabled with specs different from effective specs, scale-down fields in the response are ignored",
			clusterName: clusterName,
			SDKResp: &admin.ApiSearchDeploymentResponse{
				Id:        new(dummyDeploymentID),
				GroupId:   new(dummyProjectID),
				StateName: new(stateName),
				Specs: &[]admin.ApiSearchDeploymentSpec{
					{InstanceSize: "S40_HIGHCPU_NVME", NodeCount: nodeCount},
					{InstanceSize: "S30_HIGHCPU_NVME", NodeCount: nodeCount},
				},
				AutoScaling: &admin.ApiSearchAutoScaling{Compute: &admin.ApiSearchComputeAutoScaling{
					Enabled: new(true), MaxInstanceTier: new("S60"), MinInstanceTier: new("S40"), ScaleDownEnabled: new(true),
				}},
				EffectiveSpecs: &[]admin.ApiSearchDeploymentEffectiveSpec{
					{CloudProvider: new("AWS"), InstanceSize: new("S60_HIGHCPU_NVME"), NodeCount: new(nodeCount), RegionName: new("US_EAST_1"), ShardId: new("shard0")},
					{CloudProvider: new("AWS"), InstanceSize: new("S40_HIGHCPU_NVME"), NodeCount: new(nodeCount), RegionName: new("US_WEST_2"), ShardId: new("shard1")},
				},
			},
			expectedTFModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:                       types.StringValue(dummyDeploymentID),
				ClusterName:              types.StringValue(clusterName),
				ProjectID:                types.StringValue(dummyProjectID),
				StateName:                types.StringValue(stateName),
				Specs:                    tfSpecsList(t, "S40_HIGHCPU_NVME", nodeCount),
				AutoScaling:              tfAutoScaling(types.BoolValue(true), types.StringValue("S60")),
				EncryptionAtRestProvider: types.StringNull(),
			},
		},
		{
			name:        "Disabled auto scaling block maps to enabled false and null tiers",
			clusterName: clusterName,
			SDKResp: &admin.ApiSearchDeploymentResponse{
				Id:        new(dummyDeploymentID),
				GroupId:   new(dummyProjectID),
				StateName: new(stateName),
				Specs:     &[]admin.ApiSearchDeploymentSpec{{InstanceSize: instanceSize, NodeCount: nodeCount}},
				AutoScaling: &admin.ApiSearchAutoScaling{Compute: &admin.ApiSearchComputeAutoScaling{
					Enabled: new(false),
				}},
			},
			expectedTFModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:                       types.StringValue(dummyDeploymentID),
				ClusterName:              types.StringValue(clusterName),
				ProjectID:                types.StringValue(dummyProjectID),
				StateName:                types.StringValue(stateName),
				Specs:                    tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling:              tfAutoScaling(types.BoolValue(false), types.StringNull()),
				EncryptionAtRestProvider: types.StringNull(),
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
		priorState     *searchdeployment.TFSearchDeploymentRSModel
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
			name: "Auto scaling with unknown nested attributes omits them",
			tfModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:          types.StringValue(dummyDeploymentID),
				ClusterName: types.StringValue(clusterName),
				ProjectID:   types.StringValue(dummyProjectID),
				StateName:   types.StringValue(stateName),
				Specs:       tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling: types.ObjectValueMust(searchdeployment.AutoScalingObjectType.AttrTypes, map[string]attr.Value{
					"compute": types.ObjectValueMust(searchdeployment.ComputeAutoScalingObjectType.AttrTypes, map[string]attr.Value{
						"enabled":           types.BoolValue(true),
						"max_instance_tier": types.StringUnknown(),
					}),
				}),
			},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs: []admin.ApiSearchDeploymentRequestSpec{
					{InstanceSize: instanceSize, NodeCount: new(nodeCount)},
				},
				AutoScaling: &admin.ApiSearchAutoScaling{
					Compute: &admin.ApiSearchComputeAutoScaling{
						Enabled: new(true),
					},
				},
			},
		},
		{
			name: "Auto scaling with all values known",
			tfModel: &searchdeployment.TFSearchDeploymentRSModel{
				ID:          types.StringValue(dummyDeploymentID),
				ClusterName: types.StringValue(clusterName),
				ProjectID:   types.StringValue(dummyProjectID),
				StateName:   types.StringValue(stateName),
				Specs:       tfSpecsList(t, instanceSize, nodeCount),
				AutoScaling: tfAutoScaling(types.BoolValue(true), types.StringValue("S60")),
			},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs: []admin.ApiSearchDeploymentRequestSpec{{InstanceSize: instanceSize, NodeCount: new(nodeCount)}},
				AutoScaling: &admin.ApiSearchAutoScaling{Compute: &admin.ApiSearchComputeAutoScaling{
					Enabled: new(true), MaxInstanceTier: new("S60"),
				}},
			},
		},
		{
			name:       "Auto scaling block removed with state non-null sends explicit null",
			tfModel:    &searchdeployment.TFSearchDeploymentRSModel{Specs: tfSpecsList(t, instanceSize, nodeCount)},
			priorState: &searchdeployment.TFSearchDeploymentRSModel{AutoScaling: tfAutoScaling(types.BoolValue(true), types.StringValue("S60"))},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs:      []admin.ApiSearchDeploymentRequestSpec{{InstanceSize: instanceSize, NodeCount: new(nodeCount)}},
				NullFields: []string{"AutoScaling"},
			},
		},
		{
			name:       "Auto scaling null in plan and state sends no null",
			tfModel:    &searchdeployment.TFSearchDeploymentRSModel{Specs: tfSpecsList(t, instanceSize, nodeCount)},
			priorState: &searchdeployment.TFSearchDeploymentRSModel{},
			expectedSDKReq: admin.ApiSearchDeploymentRequest{
				Specs: []admin.ApiSearchDeploymentRequestSpec{{InstanceSize: instanceSize, NodeCount: new(nodeCount)}},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			apiReqResult := searchdeployment.NewSearchDeploymentReq(t.Context(), tc.tfModel, tc.priorState)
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

func tfAutoScaling(enabled types.Bool, maxTier types.String) types.Object {
	return types.ObjectValueMust(searchdeployment.AutoScalingObjectType.AttrTypes, map[string]attr.Value{
		"compute": types.ObjectValueMust(searchdeployment.ComputeAutoScalingObjectType.AttrTypes, map[string]attr.Value{
			"enabled":           enabled,
			"max_instance_tier": maxTier,
		}),
	})
}

func TestSearchDeploymentReqMarshalsExplicitNull(t *testing.T) {
	plan := &searchdeployment.TFSearchDeploymentRSModel{Specs: tfSpecsList(t, "S20_HIGHCPU_NVME", 2)}
	state := &searchdeployment.TFSearchDeploymentRSModel{AutoScaling: tfAutoScaling(types.BoolValue(true), types.StringValue("S30"))}
	req := searchdeployment.NewSearchDeploymentReq(t.Context(), plan, state)
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"autoScaling":null`) {
		t.Errorf("expected explicit autoScaling null, got %s", b)
	}
}

func TestNewTFEffectiveSpecsList(t *testing.T) {
	got, diags := searchdeployment.NewTFEffectiveSpecsList(t.Context(), []admin.ApiSearchDeploymentEffectiveSpec{
		{CloudProvider: new("AWS"), InstanceSize: new("S60_HIGHCPU_NVME"), NodeCount: new(nodeCount), RegionName: new("US_EAST_1"), ShardId: new("shard0")},
		{CloudProvider: new("AWS"), InstanceSize: new("S40_HIGHCPU_NVME"), NodeCount: new(nodeCount), RegionName: new("US_WEST_2"), ShardId: new("shard1")},
	})
	if diags.HasError() {
		t.Fatalf("unexpected errors found: %s", diags.Errors()[0].Summary())
	}
	want, diags := types.ListValueFrom(t.Context(), searchdeployment.EffectiveSpecObjectType, []searchdeployment.TFEffectiveSpecModel{
		{CloudProvider: types.StringValue("AWS"), InstanceSize: types.StringValue("S60_HIGHCPU_NVME"), NodeCount: types.Int64Value(nodeCount), RegionName: types.StringValue("US_EAST_1"), ShardID: types.StringValue("shard0")},
		{CloudProvider: types.StringValue("AWS"), InstanceSize: types.StringValue("S40_HIGHCPU_NVME"), NodeCount: types.Int64Value(nodeCount), RegionName: types.StringValue("US_WEST_2"), ShardID: types.StringValue("shard1")},
	})
	if diags.HasError() {
		t.Fatalf("unexpected errors found: %s", diags.Errors()[0].Summary())
	}
	if !got.Equal(want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}
