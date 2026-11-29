# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:24-alpine AS admin
RUN npm install -g pnpm@12.21.0
WORKDIR /src
COPY admin-ui/package.json admin-ui/pnpm-lock.yaml admin-ui/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY admin-ui/ ./
ENV NUXT_TELEMETRY_DISABLED=1
RUN pnpm generate

FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN rm -rf internal/api/admin_dist && mkdir -p internal/api/admin_dist
COPY --from=admin /src/.output/public/ ./internal/api/admin_dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/hub ./cmd/hub
RUN mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hub /hub
# State (SQLite database and the hub signing key) lives in /data. A named
# volume inherits the nonroot ownership; for a bind mount, chown it to 65532.
COPY --from=build --chown=nonroot:nonroot /out/data /data
VOLUME /data
ENV HUB_ADDR=:8090 HUB_DB_PATH=/data/hub.db HUB_KEY_PATH=/data/hub.key
EXPOSE 8090
USER nonroot:nonroot
ENTRYPOINT ["/hub"]
CMD ["serve"]
