package cloudbackupprivateendpoint_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceType         = "mongodbatlas_cloud_backup_private_endpoint"
	resourceName         = resourceType + ".test"
	dataSourceName       = "data.mongodbatlas_cloud_backup_private_endpoint.test"
	pluralDataSourceName = "data.mongodbatlas_cloud_backup_private_endpoints.test"
	cloudProviderAWS     = "AWS"
	cloudProviderAzure   = "AZURE"
	datasourcesConfig    = `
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
)

const (
	exportBucketType                 = "mongodbatlas_cloud_backup_snapshot_export_bucket"
	exportBucketName                 = exportBucketType + ".test"
	exportBucketDataSourceName       = "data." + exportBucketType + ".test"
	exportBucketPluralDataSourceName = "data.mongodbatlas_cloud_backup_snapshot_export_buckets.test"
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
				Config:            configAWS(projectID, region, "", "") + datasourcesConfig,
				Check:             checkAWS(projectID, region, region),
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
				Config:            configAWS(projectID, updatedRegion, "", "") + datasourcesConfig,
				ConfigPlanChecks:  expectReplacement(),
				Check:             checkAWS(projectID, updatedRegion, updatedRegion),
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
				Config: configAWS(projectID, region, region, timeouts) + datasourcesConfig,
				Check:  checkAWS(projectID, region, region),
			},
			{
				// The VPC endpoint is deployed in a different region from the S3 bucket.
				Config:           configAWS(projectID, region, vpcRegion, timeouts) + datasourcesConfig,
				ConfigPlanChecks: expectReplacement(),
				Check:            checkAWS(projectID, region, vpcRegion),
			},
			{
				// Removing vpc_region_name keeps the existing endpoint instead of replacing it.
				Config: configAWS(projectID, region, "", timeouts) + datasourcesConfig,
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

func TestAccCloudBackupPrivateEndpoint_exportBucketAWS(t *testing.T) {
	var (
		// The project is declared in the config, not taken from the shared execution projects: the other AWS tests create endpoints there in the default regions, which would satisfy the first step's validation or collide with this endpoint.
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
		clusterInfo = acc.GetClusterInfo(t, &acc.ClusterRequest{ProjectID: "mongodbatlas_project.test.id", CloudBackup: true})
		// A bucket that requires private networking needs an ACTIVE endpoint and an active cluster in its region, so all three share one region.
		region     = acc.DefaultRegion()
		bucketName = acc.RandomBucketName()
		roleName   = acc.RandomIAMRole()
		policyName = acc.RandomName()
		config     = func(withEndpoint bool, requirePrivateNetworking string) string {
			return configExportBucketAWS(&clusterInfo, orgID, projectName, region, bucketName, roleName, policyName, withEndpoint, requirePrivateNetworking)
		}
		expectBucketUpdate = resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(exportBucketName, plancheck.ResourceActionUpdate),
				plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
			},
		}
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy: func(s *terraform.State) error {
			return errors.Join(checkDestroy(s), checkDestroyExportBucket(s))
		},
		Steps: []resource.TestStep{
			{
				Config:      config(false, "true"),
				ExpectError: regexp.MustCompile("NO_ACTIVE_OBJECT_STORAGE_PRIVATE_ENDPOINT"),
			},
			{
				Config: config(true, "true"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "status", "ACTIVE"),
					resource.TestCheckResourceAttr(resourceName, "region_name", region),
					checkExportBucket(true),
				),
			},
			{
				ResourceName:      exportBucketName,
				ImportStateIdFunc: importStateIDFuncExportBucket(exportBucketName),
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           config(true, "false"),
				ConfigPlanChecks: expectBucketUpdate,
				Check:            checkExportBucket(false),
			},
			{
				Config:           config(true, "true"),
				ConfigPlanChecks: expectBucketUpdate,
				Check:            checkExportBucket(true),
			},
			{
				// Removing the attribute sends false.
				Config:           config(true, ""),
				ConfigPlanChecks: expectBucketUpdate,
				Check:            checkExportBucket(false),
			},
		},
	})
}

// configExportBucketAWS uses clusterInfo.ProjectID, a reference to the project declared here, unquoted.
func configExportBucketAWS(clusterInfo *acc.ClusterInfo, orgID, projectName, region, bucketName, roleName, policyName string, withEndpoint bool, requirePrivateNetworking string) string {
	var endpoint, attr string
	dependsOn := clusterInfo.ResourceName
	if withEndpoint {
		endpoint = fmt.Sprintf(`
			resource "mongodbatlas_cloud_backup_private_endpoint" "test" {
				project_id     = %[1]s
				cloud_provider = "AWS"
				region_name    = %[2]q
			}
		`, clusterInfo.ProjectID, region)
		dependsOn += ", " + resourceName
	}
	if requirePrivateNetworking != "" {
		attr = "require_private_networking = " + requirePrivateNetworking
	}
	project := fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id = %[1]q
			name   = %[2]q
		}
	`, orgID, projectName)
	return project + clusterInfo.TerraformStr + acc.ConfigAWSProviderWithTags() + endpoint + fmt.Sprintf(`
		resource "aws_s3_bucket" "backup" {
			bucket        = %[2]q
			region        = %[3]q
			force_destroy = true
		}

		resource "aws_iam_role" "test_role" {
			name = %[4]q
			assume_role_policy = jsonencode({
				Version = "2012-10-17"
				Statement = [{
					Effect    = "Allow"
					Principal = { AWS = mongodbatlas_cloud_provider_access_setup.setup_only.aws_config[0].atlas_aws_account_arn }
					Action    = "sts:AssumeRole"
					Condition = { StringEquals = { "sts:ExternalId" = mongodbatlas_cloud_provider_access_setup.setup_only.aws_config[0].atlas_assumed_role_external_id } }
				}]
			})
		}

		resource "aws_iam_role_policy" "test_policy" {
			name = %[5]q
			role = aws_iam_role.test_role.id
			policy = jsonencode({
				Version = "2012-10-17"
				Statement = [
					{ Effect = "Allow", Action = "s3:GetBucketLocation", Resource = aws_s3_bucket.backup.arn },
					{ Effect = "Allow", Action = "s3:PutObject", Resource = "${aws_s3_bucket.backup.arn}/*" },
				]
			})
		}

		resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
			project_id    = %[1]s
			provider_name = "AWS"
		}

		resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
			project_id = %[1]s
			role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id
			aws {
				iam_assumed_role_arn = aws_iam_role.test_role.arn
			}
			depends_on = [aws_iam_role_policy.test_policy]
		}

		resource "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
			project_id     = %[1]s
			iam_role_id    = mongodbatlas_cloud_provider_access_authorization.auth_role.role_id
			bucket_name    = aws_s3_bucket.backup.bucket
			cloud_provider = "AWS"
			%[6]s
			depends_on     = [%[7]s]
		}

		data "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
			project_id       = mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
			export_bucket_id = mongodbatlas_cloud_backup_snapshot_export_bucket.test.export_bucket_id
		}

		data "mongodbatlas_cloud_backup_snapshot_export_buckets" "test" {
			project_id = mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
		}
	`, clusterInfo.ProjectID, bucketName, conversion.MongoDBRegionToAWSRegion(region), roleName, policyName, attr, dependsOn)
}

