# MongoDB Atlas Provider — Inbound VPC Peering Connection for Atlas Stream Processing

This example accepts an inbound VPC peering connection for Atlas Stream Processing: an AWS VPC sends a peering request toward the project's Atlas VPC, and `mongodbatlas_stream_inbound_vpc_peering_connection` discovers the request, accepts it, and waits for it to become active.

## Prerequisites

- An Atlas project with an Atlas VPC in the target region: provisioned by creating a cluster or network container there. Without it, `mongodbatlas_stream_account_details` fails because there is no Atlas VPC to peer with.
- A stream processing workspace (`mongodbatlas_stream_workspace`) in the target region: Atlas only runs the periodic scan that discovers the peering request in regions where a workspace exists.
- Atlas credentials via environment variables (Service Account preferred): `MONGODB_ATLAS_CLIENT_ID` and `MONGODB_ATLAS_CLIENT_SECRET`, or the programmatic API key variables.
- AWS credentials via the standard AWS provider environment variables, such as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`.
- The AWS VPC CIDR block must be an RFC 1918 range (`10.0.0.0/8`, `172.16.0.0/12`, or `192.168.0.0/16`) and must not overlap the Atlas VPC CIDR block.
- Inbound VPC peering for stream processing is supported on AWS only.

You must set the following variable:

- `project_id`: unique 24-hexadecimal digit string that identifies your project.

## Usage

```
terraform init
terraform plan -var="project_id=<your-project-id>"
terraform apply -var="project_id=<your-project-id>"
```

Creation time depends on the periodic Atlas scan that discovers the AWS peering request, so `terraform apply` can take several minutes. If the request expires before it is accepted (see the `expiration_time` attribute), recreate the `aws_vpc_peering_connection` and apply again.

After the connection is active, use the `accepter_cidr` output to add a route to the Atlas VPC CIDR block in your VPC route tables.

## Further reading

- [Manage VPC Peering Connections](https://www.mongodb.com/docs/atlas/atlas-stream-processing/manage-vpc-peering-connections) product documentation.
- [mongodbatlas_stream_inbound_vpc_peering_connection](https://registry.terraform.io/providers/mongodb/mongodbatlas/latest/docs/resources/stream_inbound_vpc_peering_connection) resource documentation.
