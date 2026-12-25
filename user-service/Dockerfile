FROM golang:1.26-alpine AS builder

ENV GOTOOLCHAIN=auto

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o init-db ./cmd/init-db

FROM alpine:3.20

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /app/server .
COPY --from=builder /app/init-db .
COPY --from=builder /app/migrations/000001_init.sql ./migrations/000001_init.sql

EXPOSE 8080

CMD ["sh", "-c", "./init-db && exec ./server"]
