# Builder stage
FROM golang:1.25.8-alpine AS builder

WORKDIR /app

# Install dependencies
RUN apk add --no-cache git make

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary with optimizations (strip debug info, static linking)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o subscription-service ./cmd/api

# Final stage
FROM alpine:3.20

WORKDIR /app

# Install ca-certificates (for HTTPS) and tzdata
RUN apk add --no-cache ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /app/subscription-service .

# Copy migrations (if you want to run them from the service)
COPY migrations ./migrations

# Expose port
EXPOSE 8080

# Healthcheck (optional)
HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/health || exit 1

# Run the binary
ENTRYPOINT ["./subscription-service"]