package thirdpartyintegration_test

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

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/thirdpartyintegration"
)

func TestResourceDelete(t *testing.T) {
	const (
		projectID       = "664619d870c247237f4b86a6"
		integrationType = "PAGER_DUTY"
	)
	testCases := map[string]struct {
		resp        *http.Response
		err         error
		expectedErr string
	}{
		"deleted": {
			resp: &http.Response{StatusCode: http.StatusNoContent},
		},
		"already gone is treated as success": {
			resp: &http.Response{StatusCode: http.StatusNotFound},
			err:  errors.New("404 Not Found"),
		},
		"server error fails": {
			resp:        &http.Response{StatusCode: http.StatusInternalServerError},
			err:         errors.New("500 Internal Server Error"),
			expectedErr: "error deleting third party integration type `PAGER_DUTY` (integration-id): 500 Internal Server Error",
		},
		"transport error without response fails": {
			err:         errors.New("connection reset"),
			expectedErr: "error deleting third party integration type `PAGER_DUTY` (integration-id): connection reset",
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			api := mockadmin.NewThirdPartyIntegrationsAPI(t)
			// The integration type goes before the project ID in this API.
			api.EXPECT().DeleteGroupIntegration(mock.Anything, integrationType, projectID).
				Return(admin.DeleteGroupIntegrationApiRequest{ApiService: api}).Once()
			api.EXPECT().DeleteGroupIntegrationExecute(mock.Anything).Return(tc.resp, tc.err).Once()

			res := thirdpartyintegration.Resource()
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{"project_id": projectID, "type": integrationType})
			d.SetId("integration-id")
			client := &config.MongoDBClient{AtlasV2: &admin.APIClient{ThirdPartyIntegrationsAPI: api}}

			diags := res.DeleteContext(t.Context(), d, client)
			if tc.expectedErr == "" {
				assert.False(t, diags.HasError(), diags)
				return
			}
			require.True(t, diags.HasError())
			assert.Equal(t, tc.expectedErr, diags[0].Summary)
		})
	}
}
