# Add the Makefile, a .gitignore, and a placeholder so a clean checkout builds.

all: build

# --- build -------------------------------------------------------------------

.PHONY: web
web:
	cd web && bun install --frozen-lockfile 2>/dev/null || (cd web && bun install)
	cd web && bun run build

# dist/ is embedded by embed.go. It is generated, never edited.
.PHONY: dist
dist: web
	rm -rf dist
	mkdir -p dist
	cp -r web/dist/* dist/

.PHONY: build
build: dist
	go build -trimpath -ldflags "-s -w -X main.version=$$(date +%Y.%m.%d)" -o countnumbas .

.PHONY: dev
dev:
	@echo "Run these in two terminals:"
	@echo "  1) go run . -no-auth -addr 127.0.0.1:9002"
	@echo "  2) cd web && bun run dev"

.PHONY: run
run: build
	./countnumbas -open

# --- checks ------------------------------------------------------------------

.PHONY: check
check: vet typecheck test

.PHONY: vet
vet:
	go vet ./...

.PHONY: typecheck
typecheck:
	cd web && bunx tsc --noEmit

.PHONY: test
test:
	go test ./...

# --- housekeeping ------------------------------------------------------------

# Regenerate the checked-in sample PDFs in examples/. The generator pins its
# timestamp, so a diff means the layout changed, not that the clock moved.
.PHONY: examples
examples:
	go run ./cmd/examples
	@echo "examples/ updated — commit any changes"

.PHONY: install
install: build
	./scripts/install.sh --no-build

.PHONY: uninstall
uninstall:
	./scripts/install.sh --uninstall

.PHONY: clean
clean:
	rm -rf dist countnumbas web/dist web/node_modules

.PHONY: fmt
fmt:
	gofmt -l -w .
