package provider

import (
	"context"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

// GetAWSCredentialsForTest exposes getAWSCredentials to package provider_test.
func GetAWSCredentialsForTest(ctx context.Context, c *config.AWSVars) (*config.Credentials, error) {
	return getAWSCredentials(ctx, c)
}
