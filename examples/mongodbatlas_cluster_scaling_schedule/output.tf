output "weekly_schedule_id" {
  description = "Unique identifier of the weekly scaling schedule."
  value       = mongodbatlas_cluster_scaling_schedule.weekly.schedule_id
}

output "weekly_schedule_status" {
  description = "Current state of the weekly scaling schedule."
  value       = mongodbatlas_cluster_scaling_schedule.weekly.status
}

output "weekly_next_scheduled_time" {
  description = "Date and time when the weekly scaling schedule next fires."
  value       = mongodbatlas_cluster_scaling_schedule.weekly.next_scheduled_time
}

output "one_time_schedule_status" {
  description = "Current state of the one-time scaling schedule."
  value       = mongodbatlas_cluster_scaling_schedule.one_time.status
}

output "weekly_schedule_read_back" {
  description = "Weekly scaling schedule read back through the singular data source."
  value       = data.mongodbatlas_cluster_scaling_schedule.weekly.status
}

output "all_schedule_ids" {
  description = "Identifiers of all scaling schedules configured for the cluster, read through the plural data source."
  value       = [for schedule in data.mongodbatlas_cluster_scaling_schedules.this.results : schedule.schedule_id]
}
