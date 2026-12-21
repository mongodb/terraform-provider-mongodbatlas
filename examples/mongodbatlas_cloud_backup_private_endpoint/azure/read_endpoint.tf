# Read the private endpoint back by its endpoint ID after the connection is approved.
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
