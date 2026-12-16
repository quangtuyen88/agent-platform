# ADR 0005: VPC CNI network policy and security groups for pods

## Status

Accepted

## Context

Sandboxes must only reach the egress proxy. Calico enforces `NetworkPolicy` and is a reasonable kind add-on. On EKS the VPC CNI can enforce the same Kubernetes `NetworkPolicy` and, with security groups for pods, a second control that does not depend on the CNI.

## Decision

EKS installs the VPC CNI addon with `ENABLE_NETWORK_POLICY=true` and `ENABLE_POD_ENI=true`. Calico is not the EKS default. The Helm chart renders the same `NetworkPolicy` objects everywhere:

- Sandbox pods: ingress none; egress DNS and TCP 8080 to the egress proxy.
- Egress proxy: ingress from the sandbox and platform namespaces on 8080; egress DNS, TCP 443, and the in-cluster web, mock, and LLM ports.

`SecurityGroupPolicy` on EKS attaches the sandbox pod security group. That group allows egress only to the proxy security group on 8080 and DNS in the VPC. The proxy security group allows 8080 from sandbox pods and system nodes, and egress 443.

Sandbox nodes do not get `0.0.0.0/0`. They may reach the API, VPC endpoints (ECR, STS, EC2, Logs, Secrets Manager), the S3 gateway prefix list, DNS, and each other. System nodes keep open egress so the proxy can reach GitHub and Anthropic. IMDS hop limit is 1.

Kind's default CNI does not enforce `NetworkPolicy`. The manifest is still applied. The kind end-to-end test proves the proxy denies `evil.example.com` and that the pull request is created through the proxy. It does not prove kindnet dropped a packet. A Calico kind cluster is optional and not the default of `tests/e2e/kind.sh`.

`values-kind.yaml` publishes the proxy and mock GitHub as headless services. Envoy then dials pod IPs. That still works when kube-proxy is healthy, and it is required on kernels that cannot load `xt_statistic`: kube-proxy's iptables sync fails and ClusterIP rules are never installed. EKS keeps ClusterIP services.
