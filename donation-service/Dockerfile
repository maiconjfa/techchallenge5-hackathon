FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Duas imagens em uma: API (hot path) e worker (consumidor SQS).
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /donation-service . && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /donation-worker ./worker

FROM alpine:3.24

RUN apk add --no-cache ca-certificates && \
    adduser -D -u 1000 app

COPY --from=builder /donation-service /usr/local/bin/donation-service
COPY --from=builder /donation-worker /usr/local/bin/donation-worker

USER app

EXPOSE 8082 8090

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://localhost:8082/health > /dev/null || exit 1

CMD ["/usr/local/bin/donation-service"]
