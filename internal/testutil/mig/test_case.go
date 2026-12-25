package mig

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

// shouldUseClusterTpfForEmptyPlanStep is only used for advanced cluster migration tests (SDKv2 -> TPF).
// This can be removed once these tests are no longer used.
func CreateAndRunTest(t *testing.T, test *resource.TestCase, shouldUseClusterTpfForEmptyPlanStep ...bool) {
	t.Helper()
	acc.SkipInUnitTest(t) // Migration tests create external resources and use MONGODB_ATLAS_LAST_VERSION env-var.
	resource.ParallelTest(t, CreateTest(t, test, shouldUseClusterTpfForEmptyPlanStep...))
}

// avoids running migration test in parallel
func CreateAndRunTestNonParallel(t *testing.T, test *resource.TestCase) {
	t.Helper()
	acc.SkipInUnitTest(t) // Migration tests create external resources and use MONGODB_ATLAS_LAST_VERSION env-var.
	resource.Test(t, CreateTest(t, test))
}

func CreateTestAndRunUseExternalProvider(t *testing.T, test *resource.TestCase, externalProviders, additionalProviders map[string]resource.ExternalProvider) {
	t.Helper()
	acc.SkipInUnitTest(t) // Migration tests create external resources and use MONGODB_ATLAS_LAST_VERSION env-var.
	resource.ParallelTest(t, CreateTestUseExternalProvider(t, test, externalProviders, additionalProviders))
}

func CreateTestAndRunUseExternalProviderNonParallel(t *testing.T, test *resource.TestCase, externalProviders, additionalProviders map[string]resource.ExternalProvider) {
	t.Helper()
	acc.SkipInUnitTest(t) // Migration tests create external resources and use MONGODB_ATLAS_LAST_VERSION env-var.
	resource.Test(t, CreateTestUseExternalProvider(t, test, externalProviders, additionalProviders))
}

// CreateTest returns a new TestCase that reuses step 1 and adds a TestStepCheckEmptyPlan.
// Requires: `MONGODB_ATLAS_LAST_VERSION` to be present.
// shouldUseClusterTpfForEmptyPlanStep is only used for advanced cluster migration tests (SDKv2 -> TPF).
// This can be removed once these tests are no longer used.
func CreateTest(t *testing.T, test *resource.TestCase, shouldUseClusterTpfForEmptyPlanStep ...bool) resource.TestCase {
	t.Helper()
	validateReusableCase(t, test)
	firstStep := test.Steps[0]

	emptyPlanStep := TestStepCheckEmptyPlan(firstStep.Config)
	if len(shouldUseClusterTpfForEmptyPlanStep) > 0 && shouldUseClusterTpfForEmptyPlanStep[0] {
		emptyPlanStep = TestStepCheckEmptyPlan(acc.ConvertAdvancedClusterToTPF(t, true, firstStep.Config))
	}

	steps := []resource.TestStep{
		useExternalProvider(&firstStep, ExternalProviders()),
		emptyPlanStep,
	}
	newTest := reuseCase(test, steps)
	return newTest
}

// CreateAndRunTestWithImportVerify runs CreateTestWithImportVerify in parallel.
func CreateAndRunTestWithImportVerify(t *testing.T, test *resource.TestCase, resourceName string, importStateIDFuncs ...resource.ImportStateIdFunc) {
	t.Helper()
	acc.SkipInUnitTest(t) // Migration tests create external resources and use MONGODB_ATLAS_LAST_VERSION env-var.
	resource.ParallelTest(t, CreateTestWithImportVerify(t, test, resourceName, importStateIDFuncs...))
}

// CreateTestWithImportVerify returns the CreateTest TestCase with one import step per importStateIDFunc between step 1
// and the empty plan step. Each import step uses the local provider and verifies the imported resource, attribute by
// attribute, against the state the last released provider wrote in step 1. Import steps don't persist state, so the
// empty plan step still runs against that state.
// Requires: `MONGODB_ATLAS_LAST_VERSION` to be present.
func CreateTestWithImportVerify(t *testing.T, test *resource.TestCase, resourceName string, importStateIDFuncs ...resource.ImportStateIdFunc) resource.TestCase {
	t.Helper()
	require.NotEmpty(t, importStateIDFuncs, "At least one import state ID function is required.")
	newTest := CreateTest(t, test)
	steps := []resource.TestStep{newTest.Steps[0]}
	for _, importStateIDFunc := range importStateIDFuncs {
		steps = append(steps, resource.TestStep{
			ResourceName:             resourceName,
			ImportStateIdFunc:        importStateIDFunc,
			ImportState:              true,
			ImportStateVerify:        true,
			ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		})
	}
	newTest.Steps = append(steps, newTest.Steps[1:]...)
	return newTest
}

// CreateTestUseExternalProvider returns a new TestCase that reuses step 1 and adds a TestStepCheckEmptyPlan with the additionalProviders.
// Requires: `MONGODB_ATLAS_LAST_VERSION` to be present.
// externalProviders: e.g., ExternalProvidersWithAWS() or ExternalProviders("specific_sem_ver").
// additionalProviders: e.g., acc.ExternalProvidersOnlyAWS(), can also be nil.
func CreateTestUseExternalProvider(t *testing.T, test *resource.TestCase, externalProviders, additionalProviders map[string]resource.ExternalProvider) resource.TestCase {
	t.Helper()
	validateReusableCase(t, test)
	firstStep := test.Steps[0]
	require.NotContains(t, additionalProviders, "mongodbatlas", "Will use the local provider, cannot specify mongodbatlas provider")
	emptyPlanStep := TestStepCheckEmptyPlan(firstStep.Config)
	steps := []resource.TestStep{
		useExternalProvider(&firstStep, externalProviders),
		useExternalProvider(&emptyPlanStep, additionalProviders),
	}
	return reuseCase(test, steps)
}

func validateReusableCase(tb testing.TB, test *resource.TestCase) {
	tb.Helper()
	checkLastVersion(tb)
	require.GreaterOrEqual(tb, len(test.Steps), 1, "Must have at least 1 test step.")
	require.NotEmpty(tb, test.Steps[0].Config, "First step of migration test must use Config")
}

func useExternalProvider(step *resource.TestStep, provider map[string]resource.ExternalProvider) resource.TestStep {
	step.ExternalProviders = provider
	return *step
}

// Note how we don't set ProtoV6ProviderFactories and instead specify providers on each step.
func reuseCase(test *resource.TestCase, steps []resource.TestStep) resource.TestCase {
	return resource.TestCase{
		PreCheck:     test.PreCheck,
		CheckDestroy: test.CheckDestroy,
		ErrorCheck:   test.ErrorCheck,
		Steps:        steps,
	}
}
