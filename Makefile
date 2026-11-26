TEMPL    := go tool templ
AIR      := go tool air
TAILWIND := npx @tailwindcss/cli --input ./assets/css/input.css --output ./web/static/css/tailwind.css

all: xiazki

xiazki: templ tailwind
	go build -o xiazki ./cmd/xiazki

node_modules: package.json package-lock.json
	npm ci
	@touch node_modules

templ:
	$(TEMPL) generate --include-version --log-level=warn

tailwind: node_modules
	$(TAILWIND) --optimize --minify

dev: node_modules
	@echo ">> open http://localhost:7331 (templ live-reload proxy)"
	@$(MAKE) --no-print-directory -j4 dev-server dev-templ dev-tailwind dev-sync

dev-server:
	TEMPL_DEV_MODE=true $(AIR) \
		--build.cmd "go build -o ./tmp/xiazki ./cmd/xiazki" \
		--build.entrypoint "./tmp/xiazki" \
		--build.delay "100" \
		--build.include_ext "go" \
		--build.exclude_dir "assets,tmp,node_modules,web/static" \
		--build.exclude_regex "_test\\.go$$" \
		--misc.clean_on_exit "true"

dev-templ:
	$(TEMPL) generate \
		--watch \
		--proxy="http://localhost:8080" \
		--open-browser=false \
		--include-version \
		--log-level=warn

dev-tailwind:
	$(TAILWIND) --watch=always

dev-sync:
	$(AIR) \
		--build.cmd "$(TEMPL) generate --notify-proxy" \
		--build.entrypoint "true" \
		--build.delay "100" \
		--build.include_dir "web/static" \
		--build.include_ext "css,js"

seed:
	go run ./cmd/seed

lint:
	golangci-lint run

fmt:
	gofmt -w cmd internal
	npx prettier --write "web/**/*.templ"

clean:
	rm -rf tmp xiazki

.PHONY: all templ tailwind dev dev-server dev-templ dev-tailwind dev-sync seed lint fmt clean
