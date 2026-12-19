# Build from repository root: docker build -f tool/Dockerfile -t kikoeru_download_tool .

# Stage 1: Build Vue 3 frontend natively on build host (avoids QEMU arm64 npm/vite crashes)
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /build/frontend
COPY src/frontend/package.json src/frontend/package-lock.json* ./
RUN npm ci || npm install
COPY src/frontend/ ./
RUN npm run build

# Stage 2: Cross-compile headless Go server binary natively on build host
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /build/src
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/embed.go ./
COPY src/cmd/ ./cmd/
COPY src/internal/ ./internal/
COPY --from=frontend-builder /build/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -tags server -ldflags="-w -s" -o /out/kikoeru_download_tool ./cmd/server

# Stage 3: Minimal Alpine runtime (target platform: linux/amd64, linux/arm64)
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
