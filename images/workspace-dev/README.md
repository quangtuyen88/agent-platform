# workspace-dev

Rootless dockerd image for the pentest profile. Build from the repository root:

```bash
docker build -f images/workspace-dev/Dockerfile -t agent-platform/workspace-dev:dev .
```

gVisor cannot host dockerd. The launcher profile sets `runtimeClassName: kata`. `enable_kata_bare_metal` stays false until that node group is enabled. The image refuses `/var/run/docker.sock`.

`pentest-check` reads `PENTEST_TARGET` and `PENTEST_ALLOWLIST`. It checks headers, cookies, TRACE, and a fixed canary on that host. It does not carry exploit payloads.
