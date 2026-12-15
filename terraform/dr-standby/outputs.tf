output "dr_region" {
  description = "Regiao do ambiente espelho."
  value       = var.dr_region
}

output "eks_cluster_name" {
  description = "Nome do cluster EKS do espelho."
  value       = aws_eks_cluster.dr.name
}

output "kubeconfig_command" {
  description = "Comando para apontar o kubectl para o espelho."
  value       = "aws eks update-kubeconfig --region ${var.dr_region} --name ${aws_eks_cluster.dr.name} --profile ${var.aws_profile}"
}

output "rds_replica_endpoints" {
  description = "Endpoints host:porta das replicas de leitura."
  value       = { for key, db in aws_db_instance.replica : key => "${db.address}:${db.port}" }
}
