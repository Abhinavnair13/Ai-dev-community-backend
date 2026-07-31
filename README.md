# Ai- developer -community


A full-stack developer community platform featuring AI-powered post classification, semantic search, and real-time notifications. The system leverages a scalable microservices architecture with RabbitMQ for asynchronous communication.

![alt text](diagram-export-7-31-2026-4_59_36-PM.png)

## Tech Stack

| Component | Technology |
|---|---|
| Backend Engine | Go 1.26+, Gin, sqlx |
| Database | PostgreSQL Cluster |
| Cache & State | Redis Cluster |
| Message Broker | RabbitMQ |
| AI Inference Engine | Standalone microservice |
| Notification Service | Standalone microservice |
| Frontend | React 18, Vite |

## System Architecture

The platform relies on a distributed architecture to handle traffic, asynchronous processing, and real-time updates efficiently.

- **Rate Limiter**: Protects the core backend engine from traffic spikes and abuse.
- **Backend Engine**: The core API server that manages business logic and database interactions.
- **RabbitMQ**: The central message broker facilitating asynchronous communication between the backend and microservices.
- **AI Inference Engine**: Consumes jobs via RabbitMQ to process AI classifications and embeddings, returning results asynchronously.
- **Notification Microservice**: Consumes events via RabbitMQ to dispatch alerts and notifications.
- **Server-Sent Events (SSE)**: Pushes real-time updates from the backend engine directly to the user.

For a comprehensive deep dive into the system design, please refer to the [ARCHITECTURE.md](ARCHITECTURE.md) documentation.

## Prerequisites

- Docker & Docker Compose
- Go 1.21+
- Node.js 18+

## Quick Start

### 1. Start Infrastructure
The infrastructure requires PostgreSQL, Redis, and RabbitMQ.
```bash
docker-compose up -d
# Wait for postgres, redis, and rabbitmq to be healthy
docker-compose ps
```

### 2. Configure
Copy and edit the backend config:
```bash
cp backend/config.toml backend/config.local.toml
# Edit backend/config.local.toml to set your API keys and RabbitMQ connection strings
```

### 3. Run Backend (API Server)
```bash
cd backend
go mod download
go run main.go
# API available at http://localhost:8080
```

### 4. Run Microservices
Ensure that the respective microservices (AI Inference and Notification services) are running and connected to the RabbitMQ broker.

### 5. Run Frontend
```bash
cd frontend
npm install
npm run dev
# App available at http://localhost:5173
```

## API Endpoints Overview

| Method | Path | Description |
|---|---|---|
| POST | `/auth/register` | Register a new user |
| POST | `/auth/login` | Login → JWT token |
| POST | `/communities` | Create a community |
| POST | `/communities/:id/join` | Join a community |
| GET | `/communities/:id/feed` | Retrieve published posts |
| POST | `/posts` | Create post (triggers async AI inference via RabbitMQ) |
| GET | `/posts/search?q=` | Semantic search across published posts |
| GET | `/notifications/stream` | SSE live notification stream |

## Running Tests
```bash
# Backend
cd backend && go test ./...

# Frontend
cd frontend && npm test
```
