package codespec_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
)

func TestConvertToProviderSpec_createPreWait(t *testing.T) {
	resourceName := "test_resource_pre_wait"
	result, err := codespec.ToCodeSpecModel(testDataAPISpecPath, "testdata/config-wait.yml", &resourceName, nil)
	require.NoError(t, err)
	require.Len(t, result.Resources, 1)
	res := result.Resources[0]

	assert.Nil(t, res.Operations.Create.Wait)
	assert.Equal(t, &codespec.Wait{
		StateProperty:  "state",
		PendingStates:  []string{"DELETED"},
		TargetStates:   []string{"DISCOVERED"},
		TimeoutSeconds: 600,
	}, res.Operations.Create.PreWait)

	attrs := map[string]*codespec.Attribute{}
	for i := range res.Schema.Attributes {
		attrs[res.Schema.Attributes[i].TFSchemaName] = &res.Schema.Attributes[i]
	}
	require.Contains(t, attrs, "timeouts", "a pre-wait makes the create timeout configurable")
	assert.Equal(t, []codespec.Operation{codespec.Create}, attrs["timeouts"].Timeouts.ConfigurableTimeouts)
	assert.NotContains(t, attrs, "delete_on_create_timeout", "nothing is created when the pre-wait times out")
}

func TestConvertToProviderSpec_waitFailureConditions(t *testing.T) {
	resourceName := "test_resource_failure_conditions"
	result, err := codespec.ToCodeSpecModel(testDataAPISpecPath, "testdata/config-wait.yml", &resourceName, nil)
	require.NoError(t, err)
	require.Len(t, result.Resources, 1)
	wait := result.Resources[0].Operations.Create.Wait
	require.NotNil(t, wait)
	assert.Equal(t, map[string][]string{"localStatus": {"SCAN_FAILED", "UPDATE_FAILED"}}, wait.FailureConditions)
}
