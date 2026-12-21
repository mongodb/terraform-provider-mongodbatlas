provider "mongodbatlas" {}

provider "aws" {
  # The AWS provider region must match the Atlas region (var.atlas_region) because
  # VPC peering connections are regional.
  region = lower(replace(var.atlas_region, "_", "-"))
}
