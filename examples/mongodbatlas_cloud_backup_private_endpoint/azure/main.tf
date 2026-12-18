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