// checkExportBucket checks the value in the bucket, both data sources and the API. The project has only this bucket, so results.0 is safe.
func checkExportBucket(requirePrivateNetworking bool) resource.TestCheckFunc {
	expected := strconv.FormatBool(requirePrivateNetworking)
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(exportBucketName, "require_private_networking", expected),
		resource.TestCheckResourceAttr(exportBucketDataSourceName, "require_private_networking", expected),
		resource.TestCheckResourceAttr(exportBucketPluralDataSourceName, "results.#", "1"),
		resource.TestCheckResourceAttr(exportBucketPluralDataSourceName, "results.0.require_private_networking", expected),
		func(s *terraform.State) error {
			rs, ok := s.RootModule().Resources[exportBucketName]
			if !ok {
				return fmt.Errorf("not found: %s", exportBucketName)
			}
			bucket, _, err := acc.ConnV2().CloudBackupsAPI.GetExportBucket(context.Background(), rs.Primary.Attributes["project_id"], rs.Primary.Attributes["export_bucket_id"]).Execute()
			if err != nil {
				return fmt.Errorf("export bucket does not exist: %w", err)
			}
			if got := bucket.GetRequirePrivateNetworking(); got != requirePrivateNetworking {
				return fmt.Errorf("export bucket requirePrivateNetworking is %t in the API, expected %t", got, requirePrivateNetworking)
			}
			return nil
		},
	)
}

