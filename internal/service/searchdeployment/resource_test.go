package searchdeployment_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/searchdeployment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceID   = "mongodbatlas_search_deployment.test"
	dataSourceID = "data.mongodbatlas_search_deployment.test"
)

func importStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:            resourceID,
		ImportStateIdFunc:       importStateIDFunc(resourceID),
		ImportState:             true,
		ImportStateVerify:       true,
		ImportStateVerifyIgnore: []string{"delete_on_create_timeout"},
	}
}
func TestAccSearchDeployment_basic(t *testing.T) {
	var (
		projectID, clusterName = acc.ProjectIDExecutionWithCluster(t, 6)
		updateStep             = newSearchNodeTestStep(resourceID, projectID, clusterName, "S30_HIGHCPU_NVME", 4)
		updateStepNoWait       = configBasic(projectID, clusterName, "S30_HIGHCPU_NVME", 4, true)
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			newSearchNodeTestStep(resourceID, projectID, clusterName, "S20_HIGHCPU_NVME", 3),
			// Do a no-wait update then expect next step to wait for the update to complete
			// We cannot check the state_name as the response of a PATCH can be IDLE
			{
				Config: updateStepNoWait,
				Check:  updateStep.Check,
			},
			// skip_wait_on_update = false again, and wait for stable state_name
			updateStep,

			importStep(),
		},
	})
}

const deleteTimeout = 60 * time.Minute

func TestAccSearchDeployment_timeoutTest(t *testing.T) {
	var (
		timeoutStrNoDeleteOnCreate = `
			timeouts = {
				create = "90s"
			}
		`
		timeoutsStrShort = `
			timeouts = {
				create = "90s"
			}
			delete_on_create_timeout = true
		`
		timeoutsStrLong        = strings.ReplaceAll(timeoutsStrShort, "90s", "6000s")
		timeoutsStrLongFalse   = strings.ReplaceAll(timeoutsStrLong, "true", "false")
		projectID, clusterName = acc.ProjectIDExecutionWithCluster(t, 6)
		configWithTimeout      = func(timeoutsStr string) string {
			normalConfig := configBasic(projectID, clusterName, "S20_HIGHCPU_NVME", 3, false)
			return acc.ConfigAddResourceStr(t, normalConfig, resourceID, timeoutsStr)
		}
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configWithTimeout(timeoutStrNoDeleteOnCreate),
				ExpectError: regexp.MustCompile("will run cleanup because delete_on_create_timeout is true"),
			},
			{
				PreConfig: func() {
					timeoutConfig := searchdeployment.RetryTimeConfig(deleteTimeout, 30*time.Second)
					err := searchdeployment.WaitSearchNodeDelete(t.Context(), projectID, clusterName, acc.ConnV2().AtlasSearchAPI, timeoutConfig)
					require.NoError(t, err)
				},
				Config:      configWithTimeout(timeoutsStrShort),
				ExpectError: regexp.MustCompile("will run cleanup because delete_on_create_timeout is true"),
			},
			{
				PreConfig: func() {
					timeoutConfig := searchdeployment.RetryTimeConfig(deleteTimeout, 30*time.Second)
					err := searchdeployment.WaitSearchNodeDelete(t.Context(), projectID, clusterName, acc.ConnV2().AtlasSearchAPI, timeoutConfig)
					require.NoError(t, err)
				},
				Config: configWithTimeout(timeoutsStrLong),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceID, "timeouts.create", "6000s"),
					resource.TestCheckResourceAttr(resourceID, "delete_on_create_timeout", "true"),
				),
			},
			{
				Config:      configWithTimeout(timeoutsStrLongFalse),
				ExpectError: regexp.MustCompile("delete_on_create_timeout cannot be updated or set after import.*"),
			},
			{
				Config: configWithTimeout(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceID, "delete_on_create_timeout"), // Will keep value from state
					resource.TestCheckNoResourceAttr(resourceID, "timeouts.create"),
				),
			},
			importStep(),
		},
	})
}

