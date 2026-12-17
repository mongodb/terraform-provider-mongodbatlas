package cloudbackupprivateendpoint_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceType  = "mongodbatlas_cloud_backup_private_endpoint"
	resourceName  = resourceType + ".test"
	cloudProvider = "AWS"
)

func TestAccCloudBackupPrivateEndpoint_basicAWS(t *testing.T) {
	var (
		projectID     = acc.ProjectIDExecution(t)
		region        = "US_EAST_1"
		updatedRegion = "US_EAST_2"
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configAWS(projectID, "", "", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be set when cloud_provider is "AWS"`),
			},
			{
				// vpc_region_name is omitted, so the empty plan after apply verifies that the API default is accepted.
				Config: configAWS(projectID, region, "", ""),
				Check:  checkAWS(projectID, region, region),
			},
			{
				ResourceName:                         resourceName,
				ImportStateIdFunc:                    importStateIDFunc(resourceName),
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIgnore:              []string{"delete_on_create_timeout"},
				ImportStateVerifyIdentifierAttribute: "endpoint_id",
			},
			{
				Config:           configAWS(projectID, updatedRegion, "", ""),
				ConfigPlanChecks: expectReplacement(),
				Check:            checkAWS(projectID, updatedRegion, updatedRegion),
			},
		},
	})
}

func TestAccCloudBackupPrivateEndpoint_crossRegionAWS(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		region    = "US_WEST_2"
		vpcRegion = "US_WEST_1"
		// Timeouts are only set when the endpoint is created: changing them alone plans an update, which the API does not support.
		timeout  = "45m"
		timeouts = acc.TimeoutConfig(&timeout, nil, &timeout)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configAWS(projectID, region, region, timeouts),
				Check:  checkAWS(projectID, region, region),
			},
			{
				// The VPC endpoint is deployed in a different region from the S3 bucket.
				Config:           configAWS(projectID, region, vpcRegion, timeouts),
				ConfigPlanChecks: expectReplacement(),
				Check:            checkAWS(projectID, region, vpcRegion),
			},
			{
				// Removing vpc_region_name keeps the existing endpoint instead of replacing it.
				Config: configAWS(projectID, region, "", timeouts),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: checkAWS(projectID, region, vpcRegion),
			},
		},
	})
}

func TestAccCloudBackupPrivateEndpoint_deleteOnCreateTimeout(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		region    = "EU_WEST_1"
		timeout   = "1s"
		timeouts  = acc.TimeoutConfig(&timeout, nil, nil)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configAWS(projectID, region, "", timeouts+"\ndelete_on_create_timeout = true"),
				ExpectError: regexp.MustCompile("will run cleanup because delete_on_create_timeout is true"),
			},
		},
	})
}

func configAWS(projectID, regionName, vpcRegionName, extra string) string {
	var attrs string
	if regionName != "" {
		attrs += fmt.Sprintf("region_name = %q\n", regionName)
	}
	if vpcRegionName != "" {
		attrs += fmt.Sprintf("vpc_region_name = %q\n", vpcRegionName)
	}
	return fmt.Sprintf(`
		resource %[1]q "test" {
			project_id     = %[2]q
			cloud_provider = %[3]q
			%[4]s
			%[5]s
		}
	`, resourceType, projectID, cloudProvider, attrs, extra)
}

func expectReplacement() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
		},
	}
}

func checkAWS(projectID, regionName, vpcRegionName string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		checkExists(resourceName),
		resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
		resource.TestCheckResourceAttr(resourceName, "cloud_provider", cloudProvider),
		resource.TestCheckResourceAttr(resourceName, "region_name", regionName),
		resource.TestCheckResourceAttr(resourceName, "vpc_region_name", vpcRegionName),
		resource.TestCheckResourceAttr(resourceName, "status", "ACTIVE"),
		resource.TestCheckResourceAttrSet(resourceName, "endpoint_id"),
		resource.TestCheckResourceAttrSet(resourceName, "private_endpoint_connection_name"),
	)
}

func checkExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}
		if _, err := getEndpoint(rs); err != nil {
			return fmt.Errorf("cloud backup private endpoint does not exist: %w", err)
		}
		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != resourceType {
			continue
		}
		endpointID := rs.Primary.Attributes["endpoint_id"]
		resp, err := getEndpoint(rs)
		if err == nil {
			return fmt.Errorf("cloud backup private endpoint %s still exists", endpointID)
		}
		if resp == nil || resp.StatusCode != http.StatusNotFound {
			return fmt.Errorf("unexpected error checking cloud backup private endpoint %s: %w", endpointID, err)
		}
	}
	return nil
}

func getEndpoint(rs *terraform.ResourceState) (*http.Response, error) {
	_, resp, err := acc.ConnV2().CloudBackupsAPI.GetBackupPrivateEndpoint(
		context.Background(),
		rs.Primary.Attributes["project_id"],
		rs.Primary.Attributes["cloud_provider"],
		rs.Primary.Attributes["endpoint_id"],
	).Execute()
	return resp, err
}

func importStateIDFunc(name string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("not found: %s", name)
		}
		return fmt.Sprintf("%s/%s/%s",
			rs.Primary.Attributes["project_id"],
			rs.Primary.Attributes["cloud_provider"],
			rs.Primary.Attributes["endpoint_id"],
		), nil
	}
}
