FROM golang:1.25.6-alpine3.23 AS builder

WORKDIR /app
RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum* ./
ENV GOPRIVATE=github.com/neosenth/* GONOSUMDB=github.com/neosenth/*
# The gen-go module path is github.com/neosenth/vihi-gen-go, but the canonical
# repo is neosenth/pivot-vihi-gen-go (the un-prefixed repo is a stale duplicate).
# Rewrite the fetch URL here so the build does not depend on host git config.
RUN git config --global \
      url."https://github.com/neosenth/pivot-vihi-gen-go".insteadOf \
      "https://github.com/neosenth/vihi-gen-go"
# Private modules auth via BuildKit secret (never baked into layers)
RUN --mount=type=secret,id=netrc,target=/root/.netrc go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /out/vihi-admin-service ./cmd/server

FROM migrate/migrate:v4.19.1 AS migrate

FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata && addgroup -g 1001 -S vihi && adduser -u 1001 -S vihi -G vihi
WORKDIR /app
COPY --from=builder /out/vihi-admin-service /app/vihi-admin-service
COPY --from=builder /app/migrations /app/migrations
COPY --from=migrate /usr/local/bin/migrate /usr/local/bin/migrate

RUN chown -R vihi:vihi /app

USER vihi
EXPOSE 8019
ENTRYPOINT ["/app/vihi-admin-service"]
