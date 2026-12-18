# Create a private endpoint that Atlas uses to export Cloud Backup snapshots to an AWS S3 bucket over AWS PrivateLink.
resource "mongodbatlas_cloud_backup_private_endpoint" "this" {
  project_id     = var.project_id
  cloud_provider = "AWS"
  region_name    = var.region_name
}
