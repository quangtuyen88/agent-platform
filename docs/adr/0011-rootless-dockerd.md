# ADR 0011: Rootless dockerd on Kata, not gVisor

## Status

Accepted

## Context

The dev profile needs a Docker daemon inside the sandbox so a repository can build images. gVisor cannot host dockerd. Granting `SYS_ADMIN`, `NET_ADMIN`, or `NET_RAW` on the gVisor node group would widen every session, including ones that do not need Docker.

## Decision

`images/workspace-dev` installs Debian `docker.io` and `uidmap`. The entrypoint is `rootless-dockerd.sh`. It exits if `/var/run/docker.sock` is present, then starts `dockerd-rootless.sh` when that helper is on `PATH`, otherwise `dockerd` bound to `$XDG_RUNTIME_DIR/docker.sock` with iptables disabled. The image also contains `pentest-check`, which only dials an allowlisted host.

The launcher profile `pentest` selects this image and `runtimeClassName: kata`. Other profiles stay on gVisor. `enable_kata_bare_metal` remains false, so the Kata node group is not created until an operator turns it on.

## Consequences

A pentest session does not run until a Kata `RuntimeClass` exists on the cluster. The image build does not start the daemon. CI checks the Dockerfile and the profile mapping. The sandbox manifest does not mount the host Docker socket.
