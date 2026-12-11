---
subcategory: "Cloud Backups"
---

# Resource: mongodbatlas_cloud_backup_snapshot_export_bucket

`mongodbatlas_cloud_backup_snapshot_export_bucket` allows you to create an export snapshot bucket for the specified project.

The [Official MongoDB Atlas cloud provider modules](https://registry.terraform.io/namespaces/terraform-mongodbatlas-modules) for [AWS](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-aws/mongodbatlas/latest), [Azure](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-azure/mongodbatlas/latest), and [Google Cloud](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-gcp/mongodbatlas/latest) make use of this resource and simplify backup export configuration.

-> **NOTE:** To prevent errors during resource destruction, ensure that no `mongodbatlas_cloud_backup_schedule` resource that defines an automatic export policy references this resource. If you must update related `mongodbatlas_cloud_backup_schedule` resources, make these updates in isolated `terraform apply` operations first, then run the operation that destroys the `mongodbatlas_cloud_backup_snapshot_export_bucket` resource.

## Example Usage


### AWS Example

```terraform
resource "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
  project_id   = "{PROJECT_ID}"
  iam_role_id = "{IAM_ROLE_ID}"
  bucket_name = "example-bucket"
  cloud_provider = "AWS"
}
```

### Azure Example

```terraform
resource "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
  project_id   = "{PROJECT_ID}"
  role_id = "{ROLE_ID}"
  service_url = "{SERVICE_URL}"
  bucket_name = "example-bucket"
  cloud_provider = "AZURE"
}
```

### Further Examples
- [AWS Cloud Backup Snapshot Export Bucket](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_backup_snapshot_export_bucket/aws)
- [Azure Cloud Backup Snapshot Export Bucket](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_backup_snapshot_export_bucket/azure)

## Argument Reference

* `project_id` - (Required) The unique identifier of the project for the Atlas cluster, also known as `groupId` in the official documentation.
* `bucket_name` - (Required) Name of the bucket that the provided role ID is authorized to access.
* `cloud_provider` - (Required) Name of the provider of the cloud service where Atlas can access the S3 bucket.
* `iam_role_id` - Unique identifier of the role that Atlas can use to access the bucket. Required if `cloud_provider` is set to `AWS`.
* `role_id` - Unique identifier of the Azure Service Principal that Atlas can use to access the Azure Blob Storage Container. Required if `cloud_provider` is set to `AZURE`.
* `service_url` - URL that identifies the blob Endpoint of the Azure Blob Storage Account. Required if `cloud_provider` is set to `AZURE`.
* `tenant_id` - (Deprecated) This field is ignored; the `mongodbatlas_cloud_provider_access_authorization.azure.tenant_id` is used instead and returned as an attribute. UUID that identifies the Azure Active Directory Tenant ID.
* `require_private_networking` - (Optional) Indicates whether to do exports over private endpoints as opposed to public IPs. Defaults to `false`. If `true`, an active private endpoint must exist for the cloud provider and region.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `export_bucket_id` - Unique identifier of the snapshot export bucket.
* `tenant_id` - UUID that identifies the Azure Active Directory Tenant ID.

## Import

Cloud Backup Snapshot Export Backup entries can be imported using project project_id, and bucket_id (Unique identifier of the snapshot export bucket), in the format `{project_id}/{id}`, e.g.

```
terraform import mongodbatlas_cloud_backup_snapshot_export_bucket.test 5d0f1f73cf09a29120e173cf/5d116d82014b764445b2f9b5
```

The legacy `{project_id}-{id}` format is still accepted but deprecated.

For more information see: [MongoDB Atlas API Reference.](https://www.mongodb.com/docs/atlas/reference/api/cloud-backup/export/create-one-export-bucket/)
