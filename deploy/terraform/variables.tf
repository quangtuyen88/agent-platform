variable "region" {
  type    = string
  default = "us-west-2"
}

variable "name" {
  type    = string
  default = "agent-platform"
}

variable "kubernetes_version" {
  description = "EKS version. 1.31 matches the AL2023 containerd 1.x gVisor snippet."
  type        = string
  default     = "1.31"
}

variable "vpc_cidr" {
  type    = string
  default = "10.40.0.0/16"
}

variable "namespace" {
  type    = string
  default = "agent-platform"
}

variable "runsc_version" {
  description = "gVisor release. Pin a date tag before a real rollout; latest is only the default for this scaffold."
  type        = string
  default     = "latest"
}

variable "enable_gpu_nodes" {
  description = "GPU node group for in-VPC vLLM or SGLang. The chart is not applied by terraform validate."
  type        = bool
  default     = true
}

variable "gpu_instance_types" {
  type    = list(string)
  default = ["g5.xlarge"]
}

variable "enable_kata_bare_metal" {
  description = "Optional bare-metal node group for Kata. Off until the Docker-in-sandbox spike."
  type        = bool
  default     = false
}

variable "system_instance_types" {
  type    = list(string)
  default = ["m6i.large"]
}

variable "sandbox_instance_types" {
  type    = list(string)
  default = ["m6i.xlarge"]
}

variable "kata_instance_type" {
  description = "Metal instance so Kata can use /dev/kvm."
  type        = string
  default     = "c5.metal"
}
