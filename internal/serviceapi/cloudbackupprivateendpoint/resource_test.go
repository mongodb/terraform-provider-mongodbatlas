package cloudbackupprivateendpoint_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceType       = "mongodbatlas_cloud_backup_private_endpoint"
	resourceName       = resourceType + ".test"
	dataSourceName     = "data." + resourceType + ".test"
	pluralDSName       = "data." + resourceType + "s.test"
	cloudProviderAWS   = "AWS"
	cloudProviderAzure = "AZURE"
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
				Config:            configAWS(projectID, region, "", "") + configDataSources(),
				Check:             resource.ComposeAggregateTestCheckFunc(checkAWS(projectID, region, region), checkDataSource()),
				ConfigStateChecks: pluralChecksAWS(region),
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
				Config:            configAWS(projectID, updatedRegion, "", "") + configDataSources(),
				ConfigPlanChecks:  expectReplacement(),
				Check:             resource.ComposeAggregateTestCheckFunc(checkAWS(projectID, updatedRegion, updatedRegion), checkDataSource()),
				ConfigStateChecks: pluralChecksAWS(updatedRegion),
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

// The Azure tests use resource.Test so they never run at the same time: a project can have only one endpoint per storage account and region.
// Until Azure is released, it is enabled per project, so run them locally with MONGODB_ATLAS_PROJECT_ID set to a project that has it enabled.

