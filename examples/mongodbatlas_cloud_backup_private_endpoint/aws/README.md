# MongoDB Atlas Cloud Backup Private Endpoint for AWS Example

Create a private endpoint that Atlas uses to export Cloud Backup snapshots to an AWS S3 bucket over AWS PrivateLink.
The example also shows how to read the endpoint back with the singular and plural data sources.

Atlas deploys the VPC interface endpoint in its own AWS account, so this example uses only the MongoDB Atlas provider.

## Prerequisites

- A MongoDB Atlas Service Account with the Project Owner role on the project.
- An existing Atlas project.
- An S3 bucket for snapshot exports. Set `region_name` to the bucket's region.

To learn more, see the [Export Cloud Backup Snapshots to AWS S3 Documentation](https://www.mongodb.com/docs/atlas/backup/cloud-backup/export/aws-s3/).

## Resources Created

This example creates the following resources:

- MongoDB Atlas Cloud Backup private endpoint for AWS.

## Usage

**1\. Set your MongoDB Atlas credentials.**

```bash
export MONGODB_ATLAS_CLIENT_ID="<ATLAS_CLIENT_ID>"
export MONGODB_ATLAS_CLIENT_SECRET="<ATLAS_CLIENT_SECRET>"
```

**2\. Create a `terraform.tfvars` file.**

```hcl
project_id  = "your-project-id"
region_name = "US_EAST_1"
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

Apply returns when the endpoint `status` is `ACTIVE`. The `endpoint_status` and `endpoint_ids` outputs show the endpoint as read by the data sources.

To export snapshots over the endpoint, set `require_private_networking = true` on a `mongodbatlas_cloud_backup_snapshot_export_bucket` for the S3 bucket.

**5\. Destroy the resources.**

When you no longer need the endpoint, destroy it.

```bash
terraform destroy
```
