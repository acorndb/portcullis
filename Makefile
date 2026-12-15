.PHONY: backend-build backend-test backend-lint frontend-install frontend-build frontend-test docker-build api-gen

GO_TAGS ?= nomsgpack
# golangci-lint v2 (the config uses the v2 schema). `go install` puts it here.
GOLANGCI_LINT ?= $(shell go env GOPATH)/bin/golangci-lint
HZ ?= hz
# pnpm is not always on PATH; corepack honours frontend/package.json's packageManager pin.
PNPM ?= corepack pnpm

backend-build:
	cd backend && go build -tags $(GO_TAGS) -o ../bin/portcullis ./cmd/portcullis

backend-test:
	cd backend && go test -tags $(GO_TAGS) ./...

backend-lint:
	cd backend && $(GOLANGCI_LINT) run --timeout 5m

# Regenerate the /api/v1 surface from the thrift IDL in one pass:
#   hz        -> Go model types + generated route tables
#   codegen   -> idl/api/portcullis-v1.yaml (from the same IDL; orval input)
#   orval     -> frontend/src/api/generated/client-v1 (from that document)
# Requires the hz binary (v0.9.8) and installed frontend dependencies.
api-gen:
	@set -e; \
	work=$$(mktemp -d); \
	trap 'rm -rf "$$work"' EXIT; \
	for idl in idl/thrift/*.thrift; do \
		name=$$(basename "$$idl" .thrift); \
		$(HZ) new --module github.com/acorndb/portcullis/backend --idl "$$idl" \
			--out_dir "$$work/$$name" --handler_dir biz/handler --model_dir biz/model \
			--router_dir app/router --customize_package "$(CURDIR)/idl/hz/package.yaml" -f; \
		mkdir -p "backend/biz/model/$$name" "backend/app/router/$$name"; \
		cp -R "$$work/$$name/biz/model/$$name/." "backend/biz/model/$$name/"; \
		cp -R "$$work/$$name/app/router/$$name/." "backend/app/router/$$name/"; \
	done; \
	cd backend && go run ./cmd/codegen -idl ../idl/thrift; \
	cd "$(CURDIR)/frontend" && $(PNPM) exec orval --config orval.config.ts

frontend-install:
	cd frontend && $(PNPM) install --frozen-lockfile

frontend-build:
	cd frontend && $(PNPM) build

frontend-test:
	cd frontend && $(PNPM) test

docker-build: frontend-build
	docker build -f docker/release/Dockerfile -t portcullis:v4-local .
