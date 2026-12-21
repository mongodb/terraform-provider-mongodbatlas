# MongoDB Atlas Cloud Backup Private Endpoint Examples

Create a private endpoint that Atlas uses to export Cloud Backup snapshots to object storage over private networking, on AWS or Azure.

## Sibling examples

- [`aws/`](aws/README.md): create a private endpoint to an S3 bucket over AWS PrivateLink.
- [`azure/`](azure/README.md): create a private endpoint to an Azure Blob Storage account over Azure Private Link, and approve the connection on the storage account.

Each example points at an existing Atlas project, creates the private endpoint, and reads it back with the singular and plural data sources.

To export snapshots over the endpoint, set `require_private_networking = true` on `mongodbatlas_cloud_backup_snapshot_export_bucket`.

To learn more, see the [Export Cloud Backup Snapshot Documentation](https://www.mongodb.com/docs/atlas/backup/cloud-backup/export/).
