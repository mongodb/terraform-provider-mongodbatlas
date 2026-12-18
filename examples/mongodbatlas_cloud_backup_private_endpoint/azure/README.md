# MongoDB Atlas Cloud Backup Private Endpoint for Azure Example

Create a private endpoint that Atlas uses to export Cloud Backup snapshots to an Azure Blob Storage account over Azure Private Link, and approve the connection on the storage account.
The example also shows how to read the endpoint back with the singular and plural data sources.

Atlas creates the endpoint with `status` `PENDING_ACCEPTANCE`. Atlas doesn't approve the connection on your storage account, so this example approves it with the `azapi_update_resource` resource. Atlas then sets `status` to `ACTIVE` once it detects the approval.

## Prerequisites

- A MongoDB Atlas Service Account with the Project Owner role on the project.
- An existing Atlas project.
- An Azure service principal set up for Atlas access in the project. Set `role_id` to its Cloud Provider Access role ID. To set it up, see [Set Up and Manage Azure Service Principal Access](https://www.mongodb.com/docs/atlas/security/set-up-azure-access/) or use the `mongodbatlas_cloud_provider_access_setup` and `mongodbatlas_cloud_provider_access_authorization` resources.
- An Azure storage account, with the *Reader* role assigned to that service principal, scoped to the storage account.
- An Azure identity that can approve private endpoint connections on the storage account. The `azapi` provider uses it.

To learn more, see the [Export Cloud Backup Snapshots to Azure Blob Storage Documentation](https://www.mongodb.com/docs/atlas/backup/cloud-backup/export/azure-blob-storage/).

## Resources Created

This example creates or updates the following resources:

- MongoDB Atlas Cloud Backup private endpoint for Azure.
- Approval of the private endpoint connection on your storage account.

## Usage

**1\. Set your MongoDB Atlas and Azure credentials.**

```bash
export MONGODB_ATLAS_CLIENT_ID="<ATLAS_CLIENT_ID>"
export MONGODB_ATLAS_CLIENT_SECRET="<ATLAS_CLIENT_SECRET>"
export ARM_SUBSCRIPTION_ID="<AZURE_SUBSCRIPTION_ID>"
export ARM_TENANT_ID="<AZURE_TENANT_ID>"
export ARM_CLIENT_ID="<AZURE_CLIENT_ID>"
export ARM_CLIENT_SECRET="<AZURE_CLIENT_SECRET>"
```

**2\. Create a `terraform.tfvars` file.**

```hcl
project_id                  = "your-project-id"
role_id                     = "your-cloud-provider-access-role-id"
service_url                 = "https://examplestorageaccount.blob.core.windows.net"
storage_account_resource_id = "/subscriptions/<subscription-id>/resourceGroups/<resource-group-name>/providers/Microsoft.Storage/storageAccounts/examplestorageaccount"
```

**3\. Review the Terraform plan.**

```bash
terraform init
terraform plan
```

**4\. Run the Terraform apply.**

```bash
terraform apply
```

Apply creates the endpoint and approves the connection. The `endpoint_status` output can still show `PENDING_ACCEPTANCE` until Atlas detects the approval. To check the status again, run:

```bash
terraform apply -refresh-only
```

Alternatively, you can approve the connection yourself instead of with `azapi_update_resource`: in the Azure portal, go to your storage account, then **Networking** > **Private endpoint connections**, and approve the pending connection from Atlas. In that case, remove `data "azapi_resource_list" "connections"`, `azapi_update_resource.approval`, and the `azapi` provider from the example, and skip the `ARM_*` exports.

To export snapshots over the endpoint, wait until `status` is `ACTIVE`, then set `require_private_networking = true` on a `mongodbatlas_cloud_backup_snapshot_export_bucket` for the storage account.

**5\. Destroy the resources.**

When you no longer need the endpoint, destroy it.

```bash
terraform destroy
```
