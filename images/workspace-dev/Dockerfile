FROM debian:bookworm-slim
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates curl git tini \
  && rm -rf /var/lib/apt/lists/*
# Rootless dockerd is intentionally not installed. gVisor cannot host a Docker daemon.
# The disabled Kata bare-metal node group is the path for a real dockerd. See docs/spikes.md.
COPY process-manager.sh /usr/local/bin/process-manager
USER 65532
ENTRYPOINT ["tini", "--", "/usr/local/bin/process-manager"]