func TestAccSearchDeployment_multiRegion(t *testing.T) {
	var (
		clusterInfo = acc.GetClusterInfo(t, &acc.ClusterRequest{
			ClusterName: "multi-region-cluster",
			ReplicationSpecs: []acc.ReplicationSpecRequest{
				{
					Region: "US_EAST_1",
					ExtraRegionConfigs: []acc.ReplicationSpecRequest{
						{Region: "US_WEST_2", Priority: 6, InstanceSize: "M10", NodeCount: 2},
					},
				},
			},
		})
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: clusterInfo.TerraformStr + configSearchDeployment(clusterInfo.ProjectID, clusterInfo.TerraformNameRef, "S20_HIGHCPU_NVME", 2),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceID),
					resource.TestCheckResourceAttr(resourceID, "specs.#", "1"),
				),
			},
		},
	})
}

// Atlas returns one effective spec per (region, shard), so two shards in one region must give two entries.
func TestAccSearchDeployment_sharded(t *testing.T) {
	var (
		projectID   = acc.ProjectIDExecution(t)
		clusterName = acc.RandomClusterName()
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configSharded(projectID, clusterName) +
					configSearchDeployment(projectID, "mongodbatlas_advanced_cluster.test.name", "S20_HIGHCPU_NVME", 2) +
					configDataSource,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceID),
					resource.TestCheckResourceAttr(dataSourceID, "effective_specs.#", "2"),
					resource.TestCheckResourceAttrSet(dataSourceID, "effective_specs.0.shard_id"),
					resource.TestCheckResourceAttrSet(dataSourceID, "effective_specs.1.shard_id"),
					checkDistinctShardIDs(dataSourceID),
				),
			},
		},
	})
}

func checkDistinctShardIDs(targetName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[targetName]
		if !ok {
			return fmt.Errorf("not found: %s", targetName)
		}
		first, second := rs.Primary.Attributes["effective_specs.0.shard_id"], rs.Primary.Attributes["effective_specs.1.shard_id"]
		if first == second {
			return fmt.Errorf("expected different shard_id values, got %q and %q", first, second)
		}
		return nil
	}
}

func configSharded(projectID, clusterName string) string {
	const shard = `{
		region_configs = [{
			electable_specs = {
				instance_size = "M10"
				node_count    = 3
			}
			provider_name = "AWS"
			priority      = 7
			region_name   = "US_EAST_1"
		}]
	}`
	return fmt.Sprintf(`
	resource "mongodbatlas_advanced_cluster" "test" {
		project_id        = %[1]q
		name              = %[2]q
		cluster_type      = "SHARDED"
		replication_specs = [%[3]s, %[3]s]
	}
	`, projectID, clusterName, shard)
}

const configDataSource = `
	data "mongodbatlas_search_deployment" "test" {
		project_id   = mongodbatlas_search_deployment.test.project_id
		cluster_name = mongodbatlas_search_deployment.test.cluster_name
	}
`

