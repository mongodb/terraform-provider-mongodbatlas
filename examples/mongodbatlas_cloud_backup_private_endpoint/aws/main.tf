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
