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
