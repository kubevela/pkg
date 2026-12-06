include makefiles/const.mk
include makefiles/dependency.mk

LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)
ENVTEST ?= $(LOCALBIN)/setup-envtest
ENVTEST_K8S_VERSION = 1.37.0

generate:
	go generate ./apis/...

fmt:
	go fmt ./...

vet:
	go vet ./...

tidy:
	go mod tidy

unit-test: envtest
	KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) -p path)" go test -v -coverpkg=./... -coverprofile=coverage.txt ./...

lint: golangci
	$(GOLANGCILINT) run ./...

reviewable: generate fmt vet tidy lint

.PHONY: envtest
envtest: $(ENVTEST) ## Download envtest-setup locally if necessary.
$(ENVTEST): $(LOCALBIN)
	GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-runtime/tools/setup-envtest@latest

# check-diff: Execute auto-gen code commands and ensure branch is clean.
check-diff: reviewable
	git --no-pager diff
	git diff --quiet || ($(ERR) please run 'make reviewable' to include all changes && false)
	@$(OK) branch is clean
# otel-eval: evaluation harness for the OpenTelemetry KEP
# (design/vela-core/kep-opentelemetry.md in kubevela). The checks encode the
# KEP's requirements and FAIL until the implementation satisfies them.
# Reused from kubevela and workflow by importing hack/otel-eval and running
# their own wrappers once the shared bootstrap is wired.
.PHONY: otel-eval
otel-eval:
	mkdir -p $(CURDIR)/../.otel/logs
	OTEL_EVAL_ATTRS_OUT=$(CURDIR)/../.otel/logs/live-attrs.txt go test -tags oteleval ./hack/otel-eval/ -count=1
	hack/otel-eval/registry-check.sh $(CURDIR)/semconv/registry $(CURDIR)/../.otel/logs/live-attrs.txt

.PHONY: otel-eval-baseline
otel-eval-baseline: ## Record the pre-change benchmark baseline (10 runs).
	go test -tags oteleval ./hack/otel-eval/ -run='^$$' -bench=BenchmarkReferenceRunDisabled -benchmem -count=10
