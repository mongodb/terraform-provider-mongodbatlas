# List the inbound VPC peering connections for Atlas Stream Processing that an AWS account sent toward the project's Atlas VPC.

data "mongodbatlas_stream_inbound_vpc_peering_connections" "this" {
  project_id           = var.project_id
  requester_account_id = var.requester_account_id
}

output "results" {
  description = "All inbound VPC peering connections for the requester account, including their IDs (`pcx-...`) and cloud statuses."
  value       = data.mongodbatlas_stream_inbound_vpc_peering_connections.this.results
}
