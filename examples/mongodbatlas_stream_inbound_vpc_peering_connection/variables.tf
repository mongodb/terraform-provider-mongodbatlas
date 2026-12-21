variable "project_id" {
  description = "Unique 24-hexadecimal digit string that identifies your project"
  type        = string
}

variable "atlas_region" {
  description = "Atlas region that hosts the stream processing VPC, in the `US_EAST_1` format. The AWS provider is configured with the equivalent AWS region."
  type        = string
  default     = "US_EAST_1"
}

variable "aws_vpc_cidr_block" {
  description = "RFC 1918 CIDR block for the AWS VPC that requests the peering. It must not overlap the Atlas VPC CIDR block (exposed by the `cidr_block` attribute of the `mongodbatlas_stream_account_details` data source)."
  type        = string
  default     = "10.0.0.0/16"
}
