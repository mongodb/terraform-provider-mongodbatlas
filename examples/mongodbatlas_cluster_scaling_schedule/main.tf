locals {
  # Update these dates so they are in the future when you apply the example: start_date cannot
  # be in the past and scheduled_time must be at most six months out.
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
        disk_size_gb  = var.disk_size_gb
        node_count    = 3
      }
      provider_name = var.cloud_provider
      priority      = 7
      region_name   = var.region_name
    }]
  }]

  # Scheduled scaling changes the cluster's specs outside Terraform, so ignore_changes
  # keeps the next apply from reverting them. When auto-scaling is enabled, Atlas may
  # adjust all three spec fields; see the advanced cluster documentation for the trade-offs.
  lifecycle {
    ignore_changes = [
      replication_specs[0].region_configs[0].electable_specs.instance_size,
      replication_specs[0].region_configs[0].electable_specs.disk_size_gb,
      replication_specs[0].region_configs[0].electable_specs.disk_iops,
      replication_specs[0].region_configs[0].electable_specs.ebs_volume_type,
    ]
  }
}

# Recurring weekly window: every Friday and Saturday at 20:00 America/New_York, the cluster
# scales to the target instance size. Scheduled scaling changes the cluster's specs outside
# Terraform, so `ignore_changes` keeps the next apply from reverting them.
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
      # PROVISIONED IOPS on AWS requires Gen1 M30 or higher.
      instance_size = var.scaling_instance_size
    }
    # Opt-in: Atlas currently rejects cloud_provider_options in schedule targets
    # (CLOUDP-493436), so keep this false unless the fix has landed. When enabled,
    # `ebs_volume_type` and configurable IOPS apply only to AWS; other providers
    # scale with their default storage configuration.
    cloud_provider_options = var.provisioned_iops ? [{
      provider_name   = var.cloud_provider
      disk_iops       = var.disk_iops
      ebs_volume_type = "PROVISIONED"
    }] : []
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
