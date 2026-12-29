package streaminboundvpcpeeringconnection_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streaminboundvpcpeeringconnection"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitInboundVpcPeeringConnectionImportID(t *testing.T) {
	const (
		projectID          = "664619d870c247237f4b86a6"
		requesterAccountID = "123456789012"
		connectionID       = "pcx-0abc123def4567890"
	)
	tests := map[string]struct {
		importID           string
		projectID          string
		requesterAccountID string
		connectionID       string
		legacy             bool
		expectError        bool
	}{
		"slash format": {
			importID:           projectID + "/" + requesterAccountID + "/" + connectionID,
			projectID:          projectID,
			requesterAccountID: requesterAccountID,
			connectionID:       connectionID,
		},
		"legacy dash format": {
			importID:           projectID + "-" + requesterAccountID + "-" + connectionID,
			projectID:          projectID,
			requesterAccountID: requesterAccountID,
			connectionID:       connectionID,
			legacy:             true,
		},
		"two-part slash format is invalid": {
			importID:    projectID + "/" + connectionID,
			expectError: true,
		},
		"two-part dash format is invalid": {
			importID:    projectID + "-" + connectionID,
			expectError: true,
		},
		"invalid project ID in dash format": {
			importID:    "not-a-project-id-" + requesterAccountID + "-" + connectionID,
			expectError: true,
		},
		"invalid project ID in slash format": {
			importID:    "not-a-project-id/" + requesterAccountID + "/" + connectionID,
			expectError: true,
		},
		"invalid account ID in slash format": {
			importID:    projectID + "/12345/" + connectionID,
			expectError: true,
		},
		"account ID that looks like a pcx prefix in dash format is invalid": {
			importID:    projectID + "-" + connectionID + "-" + requesterAccountID,
			expectError: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			gotProjectID, gotRequesterAccountID, gotConnectionID, legacy, err := streaminboundvpcpeeringconnection.SplitInboundVpcPeeringConnectionImportID(tc.importID)
			if tc.expectError {
				require.Error(t, err)
				assert.False(t, legacy)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.projectID, gotProjectID)
			assert.Equal(t, tc.requesterAccountID, gotRequesterAccountID)
			assert.Equal(t, tc.connectionID, gotConnectionID)
			assert.Equal(t, tc.legacy, legacy)
		})
	}
}
