.PHONY: dev-shell dev-build test build lint vet web-ci web-build web-dev go-run dev-rebuild

DEV := ./scripts/dev.sh

dev-shell:
	$(DEV) shell

dev-build:
	DEV_REBUILD=1 $(DEV) shell

test:
	$(DEV) test

build:
	$(DEV) build

lint:
	$(DEV) lint

vet:
	$(DEV) vet

web-ci:
	$(DEV) web-ci

web-build:
	$(DEV) web-build

web-dev:
	$(DEV) web-dev

go-run:
	$(DEV) go-run

dev-rebuild:
	DEV_REBUILD=1 $(DEV) test
