provider "aws" {
  region  = var.dr_region
  profile = var.aws_profile

  # Mesma politica de tags FinOps do primario.
  default_tags {
    tags = local.common_tags
  }
}
