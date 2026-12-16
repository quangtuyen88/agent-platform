FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/egress-proxy ./services/egress-proxy

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 app
WORKDIR /app
COPY --from=build /out/egress-proxy /usr/local/bin/egress-proxy
COPY usecases /usecases
COPY deploy/egress /deploy/egress
USER 65532
ENV CLASSES_FILE=/usecases/_policy/info-classes.yaml
ENV ALLOWLIST_FILE=/deploy/egress/allowlist.yaml
ENTRYPOINT ["/usr/local/bin/egress-proxy"]
