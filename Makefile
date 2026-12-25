SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := verify
GO ?= go
IQKVS_MAXPROCS ?= 16
ifneq ($(IQKVS_MAXPROCS),0)
export GOMAXPROCS := $(IQKVS_MAXPROCS)
endif

.PHONY: verify fmt-check vet test demo demo-sweep demo-stroke demo-svg demo-check
verify: fmt-check vet test demo-check
fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
vet:
	$(GO) vet -p 1 ./...
test:
	$(GO) test -race -p 1 ./...
demo: demo-sweep
demo-sweep:
	$(GO) run ./examples/demo $(ARGS)
demo-stroke:
	$(GO) run ./examples/stroke $(ARGS)
demo-svg:
	$(GO) run ./examples/demo -svg examples/demo/hero.svg
	$(GO) run ./examples/stroke -svg examples/stroke/hero.svg
demo-check:
	@out=$$(mktemp); trap 'rm -f "$$out"' EXIT; $(GO) run ./examples/demo -svg "$$out"; cmp "$$out" examples/demo/hero.svg
	@out=$$(mktemp); trap 'rm -f "$$out"' EXIT; $(GO) run ./examples/stroke -svg "$$out"; cmp "$$out" examples/stroke/hero.svg
