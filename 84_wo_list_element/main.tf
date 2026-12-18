provider "mongodbatlas" {}

locals {
  auth_v1                 = { name = "Authorization", value_wo = "Bearer poc-auth-1", wo_version = 1 }
  auth_v2                 = { name = "Authorization", value_wo = "Bearer poc-auth-2", wo_version = 2 }
  trace_v1                = { name = "X-Trace", value_wo = "poc-trace-1", wo_version = 1 }
  trace_v1_changed_secret = merge(local.trace_v1, { value_wo = "poc-trace-UNSENT" })

  steps = {
    1 = [local.auth_v1]                                # create: state must hold no secret
    2 = [local.trace_v1, local.auth_v1]                # insert at index 0: update sends both secrets
    3 = [local.trace_v1, local.auth_v2]                # bump one version: update sends both secrets
    4 = [local.trace_v1_changed_secret, local.auth_v2] # secret change without version bump: no changes expected
    5 = [local.auth_v2, local.trace_v1]                # reorder: update sends both secrets
  }
}

resource "mongodbatlas_project" "this" {
  name   = "wo-list-element-poc"
  org_id = var.org_id
}

resource "mongodbatlas_log_integration" "this" {
  project_id            = mongodbatlas_project.this.id
  type                  = "OTEL_LOG_EXPORT"
  log_types             = ["MONGOD"]
  otel_endpoint         = "https://192.0.2.1/v1/logs" # dummy endpoint that passes the API validity check
  otel_supplied_headers = local.steps[var.step]
}
