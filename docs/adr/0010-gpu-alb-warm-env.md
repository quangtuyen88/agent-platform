# ADR 0010: GPU nodes, the load balancer controller, and per-session env

## Status

Accepted

## Context

Confidential inference needs a GPU node group. The web UI needs an internal load balancer. Warm pools can pre-pull an image, and a claim that sets per-session environment cannot reuse a warm pod.

## Decision

Terraform defines an EKS node group, `gpu`, from the Amazon Linux 2023 NVIDIA AMI, in the private sandbox subnets, tainted `agent-platform.io/gpu=true:NoSchedule`. `enable_gpu_nodes` defaults to true in the module and is not applied by this repository. `helm_release.aws_load_balancer_controller` installs the AWS Load Balancer Controller into `kube-system` with the IRSA role that already existed. `terraform validate` checks the configuration. It does not call AWS and it does not install the chart.

`internal/sandbox.Claim` builds a `SandboxClaim` whose `spec.env` carries the session id, repo, class, and task. Values that look like secrets are rejected. agent-sandbox cold-starts a claim that sets env. The warm pool still pre-pulls the workspace image. The launcher in this tree still creates a cold `Sandbox` and does not submit the claim. See FEATURES.md for that status.

## Consequences

Account ids in the Helm values stay `000000000000`. No kubeconfig or cloud credential is committed.
