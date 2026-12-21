variable "project_id" {
  description = "Atlas project ID where you create the private endpoint."
  type        = string
}

variable "role_id" {
  description = "Atlas Cloud Provider Access role ID of the Azure service principal that Atlas uses to access the storage account."
  type        = string
}

variable "service_url" {
  description = "Blob service endpoint of the Azure storage account, for example https://examplestorageaccount.blob.core.windows.net."
  type        = string
}

variable "storage_account_resource_id" {
  description = "Azure Resource Manager resource ID of the storage account that service_url points to."
  type        = string
}
