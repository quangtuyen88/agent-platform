resource "aws_security_group" "endpoints" {
  name        = "${var.name}-endpoints"
  description = "Interface VPC endpoints used by nodes that have no internet route"
  vpc_id      = aws_vpc.this.id

  ingress {
    description = "HTTPS from the VPC"
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = [var.vpc_cidr]
  }

  tags = local.tags
}

resource "aws_security_group_rule" "sandbox_nodes_to_endpoints" {
  type                     = "egress"
  description              = "ECR and STS through VPC endpoints"
  from_port                = 443
  to_port                  = 443
  protocol                 = "tcp"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_security_group.endpoints.id
}

data "aws_prefix_list" "s3" {
  name = "com.amazonaws.${var.region}.s3"
}

resource "aws_security_group_rule" "sandbox_nodes_to_s3" {
  type              = "egress"
  description       = "ECR image layers via the S3 gateway endpoint"
  from_port         = 443
  to_port           = 443
  protocol          = "tcp"
  security_group_id = aws_security_group.sandbox_nodes.id
  prefix_list_ids   = [data.aws_prefix_list.s3.id]
}

resource "aws_vpc_endpoint" "s3" {
  vpc_id            = aws_vpc.this.id
  service_name      = "com.amazonaws.${var.region}.s3"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.private.id]
  tags              = local.tags
}

resource "aws_vpc_endpoint" "interface" {
  for_each            = toset(["ecr.api", "ecr.dkr", "sts", "ec2", "logs", "secretsmanager"])
  vpc_id              = aws_vpc.this.id
  service_name        = "com.amazonaws.${var.region}.${each.key}"
  vpc_endpoint_type   = "Interface"
  subnet_ids          = aws_subnet.private[*].id
  security_group_ids  = [aws_security_group.endpoints.id]
  private_dns_enabled = true
  tags                = merge(local.tags, { Name = "${var.name}-${each.key}" })
}

resource "aws_db_subnet_group" "this" {
  name       = var.name
  subnet_ids = aws_subnet.private[*].id
  tags       = local.tags
}

resource "aws_security_group" "rds" {
  name        = "${var.name}-rds"
  description = "Postgres is reachable from system nodes only"
  vpc_id      = aws_vpc.this.id

  ingress {
    description     = "Application pods on system nodes"
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [aws_security_group.system_nodes.id]
  }

  tags = local.tags
}

resource "aws_db_instance" "postgres" {
  identifier                 = "${var.name}-postgres"
  engine                     = "postgres"
  engine_version             = "16"
  instance_class             = "db.t4g.medium"
  allocated_storage          = 20
  db_name                    = "agent_platform"
  username                   = "agent_platform"
  manage_master_user_password = true
  db_subnet_group_name       = aws_db_subnet_group.this.name
  vpc_security_group_ids     = [aws_security_group.rds.id]
  publicly_accessible        = false
  storage_encrypted          = true
  skip_final_snapshot        = false
  final_snapshot_identifier  = "${var.name}-postgres-final"
  backup_retention_period    = 7
  tags                       = local.tags
}

resource "aws_ecr_repository" "images" {
  for_each = toset([
    "web",
    "worker",
    "slack-gateway",
    "egress-proxy",
    "llm-gateway",
    "sandbox-launcher",
    "workspace-base",
    "trigger-engine",
    "mcp-server",
    "workspace-dev",
    "workspace-light",
  ])
  name                 = "${var.name}/${each.key}"
  image_tag_mutability = "IMMUTABLE"
  image_scanning_configuration {
    scan_on_push = true
  }
  encryption_configuration {
    encryption_type = "AES256"
  }
  tags = local.tags
}

resource "aws_secretsmanager_secret" "github_app_private_key" {
  name        = "${var.name}/github-app-private-key"
  description = "GitHub App PEM. Set the value out of band. Never mount this into a sandbox."
  tags        = local.tags
}

resource "aws_secretsmanager_secret" "github_app_client_secret" {
  name        = "${var.name}/github-app-client-secret"
  description = "GitHub App OAuth client secret used to refresh user-to-server tokens."
  tags        = local.tags
}

resource "aws_secretsmanager_secret" "anthropic_api_key" {
  name        = "${var.name}/anthropic-api-key"
  description = "Anthropic API key. Injected only by the credential proxy."
  tags        = local.tags
}

locals {
  oidc_host = replace(aws_iam_openid_connect_provider.eks.url, "https://", "")
}

data "aws_iam_policy_document" "egress_assume" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.eks.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:sub"
      values   = ["system:serviceaccount:${var.namespace}:egress-proxy"]
    }
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:aud"
      values   = ["sts.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "egress" {
  name               = "${var.name}-egress-proxy"
  assume_role_policy = data.aws_iam_policy_document.egress_assume.json
}

resource "aws_iam_role_policy" "egress_secrets" {
  name = "secrets"
  role = aws_iam_role.egress.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Action = ["secretsmanager:GetSecretValue", "secretsmanager:DescribeSecret"]
      Resource = [
        aws_secretsmanager_secret.github_app_private_key.arn,
        aws_secretsmanager_secret.github_app_client_secret.arn,
        aws_secretsmanager_secret.anthropic_api_key.arn,
      ]
    }]
  })
}

data "aws_iam_policy_document" "alb_assume" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.eks.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:sub"
      values   = ["system:serviceaccount:kube-system:aws-load-balancer-controller"]
    }
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:aud"
      values   = ["sts.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "alb" {
  name               = "${var.name}-aws-load-balancer-controller"
  assume_role_policy = data.aws_iam_policy_document.alb_assume.json
}

resource "aws_iam_policy" "alb" {
  name   = "${var.name}-aws-load-balancer-controller"
  policy = file("${path.module}/iam-aws-load-balancer-controller.json")
}

resource "aws_iam_role_policy_attachment" "alb" {
  role       = aws_iam_role.alb.name
  policy_arn = aws_iam_policy.alb.arn
}
