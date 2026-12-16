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

func TestAccCloudBackupPrivateEndpoint_basic(t *testing.T) {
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
				Config:      configAWS(projectID, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be set when cloud_provider is "AWS"`),
			},
			{
				// vpc_region_name is omitted, so the empty plan after apply verifies that the API default is accepted.
				Config: configAWS(projectID, region),
				Check:  checkAWS(projectID, region),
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
				Config: configAWS(projectID, updatedRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: checkAWS(projectID, updatedRegion),
			},
		},
	})
}

func configAWS(projectID, regionName string) string {
	regionAttr := ""
	if regionName != "" {
		regionAttr = fmt.Sprintf("region_name    = %q", regionName)
	}
	return fmt.Sprintf(`
		resource %[1]q "test" {
			project_id     = %[2]q
			cloud_provider = %[3]q
			%[4]s
		}
	`, resourceType, projectID, cloudProvider, regionAttr)
}

func checkAWS(projectID, regionName string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		checkExists(resourceName),
		resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
		resource.TestCheckResourceAttr(resourceName, "cloud_provider", cloudProvider),
		resource.TestCheckResourceAttr(resourceName, "region_name", regionName),
		resource.TestCheckResourceAttr(resourceName, "vpc_region_name", regionName),
		resource.TestCheckResourceAttr(resourceName, "status", "ACTIVE"),
		resource.TestCheckResourceAttrSet(resourceName, "endpoint_id"),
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
