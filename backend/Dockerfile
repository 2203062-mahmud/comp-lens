# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /app

RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /app/migrations /app/migrations
COPY --from=builder /app/internal/templates /app/internal/templates

EXPOSE 8080
ENTRYPOINT ["/app/server"]
