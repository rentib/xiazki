# syntax=docker/dockerfile:1

# ---- CSS: Tailwind scans the .templ sources for classes ----
FROM node:22-alpine AS css
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY assets ./assets
COPY web ./web
RUN npx @tailwindcss/cli --input ./assets/css/input.css \
	--output ./web/static/css/tailwind.css --optimize --minify

# ---- Go: pure-Go SQLite (modernc) via sqliteshim, so CGO is off ----
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go tool templ generate \
	&& CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xiazki ./cmd/xiazki \
	&& mkdir -p /out/data

# ---- runtime ----
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/xiazki /app/xiazki
COPY --from=build /src/web/static /app/web/static
COPY --from=css /src/web/static/css/tailwind.css /app/web/static/css/tailwind.css
COPY --from=build /src/assets/img/cover.jpeg /app/assets/img/cover.jpeg
COPY --from=build --chown=nonroot:nonroot /out/data /data

ENV APP_ENV=prod \
	ADDR=:8080 \
	DB_PATH=/data/xiazki.db \
	COVERS_DIR=/data/covers
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/app/xiazki"]
