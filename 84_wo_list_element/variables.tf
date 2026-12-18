variable "org_id" {
  description = "Atlas organization ID for the PoC project."
  type        = string
}

variable "step" {
  description = "Scenario applied in order against the same state. See locals.steps in main.tf."
  type        = number
  default     = 1
}
