package cloudprovideraccess_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/cloudprovideraccess"
	"github.com/stretchr/testify/assert"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

func TestFeatureToSchema(t *testing.T) {
	testCases := map[string]struct {
		featureUsage *admin.CloudProviderAccessFeatureUsage
		expected     map[string]any
	}{
		"export snapshot": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("EXPORT_SNAPSHOT"),
				FeatureId: &admin.BaseCloudProviderAccessFeatureUsageFeatureId{
					GroupId:        admin.PtrString("6b1a87cf9f6040940b85e94b"),
					ExportBucketId: admin.PtrString("6b1a880639ffa084be2d3a2a"),
				},
			},
			expected: map[string]any{
				"feature_type": "EXPORT_SNAPSHOT",
				"feature_id": map[string]any{
					"project_id":          "6b1a87cf9f6040940b85e94b",
					"export_bucket_id":    "6b1a880639ffa084be2d3a2a",
					"bucket_name":         "",
					"name":                "",
					"config_id":           "",
					"sink_name":           "",
					"private_endpoint_id": "",
				},
			},
		},
		"log integration": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("ATLAS_LOG_INTEGRATION"),
				FeatureId: &admin.BaseCloudProviderAccessFeatureUsageFeatureId{
					GroupId:  admin.PtrString("6b1a87cf9f6040940b85e94b"),
					ConfigId: admin.PtrString("6b1a880768b2aa66c5956b0b"),
					SinkName: admin.PtrString("atlas-logs-0b85e94b"),
				},
			},
			expected: map[string]any{
				"feature_type": "ATLAS_LOG_INTEGRATION",
				"feature_id": map[string]any{
					"project_id":          "6b1a87cf9f6040940b85e94b",
					"config_id":           "6b1a880768b2aa66c5956b0b",
					"sink_name":           "atlas-logs-0b85e94b",
					"bucket_name":         "",
					"name":                "",
					"export_bucket_id":    "",
					"private_endpoint_id": "",
				},
			},
		},
		"data lake": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("ATLAS_DATA_LAKE"),
				FeatureId: &admin.BaseCloudProviderAccessFeatureUsageFeatureId{
					GroupId: admin.PtrString("6b1a87cf9f6040940b85e94b"),
					Name:    admin.PtrString("cpa-feature-usages-lake"),
				},
			},
			expected: map[string]any{
				"feature_type": "ATLAS_DATA_LAKE",
				"feature_id": map[string]any{
					"project_id":          "6b1a87cf9f6040940b85e94b",
					"name":                "cpa-feature-usages-lake",
					"bucket_name":         "",
					"config_id":           "",
					"sink_name":           "",
					"export_bucket_id":    "",
					"private_endpoint_id": "",
				},
			},
		},
		"push based log export": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("PUSH_BASED_LOG_EXPORT"),
				FeatureId: &admin.BaseCloudProviderAccessFeatureUsageFeatureId{
					GroupId:    admin.PtrString("6b1a87cf9f6040940b85e94b"),
					BucketName: admin.PtrString("my-bucket"),
				},
			},
			expected: map[string]any{
				"feature_type": "PUSH_BASED_LOG_EXPORT",
				"feature_id": map[string]any{
					"project_id":          "6b1a87cf9f6040940b85e94b",
					"bucket_name":         "my-bucket",
					"name":                "",
					"config_id":           "",
					"sink_name":           "",
					"export_bucket_id":    "",
					"private_endpoint_id": "",
				},
			},
		},
		"object storage private endpoint": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("OBJECT_STORAGE_PRIVATE_ENDPOINT"),
				FeatureId: &admin.BaseCloudProviderAccessFeatureUsageFeatureId{
					GroupId:           admin.PtrString("6b1a87cf9f6040940b85e94b"),
					PrivateEndpointId: admin.PtrString("6b1a880768b2aa66c5956b1c"),
				},
			},
			expected: map[string]any{
				"feature_type": "OBJECT_STORAGE_PRIVATE_ENDPOINT",
				"feature_id": map[string]any{
					"project_id":          "6b1a87cf9f6040940b85e94b",
					"private_endpoint_id": "6b1a880768b2aa66c5956b1c",
					"bucket_name":         "",
					"name":                "",
					"config_id":           "",
					"sink_name":           "",
					"export_bucket_id":    "",
				},
			},
		},
		"no feature id": {
			featureUsage: &admin.CloudProviderAccessFeatureUsage{
				FeatureType: admin.PtrString("ENCRYPTION_AT_REST"),
			},
			expected: map[string]any{
				"feature_type": "ENCRYPTION_AT_REST",
				"feature_id": map[string]any{
					"project_id":          "",
					"bucket_name":         "",
					"name":                "",
					"config_id":           "",
					"sink_name":           "",
					"export_bucket_id":    "",
					"private_endpoint_id": "",
				},
			},
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, cloudprovideraccess.FeatureToSchema(*tc.featureUsage))
		})
	}
}
