.PHONY: test test-go test-ts helm-lint tf-validate e2e

test: test-go test-ts

test-go:
	go test ./...

test-ts:
	npm test

helm-lint:
	helm lint deploy/helm/agent-platform
	helm template agent-platform deploy/helm/agent-platform -f deploy/helm/agent-platform/values-kind.yaml | kubeconform -strict -summary -kubernetes-version 1.31.0 -schema-location default
	helm template agent-platform deploy/helm/agent-platform -f deploy/helm/agent-platform/values-eks.yaml | kubeconform -strict -summary -kubernetes-version 1.31.0 -schema-location default -skip SandboxTemplate,SandboxWarmPool,SecurityGroupPolicy
	helm lint deploy/helm/vllm
	helm template vllm deploy/helm/vllm | kubeconform -strict -summary -kubernetes-version 1.31.0 -schema-location default
	helm lint deploy/helm/presidio
	helm template presidio deploy/helm/presidio | kubeconform -strict -summary -kubernetes-version 1.31.0 -schema-location default

tf-validate:
	cd deploy/terraform && terraform init -backend=false && terraform validate

e2e:
	bash tests/e2e/kind.sh
