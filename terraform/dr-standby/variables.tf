variable "dr_region" {
  description = "Regiao do ambiente espelho (Warm Standby)."
  type        = string
  default     = "us-west-2"
}

variable "aws_profile" {
  description = "Profile do ~/.aws/config usado pelo provider AWS."
  type        = string
  default     = "tf"
}

variable "primary_db_arns" {
  description = "ARN de cada RDS do primario, por servico (ngo, donation). Vem do output rds_instance_arns do terraform/."
  type        = map(string)

  validation {
    condition     = alltrue([for key in ["ngo", "donation"] : contains(keys(var.primary_db_arns), key)])
    error_message = "Informe os ARNs de ngo e donation."
  }
}

variable "project" {
  description = "Tag obrigatoria Project."
  type        = string
  default     = "SolidaryTech"

  validation {
    condition     = var.project == "SolidaryTech"
    error_message = "A politica de tags exige Project=SolidaryTech."
  }
}

variable "environment" {
  description = "Tag obrigatoria Environment."
  type        = string
  default     = "Production"
}

variable "cost_center" {
  description = "Tag obrigatoria CostCenter (FinOps)."
  type        = string
  default     = "NGO-Core"
}

variable "extra_tags" {
  description = "Tags adicionais. Nao podem sobrescrever as obrigatorias."
  type        = map(string)
  default = {
    DRRole = "warm-standby"
  }

  validation {
    condition = alltrue([
      for key in keys(var.extra_tags) : !contains(["Project", "Environment", "CostCenter"], key)
    ])
    error_message = "extra_tags nao pode sobrescrever Project, Environment ou CostCenter."
  }
}

variable "name_prefix" {
  description = "Prefixo dos recursos. O sufixo -dr evita colisao de nomes de IAM (global) com o primario."
  type        = string
  default     = "solidarytech-prod"
}

variable "vpc_cidr" {
  description = "CIDR da VPC do espelho. Diferente do primario (10.0.0.0/16) para permitir peering futuro."
  type        = string
  default     = "10.1.0.0/16"
}

variable "public_subnet_cidrs" {
  description = "2 subnets publicas, uma por AZ."
  type        = list(string)
  default     = ["10.1.0.0/20", "10.1.16.0/20"]
}

variable "cluster_version" {
  description = "Versao do Kubernetes no EKS. Mesma do primario."
  type        = string
  default     = "1.34"
}

variable "eks_public_access_cidrs" {
  description = "CIDRs autorizados no endpoint publico do EKS. Restrinja ao IP da equipe."
  type        = list(string)
  default     = ["0.0.0.0/0"]
}

variable "node_instance_types" {
  description = "Tipos de instancia do node group do espelho."
  type        = list(string)
  default     = ["t3.medium"]
}

variable "node_desired_size" {
  description = "Nos ligados no espelho. 0 = so control plane e bancos (Warm Standby economico)."
  type        = number
  default     = 0
}

variable "node_min_size" {
  description = "Minimo de nos do espelho."
  type        = number
  default     = 0
}

variable "node_max_size" {
  description = "Maximo de nos do espelho."
  type        = number
  default     = 2
}

variable "db_instance_class" {
  description = "Classe da replica de leitura do RDS (igual ao primario)."
  type        = string
  default     = "db.t3.micro"
}