func TestAccCloudBackupPrivateEndpoint_basicAzure(t *testing.T) {
	// TODO: Remove this skip before merging the dev branch to master (CLOUDP-487875). CI creates a new project per run, which has no Azure support until it is released.
	acc.SkipTestForCI(t)

	var (
		projectID          = acc.ProjectIDExecution(t)
		serviceURL         = os.Getenv("AZURE_SERVICE_URL")
		atlasAzureAppID    = os.Getenv("AZURE_ATLAS_APP_ID")
		servicePrincipalID = os.Getenv("AZURE_SERVICE_PRINCIPAL_ID")
		tenantID           = os.Getenv("AZURE_TENANT_ID")
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acc.PreCheckBasic(t)
			acc.PreCheckCloudProviderAccessAzure(t)
			acc.PreCheckAzureExportBucket(t)
		},
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configAzure(projectID, serviceURL, atlasAzureAppID, servicePrincipalID, tenantID, false, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be set when cloud_provider is "AZURE"`),
			},
			{
				// The endpoint is never approved, so destroying the test case also deletes an endpoint in PENDING_ACCEPTANCE.
				Config: configAzure(projectID, serviceURL, atlasAzureAppID, servicePrincipalID, tenantID, true, "") + configDataSources(),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkAzure(projectID, serviceURL, false),
					resource.TestCheckNoResourceAttr(resourceName, "storage_account_resource_id"),
					checkDataSource(),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(pluralDSName, "service_url", knownvalue.StringExact(serviceURL), map[string]knownvalue.Check{
						"cloud_provider":       knownvalue.StringExact(cloudProviderAzure),
						"status":               knownvalue.StringExact("PENDING_ACCEPTANCE"),
						"role_id":              knownvalue.NotNull(),
						"storage_account_name": knownvalue.NotNull(),
						"vpc_region_name":      knownvalue.NotNull(),
					}),
				},
			},
			{
				ResourceName:                         resourceName,
				ImportStateIdFunc:                    importStateIDFunc(resourceName),
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIgnore:              []string{"delete_on_create_timeout"},
				ImportStateVerifyIdentifierAttribute: "endpoint_id",
			},
		},
	})
}

func TestAccCloudBackupPrivateEndpoint_approveAzure(t *testing.T) {
	acc.SkipTestForCI(t) // uses the azure/azapi Terraform provider, which can log sensitive information in CI like the Azure subscription ID in parent_id

	var (
		projectID          = acc.ProjectIDExecution(t)
		serviceURL         = os.Getenv("AZURE_SERVICE_URL")
		subscriptionID     = os.Getenv("AZURE_SUBSCRIPTION_ID")
		atlasAzureAppID    = os.Getenv("AZURE_ATLAS_APP_ID")
		servicePrincipalID = os.Getenv("AZURE_SERVICE_PRINCIPAL_ID")
		tenantID           = os.Getenv("AZURE_TENANT_ID")
		endpointID         string
		azapiProvider      = acc.ConfigAzapiProvider(subscriptionID, os.Getenv("AZURE_CLIENT_ID"), os.Getenv("AZURE_APP_SECRET"), tenantID)
		storageAccount     = configAzureStorageAccount(t, subscriptionID, serviceURL)
		endpoint           = configAzure(projectID, serviceURL, atlasAzureAppID, servicePrincipalID, tenantID, true, "storage_account_resource_id = local.storage_account_id")
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acc.PreCheckBasic(t)
			acc.PreCheckCloudProviderAccessAzure(t)
			acc.PreCheckAzureExportBucket(t)
			acc.PreCheckAzureCredentials(t)
		},
		ExternalProviders:        acc.ExternalProvidersOnlyAzapi(),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: azapiProvider + storageAccount + endpoint,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkAzure(projectID, serviceURL, false),
					resource.TestCheckResourceAttrSet(resourceName, "storage_account_resource_id"),
				),
			},
			{
				Config: azapiProvider + storageAccount + endpoint + configAzureApproval(),
				Check: func(s *terraform.State) error {
					endpointID = s.RootModule().Resources[resourceName].Primary.Attributes["endpoint_id"]
					return nil
				},
			},
			{
				PreConfig:    func() { waitForActive(t, projectID, endpointID) },
				RefreshState: true,
				Check:        checkAzure(projectID, serviceURL, true),
			},
		},
	})
}

// waitForActive polls the endpoint until Atlas detects the approved Azure connection.
func waitForActive(t *testing.T, projectID, endpointID string) {
	t.Helper()
	var (
		status   string
		lastErr  error
		deadline = time.Now().Add(20 * time.Minute)
	)
	for time.Now().Before(deadline) {
		endpoint, _, err := acc.ConnV2().CloudBackupsAPI.GetBackupPrivateEndpoint(context.Background(), projectID, cloudProviderAzure, endpointID).Execute()
		if err != nil {
			lastErr = err
		} else {
			status = endpoint.GetStatus()
			switch status {
			case "ACTIVE":
				return
			case "FAILED":
				t.Fatalf("cloud backup private endpoint %s is FAILED: %s", endpointID, endpoint.GetErrorMessage())
			}
		}
		time.Sleep(time.Minute)
	}
	t.Fatalf("cloud backup private endpoint %s did not become ACTIVE, last status %q, last error: %v", endpointID, status, lastErr)
}

func configAzure(projectID, serviceURL, atlasAzureAppID, servicePrincipalID, tenantID string, withRoleID bool, extra string) string {
	var roleID string
	if withRoleID {
		roleID = "role_id = mongodbatlas_cloud_provider_access_authorization.auth_role.role_id"
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
			project_id    = %[1]q
			provider_name = "AZURE"
			azure_config {
				atlas_azure_app_id   = %[2]q
				service_principal_id = %[3]q
				tenant_id            = %[4]q
			}
		}

		resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
			project_id = %[1]q
			role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id
			azure {
				atlas_azure_app_id   = %[2]q
				service_principal_id = %[3]q
				tenant_id            = %[4]q
			}
		}

		resource "mongodbatlas_cloud_backup_private_endpoint" "test" {
			project_id     = %[1]q
			cloud_provider = %[5]q
			service_url    = %[6]q
			%[7]s
			%[8]s
		}
	`, projectID, atlasAzureAppID, servicePrincipalID, tenantID, cloudProviderAzure, serviceURL, roleID, extra)
}

// configAzureStorageAccount looks up the storage account of serviceURL by name, so the test needs no resource group variable.
func configAzureStorageAccount(t *testing.T, subscriptionID, serviceURL string) string {
	t.Helper()
	u, err := url.Parse(serviceURL)
	require.NoError(t, err)
	accountName, _, _ := strings.Cut(u.Hostname(), ".")
	require.NotEmpty(t, accountName, "AZURE_SERVICE_URL must look like https://<account>.blob.core.windows.net")
	return fmt.Sprintf(`
		data "azapi_resource_list" "storage_accounts" {
			type                   = "Microsoft.Storage/storageAccounts@2023-05-01"
			parent_id              = "/subscriptions/%[1]s"
			response_export_values = ["*"]
		}

		locals {
			storage_account_id = one([
				for a in jsondecode(data.azapi_resource_list.storage_accounts.output).value : a.id if a.name == %[2]q
			])
		}
	`, subscriptionID, accountName)
}

