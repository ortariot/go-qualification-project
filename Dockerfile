# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./api

FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/migrations ./migrations
COPY --from=builder /out/api ./api

EXPOSE 8080

CMD ["./api"]
