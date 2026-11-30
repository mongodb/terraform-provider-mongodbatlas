package provider_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/provider"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

// TestAccAWSCredentials_AWSEmulator covers the assume_role flow, STS AssumeRole plus Secrets Manager,
// against a local AWS Emulator so the path can be verified without an AWS account.
// Start the emulator and export the variables described in contributing/aws-emulator.md before running it.
func TestAccAWSCredentials_AWSEmulator(t *testing.T) {
	acc.SkipInUnitTest(t)

	endpoint := os.Getenv("AWS_EMULATOR_ENDPOINT")
	if endpoint == "" {
		t.Skip("AWS_EMULATOR_ENDPOINT must be set to run the AWS Emulator test")
	}
	roleARN := os.Getenv("AWS_EMULATOR_ROLE_ARN")
	secretName := os.Getenv("AWS_EMULATOR_SECRET_NAME")
	require.NotEmpty(t, roleARN, "AWS_EMULATOR_ROLE_ARN must be set")
	require.NotEmpty(t, secretName, "AWS_EMULATOR_SECRET_NAME must be set")

	// The AWS SDK reads these variables, so the provider code under test stays unchanged.
	t.Setenv("AWS_ENDPOINT_URL", endpoint)
	if caBundle := os.Getenv("AWS_EMULATOR_CA_BUNDLE"); caBundle != "" {
		t.Setenv("AWS_CA_BUNDLE", caBundle)
	}

	creds, err := provider.GetAWSCredentialsForTest(t.Context(), &config.AWSVars{
		Region:          "us-east-1",
		AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		Endpoint:        endpoint,
		AssumeRoleARN:   roleARN,
		SecretName:      secretName,
	})
	require.NoError(t, err)
	require.NotEmpty(t, creds.PublicKey)
	require.NotEmpty(t, creds.PrivateKey)
}
