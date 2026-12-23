# -----------------------------------------------------------------------------
# Warm Standby (DR Opcao B): ambiente espelho em outra regiao.
#   - VPC, sub-redes e SGs proprios (nao ha peering com o primario).
#   - EKS com control plane ligado e nos zerados (node_desired_size = 0).
#   - RDS: replicas de leitura cross-region dos bancos do primario.
#     Promover uma replica a primaria e o passo manual de failover.
# Ambiente de apresentacao: destruido via terraform destroy (ver dr/warm-standby).
# -----------------------------------------------------------------------------

data "aws_availability_zones" "dr" {
  state = "available"
}

# KMS gerenciado do RDS na regiao destino. Replica cross-region de banco
# criptografado precisa de uma chave da regiao de destino.
data "aws_kms_alias" "rds" {
  name = "alias/aws/rds"
}

# -----------------------------------------------------------------------------
# Rede
# -----------------------------------------------------------------------------

resource "aws_vpc" "dr" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-vpc"
  })
}

resource "aws_internet_gateway" "dr" {
  vpc_id = aws_vpc.dr.id

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-igw"
  })
}

resource "aws_subnet" "public" {
  count = length(var.public_subnet_cidrs)

  vpc_id                  = aws_vpc.dr.id
  cidr_block              = var.public_subnet_cidrs[count.index]
  availability_zone       = data.aws_availability_zones.dr.names[count.index]
  map_public_ip_on_launch = true

  tags = merge(local.common_tags, {
    Name                                          = "${var.name_prefix}-dr-public-${count.index}"
    "kubernetes.io/role/elb"                      = "1"
    "kubernetes.io/cluster/${local.cluster_name}" = "shared"
  })
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.dr.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.dr.id
  }

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-public-rt"
  })
}

resource "aws_route_table_association" "public" {
  count = length(aws_subnet.public)

  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}

# -----------------------------------------------------------------------------
# Security groups
# -----------------------------------------------------------------------------

resource "aws_security_group" "cluster" {
  name        = "${var.name_prefix}-dr-eks-cluster"
  description = "Control plane do EKS espelho ${local.cluster_name}"
  vpc_id      = aws_vpc.dr.id

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-eks-cluster-sg"
  })
}

resource "aws_security_group" "nodes" {
  name        = "${var.name_prefix}-dr-eks-nodes"
  description = "Nos do EKS espelho ${local.cluster_name}"
  vpc_id      = aws_vpc.dr.id

  egress {
    description = "Saida para internet, ECR, SQS, DynamoDB e RDS"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-eks-nodes-sg"
  })
}

resource "aws_vpc_security_group_ingress_rule" "nodes_from_nodes" {
  security_group_id            = aws_security_group.nodes.id
  referenced_security_group_id = aws_security_group.nodes.id
  ip_protocol                  = "-1"
  description                  = "Trafego entre os nos"
}

resource "aws_vpc_security_group_ingress_rule" "cluster_from_nodes" {
  security_group_id            = aws_security_group.cluster.id
  referenced_security_group_id = aws_security_group.nodes.id
  ip_protocol                  = "tcp"
  from_port                    = 443
  to_port                      = 443
  description                  = "Nos para control plane (HTTPS)"
}

resource "aws_vpc_security_group_ingress_rule" "nodes_from_cluster" {
  security_group_id            = aws_security_group.nodes.id
  referenced_security_group_id = aws_security_group.cluster.id
  ip_protocol                  = "tcp"
  from_port                    = 1025
  to_port                      = 65535
  description                  = "Control plane para nos (webhooks e kubelet)"
}

resource "aws_security_group" "rds" {
  name        = "${var.name_prefix}-dr-rds"
  description = "PostgreSQL das replicas do espelho"
  vpc_id      = aws_vpc.dr.id

  ingress {
    description     = "PostgreSQL a partir dos nos do EKS espelho"
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [aws_security_group.nodes.id]
  }

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-rds-sg"
  })
}

# -----------------------------------------------------------------------------
# IAM (nomes com sufixo -dr: IAM e global na conta)
# -----------------------------------------------------------------------------

data "aws_iam_policy_document" "eks_cluster_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["eks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "eks_cluster" {
  name               = "${var.name_prefix}-dr-eks-cluster"
  assume_role_policy = data.aws_iam_policy_document.eks_cluster_assume.json

  tags = local.common_tags
}

resource "aws_iam_role_policy_attachment" "eks_cluster" {
  role       = aws_iam_role.eks_cluster.name
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKSClusterPolicy"
}

