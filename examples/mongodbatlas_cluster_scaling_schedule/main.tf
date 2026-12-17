locals {
  # Update these dates so they are in the future when you apply the example: start_date and
  # scheduled_time cannot be in the past or more than six months out.
  weekly_start_date = "2027-01-15"
  weekly_end_date   = "2027-06-30"
  one_time_time     = "2027-01-15T08:00:00Z"
}

resource "mongodbatlas_advanced_cluster" "this" {
  project_id   = var.project_id
  name         = var.cluster_name
  cluster_type = "REPLICASET"

  replication_specs = [{
    region_configs = [{
      electable_specs = {
        instance_size = var.instance_size
        node_count    = 3
      }
      provider_name = var.cloud_provider
      priority      = 7
      region_name   = var.region_name
    }]
  }]

  # Scheduled scaling changes the cluster's specs outside Terraform, so ignore_changes
  # keeps the next apply from reverting them. See the advanced cluster documentation
  # for the trade-offs of ignoring spec drift.
  lifecycle {
    ignore_changes = [
      replication_specs[0].region_configs[0].electable_specs.instance_size,
      replication_specs[0].region_configs[0].electable_specs.disk_iops,
      replication_specs[0].region_configs[0].electable_specs.disk_size_gb,
    ]
  }
}

# Recurring weekly window: every Friday and Saturday at 20:00 America/New_York, the cluster
# scales to the target instance size.
resource "mongodbatlas_cluster_scaling_schedule" "weekly" {
  project_id   = mongodbatlas_advanced_cluster.this.project_id
  cluster_name = mongodbatlas_advanced_cluster.this.name

  schedule = {
    type         = "WEEKLY"
    days_of_week = ["FRIDAY", "SATURDAY"]
    local_time   = "20:00"
    time_zone_id = var.time_zone_id
    start_date   = local.weekly_start_date
    end_date     = local.weekly_end_date
  }

  targets = [{
    electable_specs = {
      instance_size = var.scaling_instance_size
    }
  }]
}

# One-time scale-up event: the cluster scales once at the scheduled UTC time.
resource "mongodbatlas_cluster_scaling_schedule" "one_time" {
  project_id   = mongodbatlas_advanced_cluster.this.project_id
  cluster_name = mongodbatlas_advanced_cluster.this.name

  schedule = {
    type           = "ONE_TIME"
    scheduled_time = local.one_time_time
  }

  targets = [{
    electable_specs = {
      instance_size = var.scaling_instance_size
    }
  }]
}

# Read back the weekly schedule by its ID.
data "mongodbatlas_cluster_scaling_schedule" "weekly" {
  project_id   = mongodbatlas_cluster_scaling_schedule.weekly.project_id
  cluster_name = mongodbatlas_cluster_scaling_schedule.weekly.cluster_name
  schedule_id  = mongodbatlas_cluster_scaling_schedule.weekly.schedule_id
}

# Read back all schedules configured for the cluster.
data "mongodbatlas_cluster_scaling_schedules" "this" {
  project_id   = mongodbatlas_cluster_scaling_schedule.weekly.project_id
  cluster_name = mongodbatlas_cluster_scaling_schedule.weekly.cluster_name

  # Every argument is known at plan time, so this stops Terraform from reading the data source
  # before the cluster and schedule exist.
  depends_on = [
    mongodbatlas_cluster_scaling_schedule.weekly,
    mongodbatlas_cluster_scaling_schedule.one_time,
  ]
}
