FROM golang:1.22-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod ./
COPY go.sum* ./

RUN if [ -f go.mod ]; then go mod tidy || go mod download; fi

COPY . .

RUN go mod tidy

ARG SERVICE=api-gateway

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/${SERVICE}

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/server .

ENV SERVICE_PORT=8080

EXPOSE 8080

CMD ["./server"]
