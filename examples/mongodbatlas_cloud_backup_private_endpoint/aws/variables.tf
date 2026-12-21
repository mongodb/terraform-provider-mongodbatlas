variable "project_id" {
  description = "Atlas project ID where you create the private endpoint."
  type        = string
}

variable "region_name" {
  description = "Atlas region name of the S3 bucket that you export snapshots to, for example US_EAST_1."
  type        = string
}
