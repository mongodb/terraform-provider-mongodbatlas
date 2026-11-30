package networkcontainer

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/retrystrategy"
)

// DeleteContainerForTest exposes deleteContainer to package networkcontainer_test.
func DeleteContainerForTest(ctx context.Context, client *admin.APIClient, projectID, containerID string, timeConfig retrystrategy.TimeConfig) error {
	return deleteContainer(ctx, client, projectID, containerID, timeConfig)
}

// NewDeleteRefreshFuncForTest exposes resourceDeleteRefreshFunc to package networkcontainer_test.
func NewDeleteRefreshFuncForTest(ctx context.Context, client *admin.APIClient, projectID, containerID string) retry.StateRefreshFunc {
	return resourceDeleteRefreshFunc(ctx, client, projectID, containerID, func(error) {})
}
