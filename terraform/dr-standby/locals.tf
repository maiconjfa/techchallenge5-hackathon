locals {
  mandatory_tags = {
    Project     = var.project
    Environment = var.environment
    CostCenter  = var.cost_center
  }

  common_tags = merge(
    local.mandatory_tags,
    {
      ManagedBy = "Terraform"
      DRSite    = var.dr_region
    },
    var.extra_tags,
  )

  cluster_name = "${var.name_prefix}-dr-eks"
}

data "aws_partition" "current" {}
