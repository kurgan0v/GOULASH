# The web interface: built once, served by the Go server from /app/web.
FROM node:24.12.0-alpine3.23 AS web
WORKDIR /src
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend ./
RUN pnpm build

# Keep the Go version in sync with backend/go.mod.
FROM golang:1.27.4-alpine3.24 AS server
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# No shell and no package manager: CA certificates, the server and the interface.
FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=server /out/server ./server
COPY --from=web /src/dist ./web
ENV HTTP_ADDR=:8080 STATIC_DIR=/app/web
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/server"]
