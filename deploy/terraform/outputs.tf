output "cluster_name" {
  value = aws_eks_cluster.this.name
}

output "cluster_endpoint" {
  value = aws_eks_cluster.this.endpoint
}

output "egress_proxy_role_arn" {
  value = aws_iam_role.egress.arn
}

output "load_balancer_controller_role_arn" {
  value = aws_iam_role.alb.arn
}

output "sandbox_pod_security_group_id" {
  value = aws_security_group.sandbox_pods.id
}

output "rds_endpoint" {
  value = aws_db_instance.postgres.address
}

output "rds_master_user_secret_arn" {
  description = "RDS-managed master password. The application reads it via a secret the operator copies into the web/worker secret, not into sandboxes."
  value       = aws_db_instance.postgres.master_user_secret[0].secret_arn
}

output "ecr_repository_urls" {
  value = { for name, repo in aws_ecr_repository.images : name => repo.repository_url }
}

output "github_app_private_key_secret_arn" {
  value = aws_secretsmanager_secret.github_app_private_key.arn
}

output "anthropic_api_key_secret_arn" {
  value = aws_secretsmanager_secret.anthropic_api_key.arn
}
