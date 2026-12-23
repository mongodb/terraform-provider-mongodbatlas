---
subcategory: "Cloud Provider Access"
---

# Resource: mongodbatlas_cloud_provider_access_authorization

## Cloud Provider Access Configuration Paths

The Terraform MongoDB Atlas Provider offers a two-resource path to perform an authorization for a cloud provider role.
- The first resource, [`mongodbatlas_cloud_provider_access_setup`](cloud_provider_access_setup), only generates the initial configuration (create, delete operations).
- The second resource, `mongodbatlas_cloud_provider_access_authorization`, helps to perform the authorization using the `role_id` of the first resource.

This path is helpful in a multi-provider Terraform file, and allows for a single and decoupled apply. 
See example of this two-resource path option with AWS Cloud [here](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/aws), AZURE Cloud [here](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/azure) and GCP Cloud [here](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/gcp).


## mongodbatlas_cloud_provider_access_authorization

This is the second resource in the two-resource path as described above.

The [Official MongoDB Atlas cloud provider modules](https://registry.terraform.io/namespaces/terraform-mongodbatlas-modules) for [AWS](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-aws/mongodbatlas/latest), [Azure](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-azure/mongodbatlas/latest), and [Google Cloud](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/atlas-gcp/mongodbatlas/latest) make use of this resource and simplify cloud provider access configuration.

`mongodbatlas_cloud_provider_access_authorization` allows you to authorize an AWS, AZURE or GCP IAM roles in Atlas.

-> **IMPORTANT:** Changes to `project_id` or `role_id` will result in the destruction and recreation of the authorization resource. This action happens as these fields uniquely identify the authorization and cannot be modified in-place.

## Example Usage with AWS
```terraform

resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
   project_id = "64259ee860c43338194b0f8e"
   provider_name = "AWS"
}

resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
   project_id =  mongodbatlas_cloud_provider_access_setup.setup_only.project_id
   role_id    =  mongodbatlas_cloud_provider_access_setup.setup_only.role_id

   aws {
      iam_assumed_role_arn = "arn:aws:iam::<AWS_ACCOUNT_ID>:role/test-user-role"
   }
}

```

## Example Usage with Azure

```terraform

resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
   project_id = "64259ee860c43338194b0f8e"
   provider_name = "AZURE"
   azure_config {
      atlas_azure_app_id = "9f2deb0d-be22-4524-a403-df531868bac0"
      service_principal_id = "22f1d2a6-d0e9-482a-83a4-b8dd7dddc2c1"
      tenant_id = "91402384-d71e-22f5-22dd-759e272cdc1c"
	}
}


resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
   project_id =  mongodbatlas_cloud_provider_access_setup.setup_only.project_id
   role_id    =  mongodbatlas_cloud_provider_access_setup.setup_only.role_id

   azure {
      atlas_azure_app_id = "9f2deb0d-be22-4524-a403-df531868bac0"
      service_principal_id = "22f1d2a6-d0e9-482a-83a4-b8dd7dddc2c1"
      tenant_id = "91402384-d71e-22f5-22dd-759e272cdc1c"
   }
}

```

## Example Usage with GCP

```terraform

resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
  project_id = "64259ee860c43338194b0f8e"
  provider_name = "GCP"
}

resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
  project_id =  mongodbatlas_cloud_provider_access_setup.setup_only.project_id
  role_id    =  mongodbatlas_cloud_provider_access_setup.setup_only.role_id
}
```

### Further Examples
- [AWS Cloud Provider Access](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/aws)
- [Azure Cloud Provider Access](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/azure)
- [GCP Cloud Provider Access](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_cloud_provider_access/gcp)


## Argument Reference

* `project_id` - (Required) The unique ID for the project, also known as `groupId` in the official documentation. **WARNING**: Changing the `project_id` will result in destruction of the existing authorization resource and the creation of a new authorization resource.
* `role_id`    - (Required) The unique ID of this role returned by the mongodb atlas api. **WARNING**: Changing the `role_id` will result in destruction of the existing authorization resource and the creation of a new authorization resource.

Conditional 
* `aws`
   * `iam_assumed_role_arn` - (Required) ARN of the IAM Role that Atlas assumes when accessing resources in your AWS account. This value is required after the creation (register of the role) as part of [Set Up Unified AWS Access](https://www.mongodb.com/docs/atlas/security/set-up-unified-aws-access/#set-up-unified-aws-access).
* `azure`
   * `atlas_azure_app_id` - (Required) Azure Active Directory Application ID of Atlas.
   * `service_principal_id` - (Required) UUID string that identifies the Azure Service Principal.
   * `tenant_id` - (Required) UUID String that identifies the Azure Active Directory Tenant ID.

## Attributes Reference

* `id`               - Unique identifier used by terraform for internal management.
* `authorized_date`  - Date on which this role was authorized.
* `feature_usages`   - Atlas features this AWS IAM role is linked to.
   * `feature_type` - The feature type, such as `ATLAS_DATA_LAKE`, `EXPORT_SNAPSHOT`, `ATLAS_LOG_INTEGRATION`, `PUSH_BASED_LOG_EXPORT`, `ENCRYPTION_AT_REST`, or `OBJECT_STORAGE_PRIVATE_ENDPOINT`.
   * `feature_id`   - Map with the identifiers of the feature usage. The API populates only the keys that apply to the feature type; the remaining keys are omitted (null):
      * `project_id`         - Unique 24-hexadecimal digit string that identifies your project.
      * `bucket_name`        - Name of the AWS S3 bucket to which your logs will be exported to (`PUSH_BASED_LOG_EXPORT` only).
      * `name`               - Human-readable label that identifies the federated database instance (`ATLAS_DATA_LAKE` only).
      * `config_id`          - Unique 24-hexadecimal digit string that identifies the Atlas log integration configuration (`ATLAS_LOG_INTEGRATION` only).
      * `sink_name`          - Human-readable label that identifies the sink, such as an S3/GCS bucket or Azure container name (`ATLAS_LOG_INTEGRATION` only).
      * `export_bucket_id`   - Unique 24-hexadecimal digit string that identifies the AWS S3 bucket to which you export your snapshots (`EXPORT_SNAPSHOT` only).
      * `private_endpoint_id` - Unique 24-hexadecimal digit string that identifies the object storage private endpoint.
* `gcp`
   * `service_account_for_atlas` - Email address for the Google Service Account created by Atlas.



## Import mongodbatlas_cloud_provider_access_authorization

You cannot import the Cloud Provider Access Authorization resource into Terraform. Instead, if the associated role is already authorized, you can recreate the resource without any adverse effects.
