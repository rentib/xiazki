TEMPL    := go tool templ
AIR      := go tool air
TAILWIND := npx @tailwindcss/cli --input ./assets/css/input.css --output ./web/static/css/tailwind.css

all: xiazki

# Generated output (*_templ.go, tailwind.css) is committed, so building
# needs only Go. Run `make generate` after editing templates or styles.
xiazki:
	go build -o xiazki ./cmd/xiazki

generate: templ tailwind

check-generated: generate
	@out=$$(git status --porcelain -- '*_templ.go' web/static/css/tailwind.css); \
		[ -z "$$out" ] || { echo "$$out"; echo "generated files differ from HEAD: commit them" >&2; exit 1; }

node_modules: package.json package-lock.json
	npm ci
	@touch node_modules

templ:
	$(TEMPL) generate --include-version=false --log-level=warn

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
		--include-version=false \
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

.PHONY: all xiazki generate check-generated templ tailwind dev dev-server dev-templ dev-tailwind dev-sync seed lint fmt clean
