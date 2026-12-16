# ADR 0003: Terraform on EKS, Amazon Linux 2023 for gVisor, Kata on metal as a spike

## Status

Accepted

## Context

Production is Amazon EKS. Kind stays the local cluster. gVisor is not on the EKS-optimized AMI. eksctl can create a cluster, but the node bootstrap, IRSA, RDS, Secrets Manager, ECR, VPC endpoints, and security groups are one change set. Terraform keeps that set reviewable and `terraform validate` runs without an AWS account.

## Decision

`deploy/terraform` is the production definition. Do not apply it from this repository's CI. `terraform init -backend=false && terraform validate` is the check.

gVisor node group:

- Amazon Linux 2023 EKS-optimized AMI from the public SSM parameter.
- Launch template user data is a `nodeadm` `NodeConfig` plus a shell part that installs `runsc` and registers a containerd runtime named `gvisor`.
- Kubernetes 1.31, so the containerd plugin path stays `io.containerd.grpc.v1.cri`. EKS 1.33+ moves to containerd 2 and this snippet has to change.
- The node group is tainted `agent-platform.io/runtime=gvisor:NoSchedule`. The `RuntimeClass` selects that label.
- IMDS hop limit is 1 and tokens are required, so a pod cannot read the node role.

Bottlerocket was rejected for Phase 1. Its root filesystem is immutable, so user data cannot install `runsc`. A custom Bottlerocket variant needs an AMI pipeline. That can replace the AL2023 user data later without changing the `RuntimeClass` name.

Kata is a second node group, `count = var.enable_kata_bare_metal` (default false), instance type `c5.metal`, tainted `agent-platform.io/runtime=kata`. The user data refuses to finish until `/dev/kvm` is present and does not install Kata. See `docs/spikes.md`.

IRSA is granted only to the `egress-proxy` service account, and only for `GetSecretValue` and `DescribeSecret` on the three Secrets Manager secrets. Those secrets are created with no secret version. Sandbox pods use the `sandbox` service account with no role and `automountServiceAccountToken: false`.

RDS PostgreSQL 16 is private, encrypted, and uses `manage_master_user_password`. Its security group accepts 5432 from system nodes only. ECR repositories are immutable and scan on push. The AWS Load Balancer Controller IAM policy is the upstream v2.11.0 document; the controller itself is not installed by Terraform. The Helm ingress is an internal ALB, HTTPS, `/slack` to the Slack gateway and `/` to the web app.
