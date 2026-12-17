# MongoDB Atlas Cluster Scaling Schedule

This example creates a cluster and two scaling schedules for it: a recurring weekly window and a one-time scale-up event, then reads them back through the singular and plural data sources. Scaling schedules are immutable, so changing one means deleting and recreating the resource.

The cluster's `instance_size` is the tier the cluster starts at; the example does not schedule a return to it, so the cluster keeps the tier of the last schedule that fired. The same schedule shape scales several clusters when you share it through `locals` and create one resource per cluster with `for_each`. Configure MongoDB Atlas provider credentials with environment variables, following the [provider configuration guide's authentication methods](https://registry.terraform.io/providers/mongodb/mongodbatlas/latest/docs/guides/provider-configuration#authentication-methods), then supply the project ID, for example in a `terraform.tfvars` file:

```hcl
project_id = "0123456789abcdef01234567"
```

Provisioned IOPS through `cloud_provider_options` is supported by the resource but Atlas currently rejects it in schedule targets (tracked in [CLOUDP-493436](https://jira.mongodb.org/browse/CLOUDP-493436)), so it is not part of this runnable example. Once the fix lands, add it to a target as:

```hcl
  targets = [{
    electable_specs = {
      instance_size = "M30" # provisioned IOPS on AWS requires Gen1 M30 or higher
    }
    cloud_provider_options = [{
      provider_name   = "AWS"
      disk_iops       = 2000
      ebs_volume_type = "PROVISIONED"
    }]
  }]
```

Run the example with:

```bash
terraform init
terraform apply
```

Destroy the configuration when you finish testing so the schedules and the cluster are removed:

```bash
terraform destroy
```
