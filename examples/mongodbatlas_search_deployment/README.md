# MongoDB Atlas Provider - Atlas Cluster with dedicated Search Nodes Deployment

This example shows how you can use Atlas Dedicated Search Nodes in Terraform. As part of it, a project and cluster resource are created as a prerequisite.

Variables Required to be set:

- `atlas_client_id`: MongoDB Atlas Service Account Client ID
- `atlas_client_secret`: MongoDB Atlas Service Account Client Secret
- `org_id`: Organization ID where the project and cluster will be created.

The search deployment enables `auto_scaling`: Atlas can raise the Search Node tier up to `max_instance_tier` under sustained load, while `specs` stays the baseline. To disable autoscaling set `auto_scaling.compute.enabled` to `false`; removing the `auto_scaling` block does not disable it.

For additional information you can visit the [Search Node Documentation](https://www.mongodb.com/docs/atlas/cluster-config/multi-cloud-distribution/#search-nodes-for-workload-isolation).