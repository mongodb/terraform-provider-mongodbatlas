terraform {
  required_version = ">= 1.11" # write-only attributes
  required_providers {
    mongodbatlas = {
      source  = "mongodb/mongodbatlas"
      version = "~> 2.7"
    }
  }
}
