---
subcategory: "Cloud Backups"
---

# Resource: mongodbatlas_cloud_backup_private_endpoint

`mongodbatlas_cloud_backup_private_endpoint` provides a resource to create a private endpoint that Atlas uses to export Cloud Backup snapshots to object storage over private networking.

To export snapshots over the endpoint, set `require_private_networking = true` on `mongodbatlas_cloud_backup_snapshot_export_bucket`. When you create the export bucket, Atlas requires an `ACTIVE` private endpoint and an active cluster in the bucket's region.

~> **Note:** The private endpoint can't be updated. Changing `project_id`, `cloud_provider`, `region_name`, `role_id`, `service_url`, or `storage_account_resource_id`, or setting `vpc_region_name` to a different region, destroys the endpoint and creates a new one. Create waits until `status` is no longer `INITIATING`.

~> **Note:** For Azure, create returns when `status` is `PENDING_ACCEPTANCE`. You then approve the private endpoint connection on your storage account, and Atlas sets `status` to `ACTIVE` once it detects the approval.

## Example Usage

### AWS

The following example creates a private endpoint to an S3 bucket, then reads it back with the singular and plural data sources.

```terraform
# Create a private endpoint that Atlas uses to export Cloud Backup snapshots to an AWS S3 bucket over AWS PrivateLink.
resource "mongodbatlas_cloud_backup_private_endpoint" "this" {
  project_id     = var.project_id
  cloud_provider = "AWS"
  region_name    = var.region_name
}

data "mongodbatlas_cloud_backup_private_endpoint" "this" {
  project_id     = mongodbatlas_cloud_backup_private_endpoint.this.project_id
  cloud_provider = mongodbatlas_cloud_backup_private_endpoint.this.cloud_provider
  endpoint_id    = mongodbatlas_cloud_backup_private_endpoint.this.endpoint_id
}

output "endpoint_status" {
  description = "Status of the private endpoint, read back with the singular data source."
  value       = data.mongodbatlas_cloud_backup_private_endpoint.this.status
}

data "mongodbatlas_cloud_backup_private_endpoints" "this" {
  project_id     = mongodbatlas_cloud_backup_private_endpoint.this.project_id
  cloud_provider = mongodbatlas_cloud_backup_private_endpoint.this.cloud_provider
  depends_on     = [mongodbatlas_cloud_backup_private_endpoint.this]
}

output "endpoint_ids" {
  description = "IDs of all AWS Cloud Backup private endpoints in the project, read with the plural data source."
  value       = [for e in data.mongodbatlas_cloud_backup_private_endpoints.this.results : e.endpoint_id]
}
```

### Azure

The following example creates a private endpoint to an Azure Blob Storage account, approves the connection on the storage account with the `azapi` provider, then reads the endpoint back with the singular and plural data sources.

```terraform
# Create a private endpoint that Atlas uses to export Cloud Backup snapshots to an Azure Blob Storage account over Azure Private Link, and approve the connection on the storage account.
resource "mongodbatlas_cloud_backup_private_endpoint" "this" {
  project_id                  = var.project_id
  cloud_provider              = "AZURE"
  service_url                 = var.service_url
  role_id                     = var.role_id
  storage_account_resource_id = var.storage_account_resource_id
}

# Approve the private endpoint connection from Atlas on the storage account.
data "azapi_resource_list" "connections" {
  type                   = "Microsoft.Storage/storageAccounts/privateEndpointConnections@2023-05-01"
  parent_id              = var.storage_account_resource_id
  response_export_values = ["*"]
  depends_on             = [mongodbatlas_cloud_backup_private_endpoint.this]
}

resource "azapi_update_resource" "approval" {
  type = "Microsoft.Storage/storageAccounts/privateEndpointConnections@2023-05-01"
  resource_id = one([
    for c in jsondecode(data.azapi_resource_list.connections.output).value : c.id
    if endswith(c.properties.privateEndpoint.id, "/${mongodbatlas_cloud_backup_private_endpoint.this.private_endpoint_connection_name}")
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

data "mongodbatlas_cloud_backup_private_endpoint" "this" {
  project_id     = mongodbatlas_cloud_backup_private_endpoint.this.project_id
  cloud_provider = mongodbatlas_cloud_backup_private_endpoint.this.cloud_provider
  endpoint_id    = mongodbatlas_cloud_backup_private_endpoint.this.endpoint_id
  depends_on     = [azapi_update_resource.approval]
}

output "endpoint_status" {
  description = "Status of the private endpoint, read back with the singular data source."
  value       = data.mongodbatlas_cloud_backup_private_endpoint.this.status
}

data "mongodbatlas_cloud_backup_private_endpoints" "this" {
  project_id     = mongodbatlas_cloud_backup_private_endpoint.this.project_id
  cloud_provider = mongodbatlas_cloud_backup_private_endpoint.this.cloud_provider
  depends_on     = [mongodbatlas_cloud_backup_private_endpoint.this]
}

output "endpoint_ids" {
  description = "IDs of all Azure Cloud Backup private endpoints in the project, read with the plural data source."
  value       = [for e in data.mongodbatlas_cloud_backup_private_endpoints.this.results : e.endpoint_id]
}
```

