# Stage 1: Build React + Vite + Tailwind PWA frontend
FROM node:20-alpine AS web-builder

WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build Go backend & ETL CLI
FROM golang:1.26-alpine AS go-builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o deck-drop ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o deck-drop-etl ./cmd/etl

# Stage 3: Minimal production runtime for Coolify
FROM alpine:3.20

RUN apk --no-cache add ca-certificates tzdata wget && \
    adduser -D -u 1000 appuser

WORKDIR /app

COPY --from=go-builder /app/deck-drop ./deck-drop
COPY --from=go-builder /app/deck-drop-etl ./deck-drop-etl
COPY --from=web-builder /app/web/dist ./web/dist

USER appuser

ENV APP_ENV=production \
    PORT=8080 \
    WEB_DIST_DIR=/app/web/dist \
    TZ=Europe/Rome

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["./deck-drop"]
