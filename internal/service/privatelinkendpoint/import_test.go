package privatelinkendpoint_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
	"go.mongodb.org/atlas-sdk/v20250312029/mockadmin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/privatelinkendpoint"
)

func TestResourceImport(t *testing.T) {
	const (
		projectID     = "664619d870c247237f4b86a6"
		privateLinkID = "6646a0b770c247237f4b8a11"
		providerName  = "AWS"
		region        = "us-east-1"
	)
	expectedID := conversion.EncodeStateID(map[string]string{
		"private_link_id": privateLinkID,
		"project_id":      projectID,
		"provider_name":   providerName,
		"region":          region,
	})
	testCases := map[string]struct {
		getErr      error
		importID    string
		expectedErr string
	}{
		"slash format": {
			importID: projectID + "/" + privateLinkID + "/" + providerName + "/" + region,
		},
		"legacy format": {
			importID: projectID + "-" + privateLinkID + "-" + providerName + "-" + region,
		},
		"API error": {
			importID:    projectID + "/" + privateLinkID + "/" + providerName + "/" + region,
			getErr:      errors.New("404 Not Found"),
			expectedErr: "couldn't import peer " + privateLinkID + " in project " + projectID + " with cloud provider name AWS, error: 404 Not Found",
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			api := mockadmin.NewPrivateEndpointServicesAPI(t)
			api.EXPECT().GetPrivateEndpointService(mock.Anything, projectID, providerName, privateLinkID).
				Return(admin.GetPrivateEndpointServiceApiRequest{ApiService: api}).Once()
			if tc.getErr != nil {
				api.EXPECT().GetPrivateEndpointServiceExecute(mock.Anything).
					Return(nil, &http.Response{StatusCode: http.StatusNotFound}, tc.getErr).Once()
			} else {
				api.EXPECT().GetPrivateEndpointServiceExecute(mock.Anything).
					Return(&admin.EndpointService{Id: new(privateLinkID)}, &http.Response{StatusCode: http.StatusOK}, nil).Once()
			}

			res := privatelinkendpoint.Resource()
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
			d.SetId(tc.importID)
			client := &config.MongoDBClient{AtlasV2: &admin.APIClient{PrivateEndpointServicesAPI: api}}

			result, err := res.Importer.StateContext(t.Context(), d, client)
			if tc.expectedErr != "" {
				require.EqualError(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, result, 1)
			assert.Equal(t, expectedID, result[0].Id())
			assert.Equal(t, projectID, result[0].Get("project_id"))
		})
	}
}

func TestSplitPrivateLinkEndpointImportID(t *testing.T) {
	tests := map[string]struct {
		importID      string
		projectID     string
		privateLinkID string
		providerName  string
		region        string
		legacy        bool
		expectError   bool
	}{
		"slash format": {
			importID:      "project/link/AWS/us-east-1",
			projectID:     "project",
			privateLinkID: "link",
			providerName:  "AWS",
			region:        "us-east-1",
		},
		"legacy format with hyphen in region": {
			importID:      "project-link-AWS-us-east-1",
			projectID:     "project",
			privateLinkID: "link",
			providerName:  "AWS",
			region:        "us-east-1",
			legacy:        true,
		},
		"legacy format with several hyphens in region": {
			importID:      "project-link-AZURE-east-us-2",
			projectID:     "project",
			privateLinkID: "link",
			providerName:  "AZURE",
			region:        "east-us-2",
			legacy:        true,
		},
		"invalid format": {
			importID:    "project-link-AWS",
			expectError: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := privatelinkendpoint.SplitPrivateLinkEndpointImportID(tc.importID)
			if tc.expectError {
				require.Error(t, err)
				assert.False(t, result.Legacy)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.projectID, result.ProjectID)
			assert.Equal(t, tc.privateLinkID, result.PrivateLinkID)
			assert.Equal(t, tc.providerName, result.ProviderName)
			assert.Equal(t, tc.region, result.Region)
			assert.Equal(t, tc.legacy, result.Legacy)
		})
	}
}
