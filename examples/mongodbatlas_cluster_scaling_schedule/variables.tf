variable "project_id" {
  description = "Unique identifier of the MongoDB Atlas project."
  type        = string
}

variable "cluster_name" {
  description = "Human-readable label for the MongoDB Atlas cluster."
  type        = string
  default     = "cluster-scaling-schedule"
}

variable "cloud_provider" {
  description = "Cloud provider for the MongoDB Atlas cluster. `ebs_volume_type` applies only to AWS."
  type        = string
  default     = "AWS"
}

variable "region_name" {
  description = "Cloud provider region for the MongoDB Atlas cluster."
  type        = string
  default     = "US_EAST_1"
}

variable "instance_size" {
  description = "Initial instance size of the MongoDB Atlas cluster; the example does not schedule a return to this tier after a schedule fires."
  type        = string
  default     = "M10"
}

variable "scaling_instance_size" {
  description = "Instance size the cluster scales to when a scaling schedule fires. PROVISIONED IOPS requires Gen1 M30 or higher."
  type        = string
  default     = "M30"
}

variable "disk_size_gb" {
  description = "Storage capacity of the cluster's instance data volumes in gigabytes. PROVISIONED IOPS is bounded by the volume size, so the default supports the default `disk_iops`."
  type        = number
  default     = 40
}

variable "provisioned_iops" {
  description = "Set true to scale with provisioned IOPS through cloud_provider_options. Atlas currently rejects this in schedule targets (CLOUDP-493436), so it stays off by default until the fix lands."
  type        = bool
  default     = false
}

variable "disk_iops" {
  description = "Maximum input/output operations per second for storage attached to the nodes after scaling."
  type        = number
  default     = 2000
}

variable "time_zone_id" {
  description = "IANA time zone identifier Atlas uses to interpret the weekly `local_time`."
  type        = string
  default     = "America/New_York"
}
