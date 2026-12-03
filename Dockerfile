# syntax=docker/dockerfile:1

# ---- build: generated code and CSS are committed, static files embedded.
# Pure-Go SQLite (modernc) via sqliteshim, so CGO is off ----
FROM golang:1.27.4-alpine AS build
WORKDIR /src
# No `go mod download`: it would also fetch the dev tools' deps (air pulls in
# hugo, libsass). go build fetches only what the binary imports; cache mounts
# keep modules and compiled packages across builds.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xiazki ./cmd/xiazki \
	&& mkdir -p /out/data

# ---- runtime ----
FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/xiazki /app/xiazki
COPY --from=build --chown=nonroot:nonroot /out/data /data

ENV XIAZKI_MODE=prod \
	XIAZKI_PORT=8080 \
	XIAZKI_DB_PATH=/data/xiazki.db \
	XIAZKI_COVERS_DIR=/data/covers
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/app/xiazki"]
