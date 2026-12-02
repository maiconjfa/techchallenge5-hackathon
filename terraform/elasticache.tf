# -----------------------------------------------------------------------------
# ElastiCache Redis (opcional)
# -----------------------------------------------------------------------------
# A aplicação atual NÃO usa cache: o caminho de doações foi desenhado para
# consistência transacional (PostgreSQL + outbox) e consultas simples.
#
# Este módulo existe para atender ao requisito de IaC da fase e permitir uma
# evolução de baixo risco (cache de leitura, rate limiting ou sessões).
# Fica DESABILITADO por padrão (custo zero) e só é criado quando
# `enable_elasticache = true`.

resource "aws_elasticache_subnet_group" "main" {
  count = var.enable_elasticache ? 1 : 0

  name       = "${var.name_prefix}-redis-subnet-group"
  subnet_ids = [for subnet in aws_subnet.public : subnet.id]

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-redis-subnet-group"
  })
}

resource "aws_security_group" "elasticache" {
  count = var.enable_elasticache ? 1 : 0

  name        = "${var.name_prefix}-redis"
  description = "Acesso ao Redis a partir dos nos do EKS"
  vpc_id      = aws_vpc.main.id

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-redis"
  })
}

resource "aws_vpc_security_group_ingress_rule" "elasticache_from_nodes" {
  count = var.enable_elasticache ? 1 : 0

  security_group_id            = aws_security_group.elasticache[0].id
  description                  = "Redis a partir dos nos do EKS"
  referenced_security_group_id = aws_security_group.nodes.id
  from_port                    = 6379
  to_port                      = 6379
  ip_protocol                  = "tcp"

  tags = merge(local.common_tags, {
    Name = "${var.name_prefix}-redis-ingress-nodes"
  })
}

resource "aws_elasticache_cluster" "main" {
  count = var.enable_elasticache ? 1 : 0

  cluster_id           = "${var.name_prefix}-redis"
  engine               = "redis"
  engine_version       = var.elasticache_engine_version
  node_type            = var.elasticache_node_type
  num_cache_nodes      = 1
  parameter_group_name = "default.redis7"
  port                 = 6379

  subnet_group_name  = aws_elasticache_subnet_group.main[0].name
  security_group_ids = [aws_security_group.elasticache[0].id]

  # FinOps: snapshot único com retenção curta; ambientes de laboratório podem
  # desabilitar completamente.
  snapshot_retention_limit = 1
  apply_immediately        = false

  tags = merge(local.common_tags, {
    Name    = "${var.name_prefix}-redis"
    Service = "cache"
  })
}
