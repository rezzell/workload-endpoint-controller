VERSION ?= 0.1.0
CHANNELS ?= alpha,stable
DEFAULT_CHANNEL ?= alpha

IMG ?= quay.io/rezzell/workload-endpoint-controller:latest
IMAGE_TAG_BASE ?= ghcr.io/rezzell/workload-endpoint-controller
BUNDLE_IMG ?= $(IMAGE_TAG_BASE)-bundle:v$(VERSION)
CATALOG_IMG ?= $(IMAGE_TAG_BASE)-catalog:v$(VERSION)

BUNDLE_GEN_FLAGS ?= -q --overwrite --version $(VERSION) --channels=$(CHANNELS) --default-channel=$(DEFAULT_CHANNEL)
USE_IMAGE_DIGESTS ?= false
ifeq ($(USE_IMAGE_DIGESTS), true)
BUNDLE_GEN_FLAGS += --use-image-digests
endif

CHART_DIR ?= charts/workload-endpoint-controller
CHART_DIST_DIR ?= dist/charts
CATALOG_DIR ?= catalog
HELM ?= helm

CONTROLLER_GEN = go run -mod=mod sigs.k8s.io/controller-tools/cmd/controller-gen

SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

.PHONY: manifests
manifests:
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate:
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: test
test:
	go test ./...

.PHONY: test-cover
test-cover:
	go test ./... -covermode=atomic -coverprofile=cover.out

.PHONY: build
build:
	go build -o bin/manager main.go

.PHONY: docker-build
docker-build:
	docker build -t $(IMG) .

.PHONY: docker-push
docker-push:
	docker push $(IMG)

.PHONY: install-bundle
install-bundle:
	oc kustomize config/default > dist/install.yaml

##@ Dependencies

LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

KUSTOMIZE ?= $(LOCALBIN)/kustomize
OPERATOR_SDK ?= $(LOCALBIN)/operator-sdk
OPM ?= $(LOCALBIN)/opm

KUSTOMIZE_VERSION ?= v5.6.0
OPERATOR_SDK_VERSION ?= v1.42.2
OPM_VERSION ?= v1.55.0

GO_INSTALL ?= go install

.PHONY: kustomize
kustomize: $(KUSTOMIZE)
$(KUSTOMIZE): $(LOCALBIN)
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

.PHONY: operator-sdk
operator-sdk: $(OPERATOR_SDK)
$(OPERATOR_SDK): $(LOCALBIN)
	$(call go-install-tool,$(OPERATOR_SDK),github.com/operator-framework/operator-sdk/cmd/operator-sdk,$(OPERATOR_SDK_VERSION))

.PHONY: opm
opm: $(OPM)
$(OPM): $(LOCALBIN)
	$(call go-install-tool,$(OPM),github.com/operator-framework/operator-registry/cmd/opm,$(OPM_VERSION))

define go-install-tool
@[ -f "$(1)-$(3)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f $(1) || true ;\
GOBIN=$(LOCALBIN) $(GO_INSTALL) $${package} ;\
mv $(1) $(1)-$(3) ;\
} ;\
ln -sf $(1)-$(3) $(1)
endef

.PHONY: bundle
bundle: manifests kustomize operator-sdk
	kustomization_path="$(CURDIR)/config/manager/kustomization.yaml"; \
	tmp_file="$$(mktemp)"; \
	cp "$$kustomization_path" "$$tmp_file"; \
	trap 'cp "$$tmp_file" "$$kustomization_path"; rm -f "$$tmp_file"' EXIT; \
	( cd config/manager && $(KUSTOMIZE) edit set image controller=$(IMG) ); \
	$(KUSTOMIZE) build config/manifests | $(OPERATOR_SDK) generate bundle $(BUNDLE_GEN_FLAGS)
	$(OPERATOR_SDK) bundle validate ./bundle

.PHONY: bundle-build
bundle-build:
	docker build -f bundle.Dockerfile -t $(BUNDLE_IMG) .

.PHONY: bundle-push
bundle-push:
	$(MAKE) docker-push IMG=$(BUNDLE_IMG)

.PHONY: catalog
catalog:
	mkdir -p $(CATALOG_DIR)
	printf '%s\n' \
		'schema: olm.package' \
		'name: workload-endpoint-controller' \
		'defaultChannel: alpha' \
		'---' \
		'schema: olm.channel' \
		'package: workload-endpoint-controller' \
		'name: alpha' \
		'entries:' \
		'  - name: workload-endpoint-controller.v$(VERSION)' \
		'---' \
		'schema: olm.channel' \
		'package: workload-endpoint-controller' \
		'name: stable' \
		'entries:' \
		'  - name: workload-endpoint-controller.v$(VERSION)' \
		'---' \
		'schema: olm.bundle' \
		'name: workload-endpoint-controller.v$(VERSION)' \
		'package: workload-endpoint-controller' \
		'image: $(BUNDLE_IMG)' \
		'properties:' \
		'  - type: olm.package' \
		'    value:' \
		'      packageName: workload-endpoint-controller' \
		'      version: $(VERSION)' \
		> $(CATALOG_DIR)/catalog.yaml

.PHONY: catalog-validate
catalog-validate: opm catalog
	$(OPM) validate $(CATALOG_DIR)

.PHONY: catalog-build
catalog-build: catalog-validate
	docker build -f catalog.Dockerfile -t $(CATALOG_IMG) .

.PHONY: catalog-push
catalog-push:
	$(MAKE) docker-push IMG=$(CATALOG_IMG)

.PHONY: helm-lint
helm-lint:
	$(HELM) lint $(CHART_DIR)

.PHONY: helm-package
helm-package: helm-lint
	mkdir -p $(CHART_DIST_DIR)
	$(HELM) package $(CHART_DIR) --destination $(CHART_DIST_DIR) --version $(VERSION) --app-version $(VERSION)

.PHONY: helm-push
helm-push: helm-package
	$(HELM) push "$$(find $(CHART_DIST_DIR) -maxdepth 1 -name '*.tgz' | head -n1)" "oci://$(OCI_REPOSITORY)"

.PHONY: release-dry-run
release-dry-run:
	./hack/release-dry-run.sh $(VERSION)
