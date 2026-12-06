# Stage 1: Build Vue 3 frontend
FROM node:22-alpine AS frontend-builder
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci || npm install
COPY frontend/ ./
RUN npm run build

# Stage 2: Build headless Go server binary (no GUI/WebView dependencies)
FROM golang:1.26-alpine AS backend-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY embed.go ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=frontend-builder /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 go build -tags server -ldflags="-w -s" -o /out/kikoeru_download_tool ./cmd/server

# Stage 3: Minimal Alpine runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai \
    PORT=8080 \
    KIKOERU_DATA_DIR=/app/data

WORKDIR /app
COPY --from=backend-builder /out/kikoeru_download_tool /app/kikoeru_download_tool
COPY data.sample /app/data.sample

RUN mkdir -p /app/data /downloads

VOLUME ["/app/data", "/downloads"]
EXPOSE 8080

ENTRYPOINT ["/app/kikoeru_download_tool"]
