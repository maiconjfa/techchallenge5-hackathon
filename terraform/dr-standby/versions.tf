terraform {
  required_version = ">= 1.6.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.60"
    }
  }

  # Estado separado do primario. Nunca compartilhar o state com terraform/.
  # backend "s3" {}
}