// configAzureApproval approves the connection on the storage account.
func configAzureApproval() string {
	return fmt.Sprintf(`
		data "azapi_resource_list" "connections" {
			type                   = "Microsoft.Storage/storageAccounts/privateEndpointConnections@2023-05-01"
			parent_id              = local.storage_account_id
			response_export_values = ["*"]
			depends_on             = [%[1]s]
		}

		resource "azapi_update_resource" "approval" {
			type        = "Microsoft.Storage/storageAccounts/privateEndpointConnections@2023-05-01"
			resource_id = one([
				for c in jsondecode(data.azapi_resource_list.connections.output).value : c.id
				if endswith(c.properties.privateEndpoint.id, "/${%[1]s.private_endpoint_connection_name}")
			])
			body = jsonencode({
				properties = {
					privateLinkServiceConnectionState = {
						description = "Approved via Terraform"
						status      = "Approved"
					}
				}
			})
		}
	`, resourceName)
}

func checkAzure(projectID, serviceURL string, expectApproved bool) resource.TestCheckFunc {
	status := "PENDING_ACCEPTANCE"
	if expectApproved {
		status = "ACTIVE"
	}
	return resource.ComposeAggregateTestCheckFunc(
		checkExists(resourceName),
		resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
		resource.TestCheckResourceAttr(resourceName, "cloud_provider", cloudProviderAzure),
		resource.TestCheckResourceAttr(resourceName, "service_url", serviceURL),
		resource.TestCheckResourceAttr(resourceName, "status", status),
		resource.TestCheckResourceAttrSet(resourceName, "role_id"),
		resource.TestCheckResourceAttrSet(resourceName, "endpoint_id"),
		resource.TestCheckResourceAttrSet(resourceName, "vpc_region_name"),
		resource.TestCheckResourceAttrSet(resourceName, "storage_account_name"),
		resource.TestCheckResourceAttrSet(resourceName, "private_endpoint_connection_name"),
		resource.TestCheckResourceAttrSet(resourceName, "private_endpoint_resource_id"),
		resource.TestCheckNoResourceAttr(resourceName, "region_name"),
	)
}

// configDataSources reads the test endpoint with the singular and plural data sources.
func configDataSources() string {
	return `
		data "mongodbatlas_cloud_backup_private_endpoint" "test" {
			project_id     = mongodbatlas_cloud_backup_private_endpoint.test.project_id
			cloud_provider = mongodbatlas_cloud_backup_private_endpoint.test.cloud_provider
			endpoint_id    = mongodbatlas_cloud_backup_private_endpoint.test.endpoint_id
		}

		data "mongodbatlas_cloud_backup_private_endpoints" "test" {
			project_id     = mongodbatlas_cloud_backup_private_endpoint.test.project_id
			cloud_provider = mongodbatlas_cloud_backup_private_endpoint.test.cloud_provider
			depends_on     = [mongodbatlas_cloud_backup_private_endpoint.test]
		}
	`
}

// checkDataSource compares the singular data source with the resource, and checks that the plural data source lists the endpoint.
// Attributes the data source does not set are compared as unset in both.
func checkDataSource() resource.TestCheckFunc {
	attrs := []string{"project_id", "cloud_provider", "endpoint_id", "status", "error_message", "region_name", "vpc_region_name", "private_endpoint_connection_name",
		"role_id", "service_url", "storage_account_name", "storage_account_resource_id", "private_endpoint_resource_id"}
	checks := make([]resource.TestCheckFunc, 0, len(attrs)+1)
	for _, attr := range attrs {
		checks = append(checks, resource.TestCheckResourceAttrPair(dataSourceName, attr, resourceName, attr))
	}
	checks = append(checks, resource.TestCheckTypeSetElemAttrPair(pluralDSName, "results.*.endpoint_id", resourceName, "endpoint_id"))
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

// pluralChecksAWS finds the endpoint by region_name, since each AWS test in this package uses a different region in the shared project.
func pluralChecksAWS(region string) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		acc.PluralResultCheck(pluralDSName, "region_name", knownvalue.StringExact(region), map[string]knownvalue.Check{
			"cloud_provider":                   knownvalue.StringExact(cloudProviderAWS),
			"vpc_region_name":                  knownvalue.StringExact(region),
			"status":                           knownvalue.StringExact("ACTIVE"),
			"endpoint_id":                      knownvalue.NotNull(),
			"private_endpoint_connection_name": knownvalue.NotNull(),
		}),
	}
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
		resource "mongodbatlas_cloud_backup_private_endpoint" "test" {
			project_id     = %[1]q
			cloud_provider = %[2]q
			%[3]s
			%[4]s
		}
	`, projectID, cloudProviderAWS, attrs, extra)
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
		resource.TestCheckResourceAttr(resourceName, "cloud_provider", cloudProviderAWS),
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
