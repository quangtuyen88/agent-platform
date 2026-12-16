FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/mock-github ./tests/mock-github

FROM alpine:3.20
RUN adduser -D -u 65532 app
COPY --from=build /out/mock-github /usr/local/bin/mock-github
USER 65532
ENTRYPOINT ["/usr/local/bin/mock-github"]
