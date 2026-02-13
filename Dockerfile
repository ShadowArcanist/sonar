# Stage 1: Build frontend with Bun
FROM oven/bun:latest AS frontend-builder

WORKDIR /app/frontend

# Copy frontend package files
COPY frontend/package.json frontend/bun.lock ./

# Install dependencies
RUN bun install

# Copy frontend source
COPY frontend/ ./

# Build frontend (outputs to dist/)
RUN bun run build

# Stage 2: Build backend with Go
FROM golang:1.24.13-alpine AS backend-builder

WORKDIR /app/backend

# Install build dependencies
RUN apk add --no-cache gcc g++ sqlite-dev musl-dev git

# Copy backend source first
COPY backend/ ./

# Generate go.sum and download dependencies
RUN go mod tidy && go mod download

# Build Go binary with CGO enabled for SQLite
RUN CGO_ENABLED=1 GOOS=linux go build -a -ldflags '-linkmode external -extldflags "-static"' -o sonar .

# Stage 3: Final Alpine image
FROM alpine:latest

WORKDIR /app

# Install ca-certificates for HTTPS, sqlite-libs for database, and curl for downloading Trivy
RUN apk add --no-cache ca-certificates sqlite-libs curl

# Install Trivy
RUN curl -sfL https://raw.githubusercontent.com/aquasecurity/trivy/main/contrib/install.sh | sh -s -- -b /usr/local/bin

# Copy built backend binary
COPY --from=backend-builder /app/backend/sonar /app/sonar

# Copy static files from frontend build
COPY --from=frontend-builder /app/frontend/dist /app/static

# Create data directory for SQLite database
RUN mkdir -p /app/data

# Create non-root user (but run as root for Docker socket access)
RUN adduser -D -u 1000 sonar && chown -R sonar:sonar /app

# Expose port
EXPOSE 8000

# Set environment variables
ENV PORT=8000

# Healthcheck
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD curl -f http://localhost:8000/api/health || exit 1

# Run the application
CMD ["./sonar"]
