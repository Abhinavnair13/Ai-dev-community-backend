# Step 1: Builder phase
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum to download dependencies first (caching layer)
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the application source code
COPY . .

# Build the Go binary. 
# CGO_ENABLED=0 ensures a statically linked binary.
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

# Step 2: Final lightweight image
FROM alpine:latest

WORKDIR /app

# Install CA certificates in case your app makes external HTTPS calls
RUN apk --no-cache add ca-certificates

# Copy the binary from the builder stage
COPY --from=builder /app/main .

# Copy your configuration file
COPY --from=builder /app/config.toml .

# (Optional) Expose the port your Go app runs on. 
# Assuming 8080 based on standard Go conventions; adjust if different.
EXPOSE 8080

# Command to run the executable
CMD ["./main"]