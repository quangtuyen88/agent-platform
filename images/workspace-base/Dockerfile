FROM alpine:3.20
RUN apk add --no-cache git curl ca-certificates bash jq \
  && adduser -D -u 65532 -h /home/agent agent \
  && mkdir -p /workspace \
  && chown agent:agent /workspace
COPY images/workspace-base/claude /usr/local/bin/claude
RUN chmod 755 /usr/local/bin/claude
USER 65532
WORKDIR /workspace
ENTRYPOINT ["/usr/local/bin/claude"]
