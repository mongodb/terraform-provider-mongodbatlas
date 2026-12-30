variable "project_id" {
  description = "Unique 24-hexadecimal digit string that identifies your project"
  type        = string
}

variable "requester_account_id" {
  description = "AWS account ID that sent the peering requests. Atlas only returns incoming connections filtered by this account."
  type        = string
}
