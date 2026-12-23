package acc

import "fmt"

func ConfigSetupAzure(projectID, atlasAzureAppID, servicePrincipalID, tenantID string) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_cloud_provider_access_setup" "test" {
		project_id = %[1]q
		provider_name = "AZURE"
		azure_config {
			atlas_azure_app_id = %[2]q
			service_principal_id = %[3]q
			tenant_id = %[4]q
		}
	 }
	`, projectID, atlasAzureAppID, servicePrincipalID, tenantID)
}

// ConfigAzureCloudProviderAccess returns Terraform config for mongodbatlas_cloud_provider_access_setup
// and mongodbatlas_cloud_provider_access_authorization resources with the "azure_setup" and "azure_auth" resource names.
func ConfigAzureCloudProviderAccess(projectID, atlasAzureAppID, servicePrincipalID, tenantID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_cloud_provider_access_setup" "azure_setup" {
			project_id    = %[1]q
			provider_name = "AZURE"

			azure_config {
				atlas_azure_app_id   = %[2]q
				service_principal_id = %[3]q
				tenant_id            = %[4]q
			}
		}

		resource "mongodbatlas_cloud_provider_access_authorization" "azure_auth" {
			project_id = %[1]q
			role_id    = mongodbatlas_cloud_provider_access_setup.azure_setup.role_id

			azure {
				atlas_azure_app_id   = %[2]q
				service_principal_id = %[3]q
				tenant_id            = %[4]q
			}
		}
	`, projectID, atlasAzureAppID, servicePrincipalID, tenantID)
}

// ConfigAzureStorageResources returns Terraform config for Azure resource group, storage account,
// storage container, and role assignment resources. The prefix parameter is used as a prefix for the
// Terraform resource names (e.g., "blob" produces "azurerm_resource_group.blob_rg").
func ConfigAzureStorageResources(prefix, resourceGroupName, storageAccountName, storageContainerName, servicePrincipalID string) string {
	return fmt.Sprintf(`
		resource "azurerm_resource_group" "%[1]s_rg" {
			name     = %[2]q
			location = "East US 2"
%[6]s
		}

		resource "azurerm_storage_account" "%[1]s_storage" {
			name                     = %[3]q
			resource_group_name      = azurerm_resource_group.%[1]s_rg.name
			location                 = azurerm_resource_group.%[1]s_rg.location
			account_tier             = "Standard"
			account_replication_type = "LRS"
%[6]s
		}

		resource "azurerm_storage_container" "%[1]s_container" {
			name               = %[4]q
			storage_account_id = azurerm_storage_account.%[1]s_storage.id
		}

		resource "azurerm_role_assignment" "%[1]s_contributor" {
			scope                = azurerm_storage_account.%[1]s_storage.id
			role_definition_name = "Storage Blob Data Contributor"
			principal_id         = %[5]q
		}
	`, prefix, resourceGroupName, storageAccountName, storageContainerName, servicePrincipalID, ConfigAzureTags("\t\t\t"))
}

// ConfigAWSExportBucketAccess returns the IAM role and cloud provider access that Atlas needs to export snapshots to an S3 bucket.
// projectID is an HCL expression (a quoted ID or a reference). Use mongodbatlas_cloud_provider_access_authorization.auth_role.role_id as the export bucket's iam_role_id.
func ConfigAWSExportBucketAccess(projectID, bucketName, roleName, policyName string) string {
	return fmt.Sprintf(`
		resource "aws_iam_role" "test_role" {
			name = %[3]q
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
			name = %[4]q
			role = aws_iam_role.test_role.id
			policy = jsonencode({
				Version = "2012-10-17"
				Statement = [
					{ Effect = "Allow", Action = "s3:GetBucketLocation", Resource = "arn:aws:s3:::%[2]s" },
					{ Effect = "Allow", Action = "s3:PutObject", Resource = "arn:aws:s3:::%[2]s/*" },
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
	`, projectID, bucketName, roleName, policyName)
}
