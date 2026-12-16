resource "aws_iam_role" "node" {
  name = "${var.name}-node"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "ec2.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
}

resource "aws_iam_role_policy_attachment" "node" {
  for_each = toset([
    "arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy",
    "arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy",
    "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly",
  ])
  role       = aws_iam_role.node.name
  policy_arn = each.value
}

resource "aws_security_group" "system_nodes" {
  name        = "${var.name}-system-nodes"
  description = "System nodes. Proxy pods on these nodes may reach the internet."
  vpc_id      = aws_vpc.this.id

  egress {
    description = "System workloads, including the credential proxy, may egress"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = local.tags
}

resource "aws_security_group" "sandbox_nodes" {
  name        = "${var.name}-sandbox-nodes"
  description = "Sandbox nodes. No open internet egress; pods use a separate security group."
  vpc_id      = aws_vpc.this.id

  egress {
    description     = "Kubernetes API"
    from_port       = 443
    to_port         = 443
    protocol        = "tcp"
    security_groups = [aws_security_group.cluster.id]
  }

  egress {
    description = "VPC DNS"
    from_port   = 53
    to_port     = 53
    protocol    = "udp"
    cidr_blocks = [var.vpc_cidr]
  }

  egress {
    description = "VPC DNS TCP"
    from_port   = 53
    to_port     = 53
    protocol    = "tcp"
    cidr_blocks = [var.vpc_cidr]
  }

  egress {
    description     = "Image pulls and node traffic to system nodes"
    from_port       = 0
    to_port         = 0
    protocol        = "-1"
    security_groups = [aws_security_group.system_nodes.id]
  }

  tags = local.tags
}

resource "aws_security_group_rule" "cluster_to_system" {
  type                     = "ingress"
  from_port                = 0
  to_port                  = 0
  protocol                 = "-1"
  security_group_id        = aws_security_group.system_nodes.id
  source_security_group_id = aws_security_group.cluster.id
  description              = "Control plane to system nodes"
}

resource "aws_security_group_rule" "cluster_to_sandbox" {
  type                     = "ingress"
  from_port                = 0
  to_port                  = 0
  protocol                 = "-1"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_security_group.cluster.id
  description              = "Control plane to sandbox nodes"
}

# The EKS-managed cluster security group is the source of kubelet traffic.
# It is not attached to sandbox nodes: that group allows broad egress, which
# would undo the node-level restriction. Pods still use their own ENI group.
resource "aws_security_group_rule" "eks_cluster_sg_to_sandbox_kubelet" {
  type                     = "ingress"
  from_port                = 10250
  to_port                  = 10250
  protocol                 = "tcp"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_eks_cluster.this.vpc_config[0].cluster_security_group_id
  description              = "EKS control plane to kubelet"
}

resource "aws_security_group_rule" "sandbox_nodes_to_eks_cluster_sg" {
  type                     = "egress"
  from_port                = 443
  to_port                  = 443
  protocol                 = "tcp"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_eks_cluster.this.vpc_config[0].cluster_security_group_id
  description              = "Sandbox nodes to the EKS-managed cluster security group"
}

resource "aws_security_group_rule" "sandbox_nodes_self" {
  type                     = "ingress"
  from_port                = 0
  to_port                  = 0
  protocol                 = "-1"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_security_group.sandbox_nodes.id
  description              = "Sandbox node to node"
}

resource "aws_security_group_rule" "sandbox_nodes_self_egress" {
  type                     = "egress"
  from_port                = 0
  to_port                  = 0
  protocol                 = "-1"
  security_group_id        = aws_security_group.sandbox_nodes.id
  source_security_group_id = aws_security_group.sandbox_nodes.id
  description              = "Sandbox node to node"
}

resource "aws_security_group" "sandbox_pods" {
  name        = "${var.name}-sandbox-pods"
  description = "Sandbox pod ENIs. Egress only to the proxy and DNS."
  vpc_id      = aws_vpc.this.id

  egress {
    description = "DNS"
    from_port   = 53
    to_port     = 53
    protocol    = "udp"
    cidr_blocks = [var.vpc_cidr]
  }

  tags = merge(local.tags, { Name = "${var.name}-sandbox-pods" })
}

resource "aws_security_group_rule" "sandbox_pods_to_proxy" {
  type                     = "egress"
  description              = "Credential proxy"
  from_port                = 8080
  to_port                  = 8080
  protocol                 = "tcp"
  security_group_id        = aws_security_group.sandbox_pods.id
  source_security_group_id = aws_security_group.proxy_pods.id
}

resource "aws_security_group_rule" "proxy_from_sandbox_pods" {
  type                     = "ingress"
  description              = "Sandbox pods"
  from_port                = 8080
  to_port                  = 8080
  protocol                 = "tcp"
  security_group_id        = aws_security_group.proxy_pods.id
  source_security_group_id = aws_security_group.sandbox_pods.id
}

resource "aws_security_group" "proxy_pods" {
  name        = "${var.name}-proxy-pods"
  description = "Credential proxy pod ENI. The only workload allowed to call GitHub and Anthropic."
  vpc_id      = aws_vpc.this.id

  ingress {
    description     = "Control plane pods on system nodes"
    from_port       = 8080
    to_port         = 8080
    protocol        = "tcp"
    security_groups = [aws_security_group.system_nodes.id]
  }

  egress {
    description = "GitHub and Anthropic"
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    description = "DNS"
    from_port   = 53
    to_port     = 53
    protocol    = "udp"
    cidr_blocks = [var.vpc_cidr]
  }

  tags = local.tags
}

resource "aws_launch_template" "system" {
  name_prefix = "${var.name}-system-"
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }
  vpc_security_group_ids = [aws_security_group.system_nodes.id]
  tag_specifications {
    resource_type = "instance"
    tags          = local.tags
  }
}

