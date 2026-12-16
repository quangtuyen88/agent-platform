FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/sandbox-launcher ./services/sandbox-launcher

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 app
COPY --from=build /out/sandbox-launcher /usr/local/bin/sandbox-launcher
USER 65532
ENTRYPOINT ["/usr/local/bin/sandbox-launcher"]
