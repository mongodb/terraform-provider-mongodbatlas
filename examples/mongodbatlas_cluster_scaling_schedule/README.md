# MongoDB Atlas Cluster Scaling Schedule

This example creates a cluster and two scaling schedules for it: a recurring weekly window that scales the cluster up with provisioned IOPS, and a one-time scale-up event. Scaling schedules are immutable, so changing one means deleting and recreating the resource.

The cluster's `instance_size` is the tier the cluster starts at; the example does not schedule a return to it, so the cluster keeps the tier of the last schedule that fired. The same schedule shape scales several clusters when you share it through `locals` and create one resource per cluster with `for_each`. Configure MongoDB Atlas provider credentials with environment variables, following the [provider configuration guide's authentication methods](https://registry.terraform.io/providers/mongodb/mongodbatlas/latest/docs/guides/provider-configuration#authentication-methods), then supply the project ID:

Provisioned IOPS through `cloud_provider_options` is off by default: Atlas currently rejects schedule targets that carry it (tracked in [CLOUDP-493436](https://jira.mongodb.org/browse/CLOUDP-493436)). Set `provisioned_iops = true` once the fix lands.

```hcl
project_id = "0123456789abcdef01234567"
```

The schedule dates in `main.tf` are examples and must be in the future when you apply the configuration: `start_date` cannot be in the past and `scheduled_time` must be at most six months out. Update the dates in the `locals` block before applying.

Run the example with:

```bash
terraform init
terraform apply
```

Destroy the configuration when you finish testing so the schedules and the cluster are removed:

```bash
terraform destroy
```