data "aws_iam_policy_document" "eks_nodes_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "eks_nodes" {
  name               = "${var.name_prefix}-dr-eks-nodes"
  assume_role_policy = data.aws_iam_policy_document.eks_nodes_assume.json

  tags = local.common_tags
}

resource "aws_iam_role_policy_attachment" "eks_nodes" {
  for_each = toset([
    "AmazonEKSWorkerNodePolicy",
    "AmazonEKS_CNI_Policy",
    "AmazonEC2ContainerRegistryReadOnly",
  ])

  role       = aws_iam_role.eks_nodes.name
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/${each.value}"
}

# -----------------------------------------------------------------------------
# EKS (control plane ligado; nos zerados por padrao)
# -----------------------------------------------------------------------------

resource "aws_eks_cluster" "dr" {
  name     = local.cluster_name
  version  = var.cluster_version
  role_arn = aws_iam_role.eks_cluster.arn

  bootstrap_self_managed_addons = false

  vpc_config {
    subnet_ids              = aws_subnet.public[*].id
    security_group_ids      = [aws_security_group.cluster.id]
    endpoint_private_access = true
    endpoint_public_access  = true
    public_access_cidrs     = var.eks_public_access_cidrs
  }

  access_config {
    authentication_mode                         = "API_AND_CONFIG_MAP"
    bootstrap_cluster_creator_admin_permissions = true
  }

  depends_on = [
    aws_iam_role_policy_attachment.eks_cluster,
    aws_route_table_association.public,
  ]

  tags = merge(local.common_tags, {
    Name = local.cluster_name
  })
}

resource "aws_eks_node_group" "dr" {
  cluster_name    = aws_eks_cluster.dr.name
  node_group_name = "${var.name_prefix}-dr-nodes"
  node_role_arn   = aws_iam_role.eks_nodes.arn

  subnet_ids     = aws_subnet.public[*].id
  instance_types = var.node_instance_types
  ami_type       = "AL2023_x86_64_STANDARD"
  capacity_type  = "ON_DEMAND"

  scaling_config {
    desired_size = var.node_desired_size
    min_size     = var.node_min_size
    max_size     = var.node_max_size
  }

  update_config {
    max_unavailable = 1
  }

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-nodes"
  })

  depends_on = [
    aws_iam_role_policy_attachment.eks_nodes,
  ]
}

# Add-ons. bootstrap_self_managed_addons = false, entao sem estes o no nao fica pronto.
# vpc-cni e kube-proxy sao DaemonSets: funcionam sem nos.
resource "aws_eks_addon" "vpc_cni" {
  cluster_name                = aws_eks_cluster.dr.name
  addon_name                  = "vpc-cni"
  resolve_conflicts_on_create = "OVERWRITE"
}

resource "aws_eks_addon" "kube_proxy" {
  cluster_name                = aws_eks_cluster.dr.name
  addon_name                  = "kube-proxy"
  resolve_conflicts_on_create = "OVERWRITE"
}

# coredns precisa de no para ficar ativo: so e criado quando ha nos.
# Sem essa condicao, o apply com 0 nos espera o coredns indefinidamente.
resource "aws_eks_addon" "coredns" {
  count = var.node_desired_size > 0 ? 1 : 0

  cluster_name                = aws_eks_cluster.dr.name
  addon_name                  = "coredns"
  resolve_conflicts_on_create = "OVERWRITE"

  depends_on = [aws_eks_node_group.dr]
}

# -----------------------------------------------------------------------------
# RDS: replicas de leitura cross-region
# -----------------------------------------------------------------------------

resource "aws_db_subnet_group" "dr" {
  name       = "${var.name_prefix}-dr-rds"
  subnet_ids = aws_subnet.public[*].id

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-dr-rds-subnet-group"
  })
}

resource "aws_db_instance" "replica" {
  for_each = var.primary_db_arns

  identifier          = "${var.name_prefix}-${each.key}-db-dr"
  replicate_source_db = each.value
  instance_class      = var.db_instance_class

  storage_encrypted = true
  kms_key_id        = data.aws_kms_alias.rds.target_key_arn

  db_subnet_group_name   = aws_db_subnet_group.dr.name
  vpc_security_group_ids = [aws_security_group.rds.id]
  publicly_accessible    = false
  multi_az               = false

  auto_minor_version_upgrade      = true
  apply_immediately               = false
  copy_tags_to_snapshot           = true
  enabled_cloudwatch_logs_exports = ["postgresql"]

  # Ambiente de apresentacao: destroy sem snapshot final e sem protecao.
  skip_final_snapshot = true
  deletion_protection = false

  tags = merge(local.common_tags, {
    Name    = "${var.name_prefix}-${each.key}-db-dr"
    Service = "${each.key}-service"
  })
}