func TestAccSearchDeployment_autoScaling(t *testing.T) {
	var (
		projectID, clusterName = acc.ProjectIDExecutionWithCluster(t, 6)
		specsConfig            = configAutoScaling(t, projectID, clusterName, "")
		emptyCompute           = configAutoScaling(t, projectID, clusterName, `auto_scaling = { compute = {} }`)
		disabled               = configAutoScaling(t, projectID, clusterName, `auto_scaling = { compute = { enabled = false } }`)
		errorStep              = func(autoScalingHCL, errRegex string) resource.TestStep {
			return resource.TestStep{
				Config:      configAutoScaling(t, projectID, clusterName, autoScalingHCL),
				ExpectError: regexp.MustCompile(errRegex),
			}
		}
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configAutoScaling(t, projectID, clusterName, autoScalingEnabledHCL("S30")),
				Check: resource.ComposeAggregateTestCheckFunc(slices.Concat(
					searchNodeChecks(resourceID, clusterName, "S20_HIGHCPU_NVME", 2), searchNodeChecks(dataSourceID, clusterName, "S20_HIGHCPU_NVME", 2),
					autoScalingChecks(resourceID, true, "S30"), autoScalingChecks(dataSourceID, true, "S30"),
				)...),
			},
			{
				Config: configAutoScaling(t, projectID, clusterName, autoScalingEnabledHCL("S40")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceID, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(append(
					autoScalingChecks(resourceID, true, "S40"),
					resource.TestCheckResourceAttr(resourceID, "specs.0.instance_size", "S20_HIGHCPU_NVME"),
				)...),
			},
			// Removing the block disables autoscaling.
			{
				Config: specsConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceID, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(autoScalingUnsetChecks(resourceID)...),
			},
			acc.TestStepCheckEmptyPlan(specsConfig),
			{
				Config: configAutoScaling(t, projectID, clusterName, autoScalingEnabledHCL("S30")),
				Check:  resource.ComposeAggregateTestCheckFunc(autoScalingChecks(resourceID, true, "S30")...),
			},
			{
				Config: configAutoScaling(t, projectID, clusterName, `auto_scaling = { compute = { enabled = false, max_instance_tier = "S50" } }`),
				Check:  resource.ComposeAggregateTestCheckFunc(autoScalingChecks(resourceID, false, "S50")...),
			},
			{
				Config: disabled,
				Check:  resource.ComposeAggregateTestCheckFunc(autoScalingChecks(resourceID, false, "")...),
			},
			acc.TestStepCheckEmptyPlan(disabled),
			importStep(),
			// `auto_scaling = {}` fails at plan time; `compute = {}` clears the compute settings.
			{
				Config:      configAutoScaling(t, projectID, clusterName, `auto_scaling = {}`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)compute.*required`),
			},
			// Moving from set values to an empty compute container must not give inconsistent-result errors.
			{Config: configAutoScaling(t, projectID, clusterName, autoScalingEnabledHCL("S50"))},
			{
				Config: emptyCompute,
				Check:  resource.ComposeAggregateTestCheckFunc(autoScalingUnsetChecks(resourceID)...),
			},
			acc.TestStepCheckEmptyPlan(emptyCompute),
			// Atlas returns the empty compute container, so import matches state.
			importStep(),
			// Block removed after an empty container.
			{Config: specsConfig, Check: resource.ComposeAggregateTestCheckFunc(autoScalingUnsetChecks(resourceID)...)},
			acc.TestStepCheckEmptyPlan(specsConfig),
			errorStep(`auto_scaling = { compute = { enabled = true } }`, `(?i)maxInstanceTier`),
			errorStep(autoScalingEnabledHCL("S10"), `(?i)starting tier`), // below the S20 baseline
			errorStep(autoScalingEnabledHCL("S999"), `(?i)S999|invalid enum`),
		},
	})
}

func autoScalingChecks(targetName string, enabled bool, maxTier string) []resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(targetName, "auto_scaling.compute.enabled", strconv.FormatBool(enabled)),
	}
	const tierPath = "auto_scaling.compute.max_instance_tier"
	if maxTier == "" {
		checks = append(checks, resource.TestCheckNoResourceAttr(targetName, tierPath))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(targetName, tierPath, maxTier))
	}
	return checks
}

// configAutoScaling adds autoScalingHCL to the search deployment resource of configBasic (empty means no auto_scaling block).
func configAutoScaling(t *testing.T, projectID, clusterName, autoScalingHCL string) string {
	t.Helper()
	config := configBasic(projectID, clusterName, "S20_HIGHCPU_NVME", 2, false)
	if autoScalingHCL == "" {
		return config
	}
	return acc.ConfigAddResourceStr(t, config, resourceID, autoScalingHCL)
}

func autoScalingEnabledHCL(maxTier string) string {
	return fmt.Sprintf(`auto_scaling = { compute = { enabled = true, max_instance_tier = %q } }`, maxTier)
}

func autoScalingUnsetChecks(targetName string) []resource.TestCheckFunc {
	return []resource.TestCheckFunc{
		resource.TestCheckNoResourceAttr(targetName, "auto_scaling.compute.enabled"),
		resource.TestCheckNoResourceAttr(targetName, "auto_scaling.compute.max_instance_tier"),
	}
}

func newSearchNodeTestStep(resourceName, projectID, clusterName, instanceSize string, searchNodeCount int) resource.TestStep {
	resourceChecks := searchNodeChecks(resourceName, clusterName, instanceSize, searchNodeCount)
	dataSourceChecks := append(searchNodeChecks(dataSourceID, clusterName, instanceSize, searchNodeCount), resource.TestCheckResourceAttrSet(dataSourceID, "effective_specs.#"))
	return resource.TestStep{
		Config: configBasic(projectID, clusterName, instanceSize, searchNodeCount, false),
		Check:  resource.ComposeAggregateTestCheckFunc(append(resourceChecks, dataSourceChecks...)...),
	}
}

func searchNodeChecks(targetName, clusterName, instanceSize string, searchNodeCount int) []resource.TestCheckFunc {
	return []resource.TestCheckFunc{
		checkExists(targetName),
		resource.TestCheckResourceAttrSet(targetName, "id"),
		resource.TestCheckResourceAttrSet(targetName, "project_id"),
		resource.TestCheckResourceAttr(targetName, "cluster_name", clusterName),
		resource.TestCheckResourceAttr(targetName, "specs.0.instance_size", instanceSize),
		resource.TestCheckResourceAttr(targetName, "specs.0.node_count", fmt.Sprintf("%d", searchNodeCount)),
		resource.TestCheckResourceAttrSet(targetName, "state_name"),
		// checking if encryption_at_rest_provider is set is not possible because it takes 10-15 minutes after the cluster is created to apply the encryption(and for the API to return the value)
	}
}

func configBasic(projectID, clusterName, instanceSize string, searchNodeCount int, skipWaitOnUpdate bool) string {
	clusterConfig := acc.ConfigBasicDedicated(projectID, clusterName, "")
	var skipWaitOnUpdateStr string
	if skipWaitOnUpdate {
		skipWaitOnUpdateStr = fmt.Sprintf("skip_wait_on_update = %t", skipWaitOnUpdate)
	}
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_search_deployment" "test" {
			project_id = %[2]q
			cluster_name = mongodbatlas_advanced_cluster.test.name # ensure dependency on cluster
			specs = [
				{
					instance_size = %[3]q
					node_count = %[4]d
				}
			]
			%[5]s
		}

		data "mongodbatlas_search_deployment" "test" {
			project_id = mongodbatlas_search_deployment.test.project_id
			cluster_name = mongodbatlas_search_deployment.test.cluster_name
		}
	`, clusterConfig, projectID, instanceSize, searchNodeCount, skipWaitOnUpdateStr)
}

func configSearchDeployment(projectID, clusterNameRef, instanceSize string, searchNodeCount int) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_search_deployment" "test" {
		project_id = %[1]q
		cluster_name = %[2]s
		specs = [
			{
				instance_size = %[3]q
				node_count = %[4]d
			}
		]
	}
	`, projectID, clusterNameRef, instanceSize, searchNodeCount)
}

func importStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		return fmt.Sprintf("%s/%s", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["cluster_name"]), nil
	}
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}

		deploymentResp, _, err := acc.ConnV2().AtlasSearchAPI.GetClusterSearchDeployment(context.Background(), rs.Primary.Attributes["project_id"], rs.Primary.Attributes["cluster_name"]).Execute()
		if err != nil || searchdeployment.IsNotFoundDeploymentResponse(deploymentResp) {
			return fmt.Errorf("search deployment (%s:%s) does not exist", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["cluster_name"])
		}
		return nil
	}
}

func checkDestroy(state *terraform.State) error {
	if projectDestroyedErr := acc.CheckDestroyProject(state); projectDestroyedErr != nil {
		return projectDestroyedErr
	}
	if clusterDestroyedErr := acc.CheckDestroyCluster(state); clusterDestroyedErr != nil {
		return clusterDestroyedErr
	}
	for _, rs := range state.RootModule().Resources {
		if rs.Type == "mongodbatlas_search_deployment" {
			_, _, err := acc.ConnV2().AtlasSearchAPI.GetClusterSearchDeployment(context.Background(), rs.Primary.Attributes["project_id"], rs.Primary.Attributes["cluster_name"]).Execute()
			if err == nil {
				return fmt.Errorf("search deployment (%s:%s) still exists", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["cluster_name"])
			}
		}
	}
	return nil
}
