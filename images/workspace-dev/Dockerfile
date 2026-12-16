# Build with the repository root as the context:
#   docker build -f images/workspace-dev/Dockerfile .
# gVisor cannot host dockerd. The pentest profile selects runtimeClass kata.
# Turn the node group on with enable_kata_bare_metal. Do not mount /var/run/docker.sock.
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/pentest-check ./services/pentest-runner

FROM debian:bookworm-slim
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates curl git tini uidmap docker.io \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --gid 65532 sandbox \
  && useradd --uid 65532 --gid 65532 --create-home --home-dir /home/sandbox sandbox \
  && mkdir -p /run/user/65532 \
  && chown 65532:65532 /run/user/65532 \
  && echo "sandbox:100000:65536" >> /etc/subuid \
  && echo "sandbox:100000:65536" >> /etc/subgid
COPY --from=build /out/pentest-check /usr/local/bin/pentest-check
COPY images/workspace-dev/rootless-dockerd.sh /usr/local/bin/rootless-dockerd
RUN chmod 755 /usr/local/bin/rootless-dockerd /usr/local/bin/pentest-check
USER 65532
ENV XDG_RUNTIME_DIR=/run/user/65532
ENV DOCKER_HOST=unix:///run/user/65532/docker.sock
ENTRYPOINT ["tini", "--", "/usr/local/bin/rootless-dockerd"]
