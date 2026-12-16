#!/bin/sh
# Starts rootless dockerd for this container. Refuses the host docker socket.
set -eu
if [ -S /var/run/docker.sock ]; then
  echo "refusing the host docker socket" >&2
  exit 1
fi
mkdir -p "${XDG_RUNTIME_DIR:-/run/user/65532}"
if command -v dockerd-rootless.sh >/dev/null 2>&1; then
  exec dockerd-rootless.sh --host "unix://${XDG_RUNTIME_DIR}/docker.sock" --iptables=false
fi
exec dockerd --host "unix://${XDG_RUNTIME_DIR}/docker.sock" --iptables=false --ip6tables=false
