FROM node:22.22.0-bookworm-slim AS frontend
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/index.html frontend/tsconfig.json frontend/vite.config.ts ./
COPY frontend/src ./src
RUN npm run build

FROM golang:1.27.4-bookworm AS backend
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd/api ./cmd/api
COPY backend/internal ./internal
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /keyframe ./cmd/api

FROM scratch
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=backend /keyframe /keyframe
COPY --from=frontend /src/dist /app/public
ENV APP_ENV=production STATIC_DIR=/app/public
EXPOSE 10000
USER 10001:10001
ENTRYPOINT ["/keyframe"]
