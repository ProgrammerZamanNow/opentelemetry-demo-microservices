FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod ./
RUN go mod download && go mod tidy || true

COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o payment-service .

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /app/payment-service /app/payment-service
EXPOSE 8081
CMD ["/app/payment-service"]
