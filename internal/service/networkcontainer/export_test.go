package networkcontainer

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

// DeleteContainerForTest exposes deleteContainer to package networkcontainer_test.
func DeleteContainerForTest(ctx context.Context, client *admin.APIClient, projectID, containerID string, timeout, delay, minTimeout time.Duration) error {
	return deleteContainer(ctx, client, projectID, containerID, timeout, delay, minTimeout)
}

// NewDeleteRefreshFuncForTest exposes resourceDeleteRefreshFunc to package networkcontainer_test.
func NewDeleteRefreshFuncForTest(ctx context.Context, client *admin.APIClient, projectID, containerID string) retry.StateRefreshFunc {
	return resourceDeleteRefreshFunc(ctx, client, projectID, containerID, nil)
}
