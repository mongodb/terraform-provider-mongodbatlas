# List the Azure Cloud Backup private endpoints in the project.
data "mongodbatlas_cloud_backup_private_endpoints" "this" {
  project_id     = mongodbatlas_cloud_backup_private_endpoint.this.project_id
  cloud_provider = mongodbatlas_cloud_backup_private_endpoint.this.cloud_provider
  depends_on     = [mongodbatlas_cloud_backup_private_endpoint.this]
}

output "endpoint_ids" {
  description = "IDs of all Azure Cloud Backup private endpoints in the project, read with the plural data source."
  value       = [for e in data.mongodbatlas_cloud_backup_private_endpoints.this.results : e.endpoint_id]
}