### Further Examples
- [AWS Cloud Backup Private Endpoint](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_backup_private_endpoint/aws)
- [Azure Cloud Backup Private Endpoint](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_backup_private_endpoint/azure)

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `cloud_provider` (String) Human-readable label that identifies the cloud provider for the private endpoint to create.
- `project_id` (String) Unique 24-hexadecimal digit string that identifies your project, also known as `groupId` in the official documentation.

### Optional

- `delete_on_create_timeout` (Boolean) Indicates whether to delete the resource being created if a timeout is reached when waiting for completion. When set to `true` and timeout occurs, it triggers the deletion and returns immediately without waiting for deletion to complete. When set to `false`, the timeout will not trigger resource deletion. If you suspect a transient error when the value is `true`, wait before retrying to allow resource deletion to finish. Default is `true`.
- `timeouts` (Attributes) (see [below for nested schema](#nestedatt--timeouts))

<!-- polymorphic attributes restructured by docpostprocess -->
The following attributes depend on the value of `cloud_provider`:

#### `AWS`

Required:
- `region_name` (String) Cloud provider region of the S3 bucket that the Object Storage private endpoint accesses. For same-region endpoints, this is also the region where the VPC interface endpoint is deployed.

Optional:
- `vpc_region_name` (String) Cloud provider region in which the private endpoint is deployed. Omit to deploy the endpoint in the same region as the storage (same-region endpoint): the S3 bucket for AWS, or the storage account resolved from `service_url` for Azure. Set to a different region from the storage to create a cross-region endpoint. The private endpoint serves exports only from clusters in the region it is deployed in; for storage in a different region from your clusters, set `vpc_region_name` to a cluster region.

#### `AZURE`

Required:
- `role_id` (String) Unique 24-hexadecimal digit string that identifies the Azure Cloud Provider Access Service Principal that MongoDB Cloud uses to access the Azure Storage Account. This is a Cloud Provider Access role ID from your project's Cloud Provider Access configuration (returned by the Cloud Provider Access roles API). Enabled per project via a feature flag; see the Azure PrivateLink exports documentation for early access. Contact MongoDB to become an early adopter.
- `service_url` (String) URL of the Azure Storage Account for the private endpoint. For example: `https://examplestorageaccount.blob.core.windows.net/exportcontainer`. Only standard endpoints (with `blob.core.windows.net`) are supported. Enabled per project via a feature flag; see the Azure PrivateLink exports documentation for early access. Contact MongoDB to become an early adopter.

Optional:
- `storage_account_resource_id` (String) ARM resource ID of the Azure Storage Account that the private endpoint connects to. Optional: provide it when the Cloud Provider Access service principal is scoped to the storage account, so MongoDB Cloud reads the account directly by resource ID instead of enumerating subscriptions. Must reference the same storage account as `serviceUrl`. Enabled per project via a feature flag; see the Azure PrivateLink exports documentation for early access. Contact MongoDB to become an early adopter.
- `vpc_region_name` (String) Cloud provider region in which the private endpoint is deployed. Omit to deploy the endpoint in the same region as the storage (same-region endpoint): the S3 bucket for AWS, or the storage account resolved from `service_url` for Azure. Set to a different region from the storage to create a cross-region endpoint. The private endpoint serves exports only from clusters in the region it is deployed in; for storage in a different region from your clusters, set `vpc_region_name` to a cluster region.

### Read-Only

- `endpoint_id` (String) Unique 24-hexadecimal digit string that identifies the Private Endpoint Service.
- `error_message` (String) Error message for failures associated with the Object Storage private endpoint.
- `status` (String) State of the Object Storage private endpoint.

<!-- polymorphic attributes restructured by docpostprocess -->
The following attributes depend on the value of `cloud_provider`:

#### `AWS`

Optional:
- `private_endpoint_connection_name` (String) Connection name of the Private Endpoint.

#### `AZURE`

Optional:
- `private_endpoint_connection_name` (String) Connection name of the Private Endpoint.
- `private_endpoint_resource_id` (String) Cloud provider resource ID of the private endpoint. Returned for Azure private endpoints once the endpoint has been provisioned.
- `storage_account_name` (String) Name of the Azure Storage Account the private endpoint is attached to. Returned for Azure private endpoints only.

<a id="nestedatt--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.

## Import

You can import a Cloud Backup private endpoint using the project ID, the cloud provider, and the endpoint ID, separated by slashes, for example:

```
$ terraform import mongodbatlas_cloud_backup_private_endpoint.this 650972848269185c55f40ca1/AWS/6789abcd1234ef5678901234
```

For more information see: [MongoDB Atlas API - Cloud Backups](https://www.mongodb.com/docs/api/doc/atlas-admin-api-v2/group/endpoint-cloud-backups) Documentation.
