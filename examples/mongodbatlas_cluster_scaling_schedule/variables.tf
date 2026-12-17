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
  description = "Cloud provider for the MongoDB Atlas cluster."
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
  description = "Instance size the cluster scales to when a scaling schedule fires."
  type        = string
  default     = "M20"
}

variable "time_zone_id" {
  description = "IANA time zone identifier Atlas uses to interpret the weekly `local_time`."
  type        = string
  default     = "America/New_York"
}