resource "aws_launch_template" "gvisor" {
  name_prefix = "${var.name}-gvisor-"
  image_id    = data.aws_ssm_parameter.al2023.value
  user_data = base64encode(templatefile("${path.module}/templates/gvisor-userdata.tftpl", {
    cluster_name         = aws_eks_cluster.this.name
    api_server_endpoint  = aws_eks_cluster.this.endpoint
    certificate_authority = aws_eks_cluster.this.certificate_authority[0].data
    service_cidr         = aws_eks_cluster.this.kubernetes_network_config[0].service_ipv4_cidr
    runsc_version        = var.runsc_version
  }))
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }
  vpc_security_group_ids = [aws_security_group.sandbox_nodes.id]
  tag_specifications {
    resource_type = "instance"
    tags          = merge(local.tags, { "agent-platform.io/runtime" = "gvisor" })
  }
}

resource "aws_launch_template" "kata" {
  count       = var.enable_kata_bare_metal ? 1 : 0
  name_prefix = "${var.name}-kata-"
  image_id    = data.aws_ssm_parameter.al2023.value
  user_data = base64encode(templatefile("${path.module}/templates/kata-userdata.tftpl", {
    cluster_name          = aws_eks_cluster.this.name
    api_server_endpoint   = aws_eks_cluster.this.endpoint
    certificate_authority = aws_eks_cluster.this.certificate_authority[0].data
    service_cidr          = aws_eks_cluster.this.kubernetes_network_config[0].service_ipv4_cidr
  }))
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }
  vpc_security_group_ids = [aws_security_group.sandbox_nodes.id]
}

resource "aws_eks_node_group" "system" {
  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "system"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = aws_subnet.private[*].id
  instance_types  = var.system_instance_types

  launch_template {
    id      = aws_launch_template.system.id
    version = aws_launch_template.system.latest_version
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 4
  }

  depends_on = [aws_iam_role_policy_attachment.node]
}

resource "aws_eks_node_group" "gvisor" {
  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "gvisor"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = aws_subnet.private[*].id
  instance_types  = var.sandbox_instance_types

  launch_template {
    id      = aws_launch_template.gvisor.id
    version = aws_launch_template.gvisor.latest_version
  }

  taint {
    key    = "agent-platform.io/runtime"
    value  = "gvisor"
    effect = "NO_SCHEDULE"
  }

  labels = {
    "agent-platform.io/runtime" = "gvisor"
  }

  scaling_config {
    desired_size = 1
    min_size     = 1
    max_size     = 4
  }

  depends_on = [aws_iam_role_policy_attachment.node]
}

resource "aws_eks_node_group" "kata" {
  count           = var.enable_kata_bare_metal ? 1 : 0
  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "kata"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = aws_subnet.private[*].id
  instance_types  = [var.kata_instance_type]

  launch_template {
    id      = aws_launch_template.kata[0].id
    version = aws_launch_template.kata[0].latest_version
  }

  taint {
    key    = "agent-platform.io/runtime"
    value  = "kata"
    effect = "NO_SCHEDULE"
  }

  labels = {
    "agent-platform.io/runtime" = "kata"
  }

  scaling_config {
    desired_size = 0
    min_size     = 0
    max_size     = 1
  }

  depends_on = [aws_iam_role_policy_attachment.node]
}

resource "aws_launch_template" "gpu" {
  count       = var.enable_gpu_nodes ? 1 : 0
  name_prefix = "${var.name}-gpu-"
  image_id    = data.aws_ssm_parameter.al2023_nvidia.value
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }
  vpc_security_group_ids = [aws_security_group.sandbox_nodes.id]
  tag_specifications {
    resource_type = "instance"
    tags          = merge(local.tags, { "agent-platform.io/gpu" = "true" })
  }
}

resource "aws_eks_node_group" "gpu" {
  count           = var.enable_gpu_nodes ? 1 : 0
  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "gpu"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = aws_subnet.private[*].id
  instance_types  = var.gpu_instance_types
  ami_type        = "CUSTOM"

  launch_template {
    id      = aws_launch_template.gpu[0].id
    version = aws_launch_template.gpu[0].latest_version
  }

  taint {
    key    = "agent-platform.io/gpu"
    value  = "true"
    effect = "NO_SCHEDULE"
  }

  labels = {
    "agent-platform.io/gpu" = "true"
  }

  scaling_config {
    desired_size = 1
    min_size     = 0
    max_size     = 2
  }

  depends_on = [aws_iam_role_policy_attachment.node]
}
