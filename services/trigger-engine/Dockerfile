FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/trigger-engine ./services/trigger-engine

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 app
COPY --from=build /out/trigger-engine /usr/local/bin/trigger-engine
COPY --from=build /src/usecases /usecases
ENV USECASES_DIR=/usecases
USER 65532
ENTRYPOINT ["/usr/local/bin/trigger-engine"]