func checkDestroyExportBucket(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != exportBucketType {
			continue
		}
		exportBucketID := rs.Primary.Attributes["export_bucket_id"]
		_, resp, err := acc.ConnV2().CloudBackupsAPI.GetExportBucket(context.Background(), rs.Primary.Attributes["project_id"], exportBucketID).Execute()
		if err == nil {
			return fmt.Errorf("export bucket %s still exists", exportBucketID)
		}
		if resp == nil || resp.StatusCode != http.StatusNotFound {
			return fmt.Errorf("unexpected error checking export bucket %s: %w", exportBucketID, err)
		}
	}
	return nil
}

func importStateIDFuncExportBucket(name string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("not found: %s", name)
		}
		return rs.Primary.Attributes["project_id"] + "/" + rs.Primary.Attributes["export_bucket_id"], nil
	}
}

// Until Azure is released, it is enabled per project, so run the Azure tests locally with MONGODB_ATLAS_PROJECT_ID set to a project that has it enabled.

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

	// Sequential (resource.Test, not ParallelTest): a project can have only one endpoint per storage account and region.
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
				ExpectError: regexp.MustCompile(`Attribute "role_id" must be set when cloud_provider is "AZURE"`),
			},
			{
				// The endpoint is never approved, so destroying the test case also deletes an endpoint in PENDING_ACCEPTANCE.
				Config: configAzure(projectID, serviceURL, atlasAzureAppID, servicePrincipalID, tenantID, true, "") + datasourcesConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkAzure(projectID, serviceURL, false),
					resource.TestCheckNoResourceAttr(resourceName, "storage_account_resource_id"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(pluralDataSourceName, "service_url", knownvalue.StringExact(serviceURL), map[string]knownvalue.Check{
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

	// Sequential (resource.Test, not ParallelTest): a project can have only one endpoint per storage account and region.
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
				Config: azapiProvider + storageAccount + endpoint + datasourcesConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkAzure(projectID, serviceURL, false),
					resource.TestCheckResourceAttrSet(resourceName, "storage_account_resource_id"),
				),
			},
			{
				Config: azapiProvider + storageAccount + endpoint + configAzureApproval() + datasourcesConfig,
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
	attrsMap := map[string]string{
		"project_id":     projectID,
		"cloud_provider": cloudProviderAzure,
		"service_url":    serviceURL,
		"status":         status,
	}
	attrsSet := []string{"role_id", "endpoint_id", "vpc_region_name", "storage_account_name", "private_endpoint_connection_name", "private_endpoint_resource_id"}
	return checkResourceAndDS(attrsSet, attrsMap, resource.TestCheckNoResourceAttr(resourceName, "region_name"))
}

func checkResourceAndDS(attrsSet []string, attrsMap map[string]string, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	// Attributes the endpoint may not set are compared as unset in both, and the plural data source must list the endpoint.
	for _, attr := range []string{"error_message", "storage_account_resource_id"} {
		extra = append(extra, resource.TestCheckResourceAttrPair(dataSourceName, attr, resourceName, attr))
	}
	extra = append(extra, resource.TestCheckTypeSetElemAttrPair(pluralDataSourceName, "results.*.endpoint_id", resourceName, "endpoint_id"))
	return acc.CheckRSAndDS(resourceName, new(dataSourceName), nil, attrsSet, attrsMap, append(extra, checkExists(resourceName))...)
}

func pluralChecksAWS(region string) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		acc.PluralResultCheck(pluralDataSourceName, "region_name", knownvalue.StringExact(region), map[string]knownvalue.Check{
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
	attrsMap := map[string]string{
		"project_id":      projectID,
		"cloud_provider":  cloudProviderAWS,
		"region_name":     regionName,
		"vpc_region_name": vpcRegionName,
		"status":          "ACTIVE",
	}
	return checkResourceAndDS([]string{"endpoint_id", "private_endpoint_connection_name"}, attrsMap)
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
