# Multi-stage Dockerfile for Bucket Operator (Kubernetes Controller)
# Stage 1: Build
FROM golang:1.21-alpine AS builder

# Set proxy environment variables for build
ARG HTTP_PROXY
ARG HTTPS_PROXY
ARG NO_PROXY
ENV HTTP_PROXY=${HTTP_PROXY}
ENV HTTPS_PROXY=${HTTPS_PROXY}
ENV NO_PROXY=${NO_PROXY}

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the binary
# CGO_ENABLED=0 for static binary
# -ldflags="-w -s" to strip debug info and reduce binary size
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-w -s" \
    -o bucket-operator \
    .

# Stage 2: Runtime
FROM alpine:latest

# Set proxy environment variables for runtime
ARG HTTP_PROXY
ARG HTTPS_PROXY
ARG NO_PROXY
ENV HTTP_PROXY=${HTTP_PROXY}
ENV HTTPS_PROXY=${HTTPS_PROXY}
ENV NO_PROXY=${NO_PROXY}

# Install runtime dependencies
RUN apk update && apk add --no-cache ca-certificates tzdata

# Create non-root user
RUN addgroup -g 1000 operator && \
    adduser -D -u 1000 -G operator operator

# Set working directory
WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/bucket-operator /app/bucket-operator

# Copy timezone data
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Change ownership
RUN chown -R operator:operator /app

# Switch to non-root user
USER operator

# Kubernetes operators typically don't expose HTTP ports
# They watch the K8s API and reconcile resources

# Health check via process check
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD pgrep -x bucket-operator || exit 1

# Run the operator
ENTRYPOINT ["/app/bucket-operator"]
