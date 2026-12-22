# Accept an inbound VPC peering connection for Atlas Stream Processing: an AWS VPC sends the peering request toward the project's Atlas VPC and this resource accepts and tracks it.

data "aws_caller_identity" "current" {}

resource "aws_vpc" "app" {
  cidr_block = var.aws_vpc_cidr_block

  tags = {
    Name = "inbound-vpc-peering-example"
  }
}

data "mongodbatlas_stream_account_details" "atlas" {
  project_id     = var.project_id
  cloud_provider = "aws"
  region_name    = var.atlas_region
}

# The customer side initiates the peering request; Atlas accepts it through the
# mongodbatlas_stream_inbound_vpc_peering_connection resource below.
resource "aws_vpc_peering_connection" "to_atlas" {
  vpc_id        = aws_vpc.app.id
  peer_owner_id = data.mongodbatlas_stream_account_details.atlas.aws_account_id
  peer_vpc_id   = data.mongodbatlas_stream_account_details.atlas.vpc_id
  auto_accept   = false

  tags = {
    Name = "app-to-atlas"
  }
}

resource "mongodbatlas_stream_inbound_vpc_peering_connection" "this" {
  project_id           = var.project_id
  requester_account_id = data.aws_caller_identity.current.account_id
  requester_vpc_id     = aws_vpc.app.id
  # Set the accepter VPC so the request is matched against the right Atlas VPC when the
  # requester VPC could peer with several Atlas stream processing regions.
  accepter_vpc_id = data.mongodbatlas_stream_account_details.atlas.vpc_id

  depends_on = [aws_vpc_peering_connection.to_atlas]
}

output "connection_id" {
  description = "AWS peering connection ID (`pcx-...`) of the accepted connection."
  value       = mongodbatlas_stream_inbound_vpc_peering_connection.this.id
}

output "cloud_status" {
  description = "Status of the connection in AWS once accepted."
  value       = mongodbatlas_stream_inbound_vpc_peering_connection.this.cloud_status
}

output "accepter_cidr" {
  description = "CIDR block of the Atlas VPC; add it to the app VPC route tables so traffic reaches Atlas."
  value       = mongodbatlas_stream_inbound_vpc_peering_connection.this.accepter_cidr
}
